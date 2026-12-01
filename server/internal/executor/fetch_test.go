package executor

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

var wholeSample = bytes.Repeat([]byte("program bytes "), 4096)

type flakySite struct {
	mu      sync.Mutex
	ranges  []string
	serve   func(w http.ResponseWriter, r *http.Request, attempt int)
	attempt int
}

func (s *flakySite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.ranges = append(s.ranges, r.Header.Get("Range"))
	attempt := s.attempt
	s.attempt++
	s.mu.Unlock()
	s.serve(w, r, attempt)
}

func (s *flakySite) seen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.ranges...)
}

func serveWhole(w http.ResponseWriter, r *http.Request) {
	http.ServeContent(w, r, "", time.Unix(0, 0), bytes.NewReader(wholeSample))
}

func cutOff(t *testing.T, w http.ResponseWriter, upTo int) {
	t.Helper()
	w.Header().Set("Content-Length", strconv.Itoa(len(wholeSample)))
	if _, err := w.Write(wholeSample[:upTo]); err != nil {
		t.Error(err)
	}
	w.(http.Flusher).Flush()
	conn, _, err := http.NewResponseController(w).Hijack()
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Error(err)
	}
}

func fetchAgent(t *testing.T, site *httptest.Server) (*Agent, RunRequest, string) {
	t.Helper()
	sum := sha256.Sum256(wholeSample)
	req := RunRequest{
		Run: "r1", SampleBytes: int64(len(wholeSample)), SampleSHA256: hex.EncodeToString(sum[:]),
		SampleURL: site.URL + SampleLinkPath + "u1/1/ab", SampleToken: "one-time",
	}
	a := &Agent{
		Token: testToken, Server: "http://127.0.0.1:1", Client: http.DefaultClient,
		PublicBase: site.URL, PublicClient: site.Client(), SampleDir: t.TempDir(),
		Timings: AgentTimings{Beat: 100 * time.Millisecond, GiveUp: 400 * time.Millisecond, Retry: 50 * time.Millisecond, Backoff: 10 * time.Millisecond, Stall: 300 * time.Millisecond},
		Log:     log.New(io.Discard, "", 0),
	}
	return a, req, filepath.Join(a.SampleDir, req.Run)
}

func expectWholeSample(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, wholeSample) {
		t.Fatalf("got %d bytes", len(data))
	}
}

func TestADroppedDownloadResumesWhereItStopped(t *testing.T) {
	site := &flakySite{}
	server := httptest.NewServer(site)
	defer server.Close()
	site.serve = func(w http.ResponseWriter, r *http.Request, attempt int) {
		if attempt == 0 {
			cutOff(t, w, 20000)
			return
		}
		serveWhole(w, r)
	}
	a, req, path := fetchAgent(t, server)
	route, err := a.fetchSample(context.Background(), req, path)
	if err != nil || route != "public" {
		t.Fatalf("%s %v", route, err)
	}
	expectWholeSample(t, path)
	if got := site.seen(); len(got) != 2 || got[0] != "" || got[1] != "bytes=20000-" {
		t.Fatalf("the second try must ask for the rest only: %q", got)
	}
}

