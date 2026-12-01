package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"rea-anything/server/internal/remote"
	"rea-anything/server/internal/store"
)

func withLinks(t *testing.T, f *fixture, files map[string][]byte) {
	t.Helper()
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		content, found := files[r.URL.Path]
		if !found {
			http.NotFound(w, r)
			return
		}
		if content == nil {
			hijacker, _ := w.(http.Hijacker)
			w.Header().Set("Content-Length", "1000")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "partial")
			if connection, _, err := hijacker.Hijack(); err == nil {
				_ = connection.Close()
			}
			return
		}
		_, _ = w.Write(content)
	}))
	t.Cleanup(origin.Close)
	parsed, err := url.Parse(origin.URL)
	if err != nil {
		t.Fatal(err)
	}
	transport, _ := origin.Client().Transport.(*http.Transport)
	dialer := &net.Dialer{Timeout: time.Second}
	fetcher := &remote.Fetcher{
		MaxBytes: f.api.Uploads.MaxBytes, Timeout: 5 * time.Second, TLS: transport.TLSClientConfig,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			if address != "example.com:443" {
				return nil, remote.ErrPrivateAddress
			}
			return dialer.DialContext(ctx, network, parsed.Host)
		},
	}
	f.api.Links = fetcher.Ready(1)
}

func linkBody(path string) string {
	encoded, _ := json.Marshal(map[string]string{"url": "https://example.com" + path})
	return string(encoded)
}

func TestFetchUploadQueuesAReleaseFileAndRefusesEverythingElse(t *testing.T) {
	f := newFixture(t)
	if resp, _ := f.postJSON(t, "/api/uploads/links", "", linkBody("/o/r/releases/download/v1/app.apk")); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("link fetching answered %d while it is turned off", resp.StatusCode)
	}
	withLinks(t, f, map[string][]byte{
		"/o/r/releases/download/v1/app.apk":   apk(t),
		"/o/r/releases/download/v1/notes.txt": []byte("just some text"),
		"/o/r/releases/download/v1/big.apk":   append(apk(t), make([]byte, 80<<10)...),
		"/o/r/releases/download/v1/cut.apk":   nil,
	})
	resp, data := f.postJSON(t, "/api/uploads/links", "", linkBody("/o/r/releases/download/v1/app.apk"))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("%d %s", resp.StatusCode, data)
	}
	var created createdView
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	if created.JobID == "" || created.OwnerToken == "" || created.Upload.Kind != "apk" || created.Upload.Filename != "app.apk" || created.KeySource != store.KeyPlatform {
		t.Fatalf("%+v", created)
	}
	if f.stored(t) != 1 {
		t.Fatalf("%d files stored", f.stored(t))
	}
	again, data := f.postJSON(t, "/api/uploads/links", created.OwnerToken, linkBody("/o/r/releases/download/v1/app.apk"))
	var reused createdView
	if err := json.Unmarshal(data, &reused); err != nil || again.StatusCode != http.StatusOK || !reused.Reused || reused.JobID != created.JobID || f.stored(t) != 1 {
		t.Fatalf("%d %s", again.StatusCode, data)
	}
	for path, want := range map[string]int{
		"/o/r/releases/download/v1/notes.txt":  http.StatusUnsupportedMediaType,
		"/o/r/releases/download/v1/big.apk":    http.StatusRequestEntityTooLarge,
		"/o/r/releases/download/v1/gone.apk":   http.StatusBadGateway,
		"/o/r/releases/download/v1/cut.apk":    http.StatusBadGateway,
		"/o/r/gone.apk?token=link-secret-0001": http.StatusBadGateway,
	} {
		if resp, data := f.postJSON(t, "/api/uploads/links", "", linkBody(path)); resp.StatusCode != want {
			t.Errorf("%s: %d %s, want %d", path, resp.StatusCode, data, want)
		}
	}
	for _, body := range []string{`{"url":"http://169.254.169.254/latest/meta-data"}`, `{"url":"https://127.0.0.1/app.apk"}`, `{"url":"https://example.com:8443/app.apk"}`, `{"url":"https://u:p@example.com/app.apk"}`, `not json`, `{}`, `{"url":"` + strings.Repeat("a", 5000) + `"}`} {
		if resp, _ := f.postJSON(t, "/api/uploads/links", "", body); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%.60s: %d", body, resp.StatusCode)
		}
	}
	if f.stored(t) != 1 {
		t.Fatalf("refused downloads left %d files behind", f.stored(t))
	}
	if strings.Contains(f.logs.String(), created.OwnerToken) {
		t.Fatal("owner token in the log")
	}
	if strings.Contains(f.logs.String(), "link-secret-0001") || strings.Contains(f.logs.String(), "example.com") {
		t.Fatalf("the link reached the log: %s", f.logs.String())
	}
}

func TestFetchUploadCountsEveryAttemptAgainstTheAddress(t *testing.T) {
	f := newFixture(t)
	f.api.Limiter.Limits.IPHourly = 3
	withLinks(t, f, map[string][]byte{"/o/r/releases/download/v1/app.apk": apk(t)})
	for attempt := 0; attempt < 3; attempt++ {
		if resp, data := f.postJSON(t, "/api/uploads/links", "", linkBody("/o/r/releases/download/v1/missing.apk")); resp.StatusCode != http.StatusBadGateway {
			t.Fatalf("attempt %d: %d %s", attempt, resp.StatusCode, data)
		}
	}
	if resp, data := f.postJSON(t, "/api/uploads/links", "", linkBody("/o/r/releases/download/v1/app.apk")); resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("failed downloads were free: %d %s", resp.StatusCode, data)
	}
	if resp, _ := f.postJSON(t, "/api/uploads/links", "", `{"url":"http://example.com/x.zip"}`); resp.StatusCode != http.StatusBadRequest {
		t.Fatal("a malformed link should be refused before the limit is consulted")
	}
}

func TestQueueReportsWhetherLinksAreAccepted(t *testing.T) {
	f := newFixture(t)
	read := func() bool {
		_, data := f.do(t, http.MethodGet, "/api/queue", "", "", nil)
		var view intakeView
		if err := json.Unmarshal(data, &view); err != nil {
			t.Fatal(err)
		}
		return view.Links
	}
	if read() {
		t.Fatal("links advertised while turned off")
	}
	withLinks(t, f, nil)
	if !read() {
		t.Fatal("links not advertised")
	}
}
