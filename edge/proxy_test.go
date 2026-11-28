package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"
)

type seen struct {
	who, path, host, forwarded string
}

func reply(w http.ResponseWriter, text string) {
	if _, err := io.WriteString(w, text); err != nil {
		panic(err)
	}
}

func recorder(who string, log chan<- seen) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log <- seen{who: who, path: r.URL.RequestURI(), host: r.Host, forwarded: strings.Join(r.Header.Values(forwardedHeader), "|")}
		reply(w, who)
	}))
}

func edgeFor(t *testing.T, api, web string) *httptest.Server {
	t.Helper()
	edge, err := NewEdge(api, web)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(edge)
	t.Cleanup(server.Close)
	return server
}

func TestRequestsAreSplitByPathAndCarryThePeerAddress(t *testing.T) {
	log := make(chan seen, 1)
	api, web := recorder("api", log), recorder("web", log)
	defer api.Close()
	defer web.Close()
	front := edgeFor(t, api.URL, web.URL)
	for path, want := range map[string]string{
		"/api/uploads":             "api",
		"/api/jobs/abc/events?x=1": "api",
		"/api/":                    "api",
		"/api":                     "web",
		"/apix/thing":              "web",
		"/":                        "web",
		"/jobs/abc/report":         "web",
		"/_next/static/x.js":       "web",
		"/formats?api/=1":          "web",
	} {
		request, err := http.NewRequest(http.MethodGet, front.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Host = "rea.example"
		request.Header.Set(forwardedHeader, "203.0.113.9, 198.51.100.7")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		body, readErr := io.ReadAll(response.Body)
		if err := response.Body.Close(); err != nil || readErr != nil {
			t.Fatal(err, readErr)
		}
		got := <-log
		if string(body) != want || got.who != want || got.path != path || got.host != "rea.example" {
			t.Errorf("%s: answered by %q, upstream saw %+v", path, body, got)
		}
		if got.forwarded != "203.0.113.9, 198.51.100.7, 127.0.0.1" {
			t.Errorf("%s: the peer must be appended after what the client claimed: %q", path, got.forwarded)
		}
	}
	response, err := http.Get(front.URL + "/api/queue")
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if got := <-log; got.forwarded != "127.0.0.1" {
		t.Errorf("without a client header only the peer is sent: %q", got.forwarded)
	}
}

func TestUploadBodyReachesTheAPIWhileItIsStillBeingSent(t *testing.T) {
	firstHalf := make(chan string, 1)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		head := make([]byte, 5)
		if _, err := io.ReadFull(r.Body, head); err != nil {
			t.Error(err)
		}
		firstHalf <- string(head)
		rest, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		reply(w, fmt.Sprint(len(head)+len(rest)))
	}))
	defer api.Close()
	front := edgeFor(t, api.URL, api.URL)
	reader, writer := io.Pipe()
	done := make(chan string, 1)
	go func() {
		response, err := http.Post(front.URL+"/api/uploads", "application/octet-stream", reader)
		if err != nil {
			done <- err.Error()
			return
		}
		body, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		done <- string(body)
	}()
	if _, err := writer.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-firstHalf:
		if got != "hello" {
			t.Fatalf("%q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the proxy held the body back until the upload finished")
	}
	if _, err := writer.Write([]byte(" world")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if got := <-done; got != "11" {
		t.Fatalf("%q", got)
	}
}

type zeros struct {
	left int64
}

func (z *zeros) Read(p []byte) (int, error) {
	if z.left == 0 {
		return 0, io.EOF
	}
	n := min(int64(len(p)), z.left)
	clear(p[:n])
	z.left -= n
	return int(n), nil
}

func TestLargeUploadPassesThroughWithoutBeingHeldInMemory(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received, err := io.Copy(io.Discard, r.Body)
		if err != nil {
			t.Error(err)
		}
		reply(w, fmt.Sprint(received))
	}))
	defer api.Close()
	front := edgeFor(t, api.URL, api.URL)
	const size = 300 << 20
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	response, err := http.Post(front.URL+"/api/uploads", "application/octet-stream", &zeros{left: size})
	if err != nil {
		t.Fatal(err)
	}
	body, readErr := io.ReadAll(response.Body)
	if err := response.Body.Close(); err != nil || readErr != nil {
		t.Fatal(err, readErr)
	}
	runtime.ReadMemStats(&after)
	if string(body) != fmt.Sprint(int64(size)) {
		t.Fatalf("the API received %s bytes", body)
	}
	if grown := int64(after.TotalAlloc - before.TotalAlloc); grown > 64<<20 {
		t.Fatalf("passing %d bytes through allocated %d", int64(size), grown)
	}
}

func TestEventStreamIsDeliveredAsItIsWritten(t *testing.T) {
	release := make(chan struct{})
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		reply(w, "event: status\ndata: {}\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer api.Close()
	defer close(release)
	front := edgeFor(t, api.URL, api.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, front.URL+"/api/jobs/x/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(response.Body).ReadString('\n')
	if err != nil || line != "event: status\n" {
		t.Fatalf("the first event did not arrive while the stream was open: %q %v", line, err)
	}
	cancel()
	_ = response.Body.Close()
}

func TestUnreachableUpstreamAndBadOriginsFailPlainly(t *testing.T) {
	gone := httptest.NewServer(http.NotFoundHandler())
	address := gone.URL
	gone.Close()
	front := edgeFor(t, address, address)
	response, err := http.Get(front.URL + "/api/queue")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusBadGateway || bytes.Contains(body, []byte("127.0.0.1")) || bytes.Contains(body, []byte("dial")) {
		t.Fatalf("%d %q", response.StatusCode, body)
	}
	for _, origin := range []string{"", "api:8080", "ftp://api", "http://", "http://api:8080/prefix", "http://api:8080?x=1"} {
		if _, err := NewEdge(origin, "http://web:3000"); err == nil {
			t.Errorf("api origin %q accepted", origin)
		}
		if _, err := NewEdge("http://api:8080", origin); err == nil {
			t.Errorf("web origin %q accepted", origin)
		}
	}
	if err := run(context.Background(), []string{"-api", "http://api:8080"}, io.Discard); err == nil {
		t.Fatal("started without a web origin")
	}
}