func TestAStalledDownloadIsAbandonedAndResumed(t *testing.T) {
	site := &flakySite{}
	server := httptest.NewServer(site)
	defer server.Close()
	site.serve = func(w http.ResponseWriter, r *http.Request, attempt int) {
		if attempt == 0 {
			w.Header().Set("Content-Length", strconv.Itoa(len(wholeSample)))
			if _, err := w.Write(wholeSample[:1000]); err != nil {
				t.Error(err)
			}
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		serveWhole(w, r)
	}
	a, req, path := fetchAgent(t, server)
	if _, err := a.fetchSample(context.Background(), req, path); err != nil {
		t.Fatal(err)
	}
	expectWholeSample(t, path)
	if got := site.seen(); len(got) != 2 || got[1] != "bytes=1000-" {
		t.Fatalf("%q", got)
	}
}

func TestAServerThatIgnoresTheRangeRestartsTheFile(t *testing.T) {
	site := &flakySite{}
	server := httptest.NewServer(site)
	defer server.Close()
	site.serve = func(w http.ResponseWriter, r *http.Request, attempt int) {
		if attempt == 0 {
			cutOff(t, w, 5000)
			return
		}
		if _, err := w.Write(wholeSample); err != nil {
			t.Error(err)
		}
	}
	a, req, path := fetchAgent(t, server)
	if _, err := a.fetchSample(context.Background(), req, path); err != nil {
		t.Fatal(err)
	}
	expectWholeSample(t, path)
}

func TestAWrongRangeIsThrownAwayAndFetchedAgain(t *testing.T) {
	site := &flakySite{}
	server := httptest.NewServer(site)
	defer server.Close()
	site.serve = func(w http.ResponseWriter, r *http.Request, attempt int) {
		switch attempt {
		case 0:
			cutOff(t, w, 5000)
		case 1:
			w.Header().Set("Content-Range", "bytes 0-9/"+strconv.Itoa(len(wholeSample)))
			w.WriteHeader(http.StatusPartialContent)
			if _, err := w.Write(wholeSample[:10]); err != nil {
				t.Error(err)
			}
		default:
			serveWhole(w, r)
		}
	}
	a, req, path := fetchAgent(t, server)
	if _, err := a.fetchSample(context.Background(), req, path); err != nil {
		t.Fatal(err)
	}
	expectWholeSample(t, path)
	if got := site.seen(); len(got) != 3 || got[2] != "" {
		t.Fatalf("after a wrong range the file must start over: %q", got)
	}
}

func TestAPublicLinkThatKeepsFailingGivesWayToTheGateway(t *testing.T) {
	site := &flakySite{}
	server := httptest.NewServer(site)
	defer server.Close()
	site.serve = func(w http.ResponseWriter, _ *http.Request, _ int) {
		http.Error(w, "bad gateway", http.StatusBadGateway)
	}
	a, req, path := fetchAgent(t, server)
	route, err := a.fetchSample(context.Background(), req, path)
	if err == nil || route != "gateway" {
		t.Fatalf("%s %v", route, err)
	}
	if got := site.seen(); len(got) != publicTriesWithoutProgress {
		t.Fatalf("%d tries", len(got))
	}
}

func TestAnExpiredPublicLinkIsNotRetried(t *testing.T) {
	site := &flakySite{}
	server := httptest.NewServer(site)
	defer server.Close()
	site.serve = func(w http.ResponseWriter, r *http.Request, _ int) { http.NotFound(w, r) }
	a, req, path := fetchAgent(t, server)
	if _, err := a.fetchSample(context.Background(), req, path); err == nil {
		t.Fatal("no source had the sample")
	}
	if got := site.seen(); len(got) != 1 {
		t.Fatalf("%d tries", len(got))
	}
}

func TestATamperedDownloadIsNotKept(t *testing.T) {
	site := &flakySite{}
	server := httptest.NewServer(site)
	defer server.Close()
	site.serve = func(w http.ResponseWriter, _ *http.Request, _ int) {
		if _, err := w.Write(bytes.ToUpper(wholeSample)); err != nil {
			t.Error(err)
		}
	}
	a, req, path := fetchAgent(t, server)
	if _, err := a.fetchSample(context.Background(), req, path); err == nil {
		t.Fatal("a sample that does not match its digest was accepted")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the tampered file must be removed: %v", err)
	}
	if got := site.seen(); len(got) != 1 {
		t.Fatalf("a digest mismatch is not a network blip: %d tries", len(got))
	}
}

func TestADownloadThatCrawlsBelowTheFloorIsReconnected(t *testing.T) {
	site := &flakySite{}
	server := httptest.NewServer(site)
	defer server.Close()
	site.serve = func(w http.ResponseWriter, r *http.Request, attempt int) {
		if attempt == 0 {
			w.Header().Set("Content-Length", strconv.Itoa(len(wholeSample)))
			for sent := 0; sent < 1000; sent += 10 {
				if _, err := w.Write(wholeSample[sent : sent+10]); err != nil {
					return
				}
				w.(http.Flusher).Flush()
				select {
				case <-r.Context().Done():
					return
				case <-time.After(50 * time.Millisecond):
				}
			}
			<-r.Context().Done()
			return
		}
		serveWhole(w, r)
	}
	a, req, path := fetchAgent(t, server)
	a.Timings.Floor = 4 << 10
	started := time.Now()
	if _, err := a.fetchSample(context.Background(), req, path); err != nil {
		t.Fatal(err)
	}
	expectWholeSample(t, path)
	if got := site.seen(); len(got) != 2 || !strings.HasPrefix(got[1], "bytes=") {
		t.Fatalf("a trickle that never stops but stays below the floor must be dropped and resumed: %q", got)
	}
	if time.Since(started) > 2*time.Second {
		t.Fatalf("the crawl was not caught within a window: %s", time.Since(started))
	}
}
