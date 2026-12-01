package executor

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"rea-anything/server/internal/sandbox"
)

var cachedBytes = []byte("a sample that was fetched once")

func cacheFixture(t *testing.T) (sampleCache, RunRequest, string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, CacheDirName)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(cachedBytes)
	req := RunRequest{Run: "r1", SampleSHA256: hex.EncodeToString(sum[:]), SampleBytes: int64(len(cachedBytes)), SampleExpires: time.Now().Add(time.Hour).Unix()}
	return sampleCache{dir: dir, limit: 1 << 20, now: time.Now}, req, root
}

func writeSample(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAKeptSampleServesTheNextRunWithoutAFetch(t *testing.T) {
	c, req, root := cacheFixture(t)
	first := filepath.Join(root, "first")
	writeSample(t, first, cachedBytes)
	if err := c.keepWhole(req, first); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(first); err != nil {
		t.Fatal(err)
	}
	second := filepath.Join(root, "second")
	hit, err := c.claim(req, second)
	if err != nil || !hit {
		t.Fatalf("hit %t, %v", hit, err)
	}
	if data, err := os.ReadFile(second); err != nil || !bytes.Equal(data, cachedBytes) {
		t.Fatalf("%q %v", data, err)
	}
	info, err := os.Stat(c.whole(req.SampleSHA256))
	if err != nil || info.ModTime().Unix() != req.SampleExpires {
		t.Fatalf("the cached copy must expire with the upload: %v %v", info, err)
	}
}

func TestATamperedCachedSampleIsThrownAwayAndFetchedAgain(t *testing.T) {
	c, req, root := cacheFixture(t)
	first := filepath.Join(root, "first")
	writeSample(t, first, cachedBytes)
	if err := c.keepWhole(req, first); err != nil {
		t.Fatal(err)
	}
	writeSample(t, c.whole(req.SampleSHA256), []byte("something else entirely......"))
	if err := os.Chtimes(c.whole(req.SampleSHA256), time.Unix(req.SampleExpires, 0), time.Unix(req.SampleExpires, 0)); err != nil {
		t.Fatal(err)
	}
	if hit, err := c.claim(req, filepath.Join(root, "second")); hit || err != nil {
		t.Fatalf("a cached sample that does not match its digest must not be used: %t %v", hit, err)
	}
	if _, err := os.Stat(c.whole(req.SampleSHA256)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the bad copy must be dropped: %v", err)
	}
}

func TestAnInterruptedDownloadIsResumedByTheNextRun(t *testing.T) {
	c, req, root := cacheFixture(t)
	first := filepath.Join(root, "first")
	writeSample(t, first, cachedBytes[:10])
	if err := c.keepPartial(req, first); err != nil {
		t.Fatal(err)
	}
	second := filepath.Join(root, "second")
	hit, err := c.claim(req, second)
	if hit || err != nil {
		t.Fatalf("a partial sample is not a hit: %t %v", hit, err)
	}
	if sizeOf(second) != 10 {
		t.Fatalf("the next run must start from the bytes already here, got %d", sizeOf(second))
	}
}

func TestNothingIsKeptPastTheUploadsOwnExpiry(t *testing.T) {
	c, req, root := cacheFixture(t)
	req.SampleExpires = time.Now().Add(-time.Minute).Unix()
	first := filepath.Join(root, "first")
	writeSample(t, first, cachedBytes)
	if err := c.keepWhole(req, first); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.whole(req.SampleSHA256)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("an expired upload must not be cached")
	}
	req.SampleExpires = 0
	if err := c.keepWhole(req, first); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.whole(req.SampleSHA256)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("a run without an expiry must not be cached")
	}
	req.SampleExpires = time.Now().Add(72 * time.Hour).Unix()
	if until, ok := c.until(req); !ok || time.Until(until) > cacheLifeCap {
		t.Fatalf("the cache never keeps a sample longer than %s: %s", cacheLifeCap, until)
	}
}

func TestTheSweepRemovesExpiredJunkAndTheExcess(t *testing.T) {
	c, _, _ := cacheFixture(t)
	c.limit = 25
	put := func(name string, size int, expires time.Time) {
		path := filepath.Join(c.dir, name)
		writeSample(t, path, bytes.Repeat([]byte("x"), size))
		if err := os.Chtimes(path, expires, expires); err != nil {
			t.Fatal(err)
		}
	}
	soon, later := time.Now().Add(time.Hour), time.Now().Add(2*time.Hour)
	expired := strings.Repeat("a", 64)
	kept := strings.Repeat("b", 64)
	evicted := strings.Repeat("c", 64) + partialSuffix
	put(expired, 5, time.Now().Add(-time.Second))
	put(kept, 20, later)
	put(evicted, 10, soon)
	put("not-a-sample", 1, later)
	removed, err := c.sweep()
	if err != nil || removed != 3 {
		t.Fatalf("removed %d, %v", removed, err)
	}
	left, err := os.ReadDir(c.dir)
	if err != nil || len(left) != 1 || left[0].Name() != kept {
		t.Fatalf("only the sample that fits and expires last may stay: %v %v", left, err)
	}
}

type countingEngine struct {
	fakeEngine
	codes []int
	runs  int
}

func (e *countingEngine) Run(ctx context.Context, spec sandbox.Spec, handle func(io.Reader)) (sandbox.Exit, error) {
	e.mu.Lock()
	e.exit = sandbox.Exit{Code: e.codes[min(e.runs, len(e.codes)-1)]}
	e.runs++
	e.mu.Unlock()
	return e.fakeEngine.Run(ctx, spec, handle)
}

type lockedLog struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

func TestARetryOfAFailedRunStartsFromTheCachedSample(t *testing.T) {
	f := newFixture(t, fastTimings())
	engine := &countingEngine{codes: []int{1, 0}}
	a := f.agent(engine, nullRecorder{})
	a.CacheBytes = 1 << 20
	logs := &lockedLog{}
	a.Log = log.New(logs, "", 0)
	defer runAgent(t, a)()
	spec := f.sampledSpec()
	spec.Remote.Expires = time.Now().Add(time.Hour)
	for attempt := range 2 {
		done, stop := f.start(spec, "")
		if got := <-done; got.err != nil {
			t.Fatalf("attempt %d: %+v", attempt, got)
		}
		stop()
	}
	if strings.Count(logs.String(), ", gateway)") != 1 || strings.Count(logs.String(), ", cache)") != 1 {
		t.Fatalf("the retry must reuse the sample the failed run fetched:\n%s", logs.String())
	}
	cached := filepath.Join(a.SampleDir, CacheDirName, spec.Remote.SHA256)
	if _, err := os.Stat(cached); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a run that ended cleanly must not leave its sample behind: %v", err)
	}
}
