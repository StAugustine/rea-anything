package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"rea-anything/server/internal/profile"
	"rea-anything/server/internal/sandbox"
)

const (
	testToken   = "0123456789abcdef0123456789abcdef-token"
	platformKey = "sk-platform-secret-never-on-the-wire"
	testRunner  = "runner-digest"
	testImage   = "rea-runner"
)

var roomy = Resources{MemoryBytes: 8 << 30, CPUs: 4, PIDs: 1024}

type wire struct {
	mu   sync.Mutex
	sent bytes.Buffer
}

func (w *wire) record(data []byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.sent.Write(data)
}

func (w *wire) contains(text string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.Contains(w.sent.String(), text)
}

type fixture struct {
	t       *testing.T
	gateway *Gateway
	server  *httptest.Server
	logs    *strings.Builder
	wire    *wire
	digest  string
	sample  string
	down    *atomic.Bool
}

func newFixture(t *testing.T, timings Timings) *fixture {
	t.Helper()
	digest, err := profile.Digest()
	if err != nil {
		t.Fatal(err)
	}
	logs := &strings.Builder{}
	var mu sync.Mutex
	g, err := NewGateway(Config{
		Token: testToken, RunnerDigest: testRunner, ProfileDigest: digest,
		Minimum: Resources{MemoryBytes: 6 << 30, CPUs: 2, PIDs: 512}, Timings: timings,
		Now: time.Now, Log: log.New(&lockedWriter{mu: &mu, w: logs}, "", 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	seen := &wire{}
	down := &atomic.Bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down.Load() {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		recorder := &teeWriter{ResponseWriter: w, wire: seen}
		g.ServeHTTP(recorder, r)
	}))
	t.Cleanup(server.Close)
	sample := filepath.Join(t.TempDir(), "sample")
	if err := os.WriteFile(sample, []byte("program bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	return &fixture{t: t, gateway: g, server: server, logs: logs, wire: seen, digest: digest, sample: sample, down: down}
}

type lockedWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

type teeWriter struct {
	http.ResponseWriter
	wire *wire
}

func (t *teeWriter) Write(p []byte) (int, error) {
	t.wire.record(p)
	return t.ResponseWriter.Write(p)
}

func fastTimings() Timings {
	return Timings{
		PollWait: 200 * time.Millisecond, SessionIdle: 2 * time.Second, RunSilence: 300 * time.Millisecond,
		TakeWait: 300 * time.Millisecond, ExitWait: 300 * time.Millisecond, Tick: 20 * time.Millisecond,
	}
}

func (f *fixture) call(method, path, token string, body any, header map[string]string) (int, []byte) {
	f.t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			f.t.Fatal(err)
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, f.server.URL+path, reader)
	if err != nil {
		f.t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for key, value := range header {
		req.Header.Set(key, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			f.t.Error(err)
		}
	}()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		f.t.Fatal(err)
	}
	return resp.StatusCode, data
}

func (f *fixture) hello(lanes int) string {
	f.t.Helper()
	code, data := f.call(http.MethodPost, routeHello, testToken, Hello{Protocol: Protocol, Executor: "mac", Arch: "arm64", RunnerDigest: testRunner, ProfileDigest: f.digest, Lanes: lanes, Ceiling: roomy}, nil)
	if code != http.StatusOK {
		f.t.Fatalf("hello: %d %s", code, data)
	}
	var welcome Welcome
	if err := json.Unmarshal(data, &welcome); err != nil {
		f.t.Fatal(err)
	}
	return welcome.Session
}

func (f *fixture) next(sessionID string) (int, RunRequest) {
	f.t.Helper()
	code, data := f.call(http.MethodPost, routeNext, testToken, Poll{Session: sessionID}, nil)
	var req RunRequest
	if code == http.StatusOK {
		if err := json.Unmarshal(data, &req); err != nil {
			f.t.Fatal(err)
		}
	}
	return code, req
}

func (f *fixture) batch(sessionID, run string, seq int64, data string) (int, BatchReply) {
	f.t.Helper()
	code, body := f.call(http.MethodPost, routeRuns+run+"/"+partOutput, testToken, Batch{Session: sessionID, Seq: seq, Data: []byte(data), Sandbox: true}, nil)
	var r BatchReply
	if code == http.StatusOK {
		if err := json.Unmarshal(body, &r); err != nil {
			f.t.Fatal(err)
		}
	}
	return code, r
}

func (f *fixture) spec() sandbox.Spec {
	intent := profile.Intent{Kind: "elf"}
	chosen, err := intent.Profile()
	if err != nil {
		f.t.Fatal(err)
	}
	return sandbox.Spec{
		Name: "rea-job-j1", Image: testImage, Command: chosen.Command(),
		Env:        []string{"ZENMUX_API_KEY=" + platformKey},
		SamplePath: "/host/path", SampleTarget: chosen.SampleTarget, Network: "rea-sandbox",
		MemoryBytes: 4 << 30, CPUs: 2, PIDs: 512,
		Remote: &sandbox.Remote{Job: "j1", Intent: intent, LocalSample: f.sample, SHA256: "abc", Bytes: 13, Analysis: 90 * time.Second},
	}
}

type outcome struct {
	exit   sandbox.Exit
	err    error
	stdout string
}

func (f *fixture) start(spec sandbox.Spec, stopAfter string) (<-chan outcome, func()) {
	f.t.Helper()
	remote := f.gateway.Sandbox(testImage)
	ctx, cancel := context.WithTimeout(context.Background(), remote.Staging(13)+2*time.Minute)
	laneCtx, release, err := remote.Reserve(ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	done := make(chan outcome, 1)
	go func() {
		var got strings.Builder
		exit, err := remote.Run(laneCtx, spec, func(r io.Reader) {
			buffer := make([]byte, 1)
			for {
				n, err := r.Read(buffer)
				got.Write(buffer[:n])
				if err != nil || (stopAfter != "" && strings.Contains(got.String(), stopAfter)) {
					return
				}
			}
		})
		done <- outcome{exit: exit, err: err, stdout: got.String()}
	}()
	return done, func() { release(); cancel() }
}

func TestGatewayRefusesWithoutTheToken(t *testing.T) {
	f := newFixture(t, fastTimings())
	for _, token := range []string{"", "wrong-token-wrong-token-wrong-token-wrong"} {
		for _, path := range []string{routeHello, routeNext, routeRuns + "x/" + partOutput} {
			if code, _ := f.call(http.MethodPost, path, token, Poll{}, nil); code != http.StatusUnauthorized {
				t.Fatalf("%s with %q: %d", path, token, code)
			}
		}
	}
}

func TestGatewayNeedsAStrongTokenAndDigests(t *testing.T) {
	quiet := log.New(io.Discard, "", 0)
	cases := map[string]Config{
		"short token":       {Token: "short", RunnerDigest: "r", ProfileDigest: "p", Now: time.Now, Log: quiet},
		"no runner digest":  {Token: testToken, ProfileDigest: "p", Now: time.Now, Log: quiet},
		"no profile digest": {Token: testToken, RunnerDigest: "r", Now: time.Now, Log: quiet},
	}
	for name, config := range cases {
		if _, err := NewGateway(config); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestHelloRefusesAMismatchedExecutor(t *testing.T) {
	f := newFixture(t, fastTimings())
	good := Hello{Protocol: Protocol, Executor: "mac", Arch: "arm64", RunnerDigest: testRunner, ProfileDigest: f.digest, Lanes: 1, Ceiling: roomy}
	cases := map[string]func(*Hello){
		"runner digest":  func(h *Hello) { h.RunnerDigest = "other" },
		"profile digest": func(h *Hello) { h.ProfileDigest = "other" },
		"no lanes":       func(h *Hello) { h.Lanes = 0 },
		"too many lanes": func(h *Hello) { h.Lanes = maxLanes + 1 },
		"small memory":   func(h *Hello) { h.Ceiling.MemoryBytes = 1 << 30 },
		"bad name":       func(h *Hello) { h.Executor = "../mac" },
	}
	for name, change := range cases {
		h := good
		change(&h)
		if code, _ := f.call(http.MethodPost, routeHello, testToken, h, nil); code != http.StatusConflict {
			t.Errorf("%s: %d", name, code)
		}
	}
}

func TestARunTravelsToTheExecutorAndBack(t *testing.T) {
	f := newFixture(t, fastTimings())
	sessionID := f.hello(1)
	done, stop := f.start(f.spec(), "")
	defer stop()
	code, req := f.next(sessionID)
	if code != http.StatusOK || req.Job != "j1" || req.Intent.Kind != "elf" || req.SampleSHA256 != "abc" || req.TimeoutSeconds < 1 || req.Limits.MemoryBytes != 4<<30 {
		t.Fatalf("%d %+v", code, req)
	}
	header := map[string]string{sampleToken: req.SampleToken}
	if code, data := f.call(http.MethodGet, routeRuns+req.Run+"/"+partSample, testToken, nil, header); code != http.StatusOK || string(data) != "program bytes" {
		t.Fatalf("sample: %d %q", code, data)
	}
	if code, _ := f.call(http.MethodGet, routeRuns+req.Run+"/"+partSample, testToken, nil, header); code != http.StatusForbidden {
		t.Fatalf("the sample token must work once: %d", code)
	}
	if code, r := f.batch(sessionID, req.Run, 0, "line one\n"); code != http.StatusOK || r.Cancel {
		t.Fatalf("%d %+v", code, r)
	}
	if code, _ := f.batch(sessionID, req.Run, 0, "line one\n"); code != http.StatusOK {
		t.Fatalf("a repeated batch is ignored, not refused: %d", code)
	}
	if code, _ := f.batch(sessionID, req.Run, 2, "skipped\n"); code != http.StatusConflict {
		t.Fatalf("a gap must be refused: %d", code)
	}
	if code, _ := f.batch(sessionID, req.Run, 1, "line two\n"); code != http.StatusOK {
		t.Fatal(code)
	}
	if code, _ := f.call(http.MethodPost, routeRuns+req.Run+"/"+partExit, testToken, Exit{Session: sessionID, Code: 3, Diagnostics: strings.Repeat("x", 3*diagnosticsCap)}, nil); code != http.StatusNoContent {
		t.Fatal(code)
	}
	got := <-done
	if got.err != nil || got.exit.Code != 3 || got.stdout != "line one\nline two\n" || len(got.exit.Diagnostics) != diagnosticsCap {
		t.Fatalf("%+v", got)
	}
	if f.wire.contains(platformKey) {
		t.Fatal("the platform key went to the executor")
	}
	if code, _ := f.batch(sessionID, req.Run, 2, "late\n"); code != http.StatusNotFound {
		t.Fatalf("a finished run must answer 404 so the executor stops: %d", code)
	}
}

func TestStoppingEarlyAsksTheExecutorToCancel(t *testing.T) {
	f := newFixture(t, fastTimings())
	sessionID := f.hello(1)
	done, stop := f.start(f.spec(), "budget")
	defer stop()
	_, req := f.next(sessionID)
	if code, _ := f.batch(sessionID, req.Run, 0, "over budget\n"); code != http.StatusOK {
		t.Fatal(code)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		_, r := f.batch(sessionID, req.Run, 1, "")
		if r.Cancel {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the executor was never told to cancel")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if code, _ := f.call(http.MethodPost, routeRuns+req.Run+"/"+partExit, testToken, Exit{Session: sessionID, Code: 137}, nil); code != http.StatusNoContent {
		t.Fatal(code)
	}
	if got := <-done; got.err != nil || got.exit.Code != 137 {
		t.Fatalf("%+v", got)
	}
}

func TestASilentExecutorLosesTheRun(t *testing.T) {
	f := newFixture(t, fastTimings())
	sessionID := f.hello(1)
	done, stop := f.start(f.spec(), "")
	defer stop()
	if code, _ := f.next(sessionID); code != http.StatusOK {
		t.Fatal(code)
	}
	if got := <-done; !errors.Is(got.err, ErrExecutorLost) || !errors.Is(got.err, sandbox.ErrNotStarted) {
		t.Fatalf("a run lost before its sandbox was announced never started: %+v", got)
	}
}

func TestARunLostAfterItsSandboxWasAnnouncedMayHaveStarted(t *testing.T) {
	f := newFixture(t, fastTimings())
	sessionID := f.hello(1)
	done, stop := f.start(f.spec(), "")
	defer stop()
	code, req := f.next(sessionID)
	if code != http.StatusOK {
		t.Fatal(code)
	}
	if code, _ := f.batch(sessionID, req.Run, 0, ""); code != http.StatusOK {
		t.Fatal(code)
	}
	if got := <-done; !errors.Is(got.err, ErrExecutorLost) || errors.Is(got.err, sandbox.ErrNotStarted) {
		t.Fatalf("once announced, a lost run must not be retried elsewhere: %+v", got)
	}
}

func TestAHeartbeatWithoutTheSandboxStillCountsAsNotStarted(t *testing.T) {
	f := newFixture(t, fastTimings())
	sessionID := f.hello(1)
	done, stop := f.start(f.spec(), "")
	defer stop()
	code, req := f.next(sessionID)
	if code != http.StatusOK {
		t.Fatal(code)
	}
	if code, _ := f.call(http.MethodPost, routeRuns+req.Run+"/"+partOutput, testToken, Batch{Session: sessionID, Seq: 0}, nil); code != http.StatusOK {
		t.Fatal(code)
	}
	if code, _ := f.call(http.MethodPost, routeRuns+req.Run+"/"+partExit, testToken, Exit{Session: sessionID, Code: refusedExit, Diagnostics: "the sample could not be fetched"}, nil); code != http.StatusNoContent {
		t.Fatal(code)
	}
	if got := <-done; !errors.Is(got.err, sandbox.ErrNotStarted) || got.exit.Code != refusedExit {
		t.Fatalf("%+v", got)
	}
}

func TestAnUntakenRunIsLost(t *testing.T) {
	f := newFixture(t, fastTimings())
	f.hello(1)
	done, stop := f.start(f.spec(), "")
	defer stop()
	if got := <-done; !errors.Is(got.err, ErrExecutorLost) || !errors.Is(got.err, sandbox.ErrNotStarted) {
		t.Fatalf("%+v", got)
	}
}

func TestTheGatewayResumesASampleFromAnOffset(t *testing.T) {
	f := newFixture(t, fastTimings())
	sessionID := f.hello(1)
	_, stop := f.start(f.spec(), "")
	defer stop()
	code, req := f.next(sessionID)
	if code != http.StatusOK {
		t.Fatal(code)
	}
	header := map[string]string{sampleToken: req.SampleToken, "Range": "bytes=8-"}
	if code, data := f.call(http.MethodGet, routeRuns+req.Run+"/"+partSample, testToken, nil, header); code != http.StatusPartialContent || string(data) != "bytes" {
		t.Fatalf("%d %q", code, data)
	}
}

func TestANewHelloRetiresTheOldSession(t *testing.T) {
	f := newFixture(t, fastTimings())
	old := f.hello(1)
	f.hello(1)
	if code, _ := f.next(old); code != http.StatusConflict {
		t.Fatalf("the old session must be refused so the executor says hello again: %d", code)
	}
	if code, _ := f.next("never-issued"); code != http.StatusConflict {
		t.Fatalf("unknown session: %d", code)
	}
}

func TestRunRefusesAnythingButTheIntentsAnalysis(t *testing.T) {
	f := newFixture(t, fastTimings())
	f.hello(1)
	remote := f.gateway.Sandbox(testImage)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := remote.Run(ctx, f.spec(), func(io.Reader) {}); err == nil {
		t.Fatal("ran without a reserved lane")
	}
	laneCtx, release, err := remote.Reserve(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	cases := map[string]func(*sandbox.Spec){
		"other command": func(s *sandbox.Spec) { s.Command = []string{"sh", "-c", "id"} },
		"other image":   func(s *sandbox.Spec) { s.Image = "attacker/image" },
		"no intent":     func(s *sandbox.Spec) { s.Remote = nil },
		"unknown kind":  func(s *sandbox.Spec) { s.Remote.Intent.Kind = "gameboy" },
	}
	for name, change := range cases {
		spec := f.spec()
		change(&spec)
		if _, err := remote.Run(laneCtx, spec, func(io.Reader) {}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestReserveWaitsForAFreeLane(t *testing.T) {
	f := newFixture(t, fastTimings())
	remote := f.gateway.Sandbox(testImage)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, _, err := remote.Reserve(ctx); err == nil {
		t.Fatal("reserved a lane with no executor")
	}
	if remote.HasRoom() {
		t.Fatal("room reported with no executor")
	}
	f.hello(1)
	if !remote.HasRoom() {
		t.Fatal("an idle executor must report room")
	}
	first, release, err := remote.Reserve(context.Background())
	if err != nil || first == nil {
		t.Fatal(err)
	}
	if remote.HasRoom() {
		t.Fatal("a busy executor must not report room")
	}
	waiting, cancelWait := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancelWait()
	if _, _, err := remote.Reserve(waiting); err == nil {
		t.Fatal("reserved more lanes than the executor has")
	}
	release()
	release()
	if _, again, err := remote.Reserve(context.Background()); err != nil {
		t.Fatal(err)
	} else {
		again()
	}
	f.hello(2)
	for range 2 {
		if _, _, err := remote.Reserve(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
}

type progressLog struct {
	mu   sync.Mutex
	seen []Progress
}

func (p *progressLog) record(fetched int64, started bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.seen = append(p.seen, Progress{Fetched: fetched, Started: started})
}

func (p *progressLog) waitFor(t *testing.T, want Progress) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		p.mu.Lock()
		last := Progress{Fetched: -1}
		if len(p.seen) > 0 {
			last = p.seen[len(p.seen)-1]
		}
		p.mu.Unlock()
		if last == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("progress never reached %+v: %+v", want, p.seen)
}

func TestTheHostHearsHowMuchOfTheSampleArrivedAndWhenTheSandboxStarts(t *testing.T) {
	f := newFixture(t, fastTimings())
	sessionID := f.hello(1)
	heard := &progressLog{}
	spec := f.spec()
	spec.Remote.Progress = heard.record
	done, stop := f.start(spec, "")
	defer stop()
	code, req := f.next(sessionID)
	if code != http.StatusOK {
		t.Fatal(code)
	}
	heard.waitFor(t, Progress{})
	post := func(b Batch) {
		t.Helper()
		b.Session = sessionID
		if code, _ := f.call(http.MethodPost, routeRuns+req.Run+"/"+partOutput, testToken, b, nil); code != http.StatusOK {
			t.Fatal(code)
		}
	}
	post(Batch{Seq: 0, Fetched: 7})
	heard.waitFor(t, Progress{Fetched: 7})
	post(Batch{Seq: 1, Fetched: 4})
	post(Batch{Seq: 2, Fetched: 1 << 40})
	heard.waitFor(t, Progress{Fetched: 13})
	post(Batch{Seq: 3, Fetched: 13, Sandbox: true})
	heard.waitFor(t, Progress{Fetched: 13, Started: true})
	if code, _ := f.call(http.MethodPost, routeRuns+req.Run+"/"+partExit, testToken, Exit{Session: sessionID}, nil); code != http.StatusNoContent {
		t.Fatal(code)
	}
	<-done
	for _, p := range heard.seen {
		if p.Fetched == 4 && !p.Started {
			t.Fatalf("progress must never go backwards: %+v", heard.seen)
		}
	}
}

func TestRunTrafficKeepsABusyExecutorAlive(t *testing.T) {
	f := newFixture(t, fastTimings())
	sessionID := f.hello(2)
	remote := f.gateway.Sandbox(testImage)
	var runs []string
	var outcomes []<-chan outcome
	for range 2 {
		done, stop := f.start(f.spec(), "")
		defer stop()
		code, req := f.next(sessionID)
		if code != http.StatusOK {
			t.Fatal(code)
		}
		runs = append(runs, req.Run)
		outcomes = append(outcomes, done)
	}
	quietFor := f.gateway.timings.SessionIdle + f.gateway.timings.SessionIdle/2
	for seq, until := int64(0), time.Now().Add(quietFor); time.Now().Before(until); seq++ {
		for _, run := range runs {
			if code, _ := f.batch(sessionID, run, seq, ""); code != http.StatusOK {
				t.Fatalf("batch %d of %s: %d", seq, run, code)
			}
		}
		if remote.HasRoom() {
			t.Fatal("a busy executor must not report room")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if strings.Contains(f.logs.String(), "went quiet") {
		t.Fatalf("an executor whose lanes are all running was declared quiet:\n%s", f.logs.String())
	}
	for i, run := range runs {
		if code, _ := f.call(http.MethodPost, routeRuns+run+"/"+partExit, testToken, Exit{Session: sessionID, Code: 0}, nil); code != http.StatusNoContent {
			t.Fatal(code)
		}
		if got := <-outcomes[i]; got.err != nil {
			t.Fatalf("run %s: %+v", run, got)
		}
	}
}

func TestTheSampleStaysFetchableForTheWholeTransferBudget(t *testing.T) {
	f := newFixture(t, fastTimings())
	f.gateway.publicBase = "https://rea.example"
	sessionID := f.hello(1)
	spec := f.spec()
	spec.Remote.Upload = "u1"
	_, stop := f.start(spec, "")
	defer stop()
	code, req := f.next(sessionID)
	if code != http.StatusOK {
		t.Fatal(code)
	}
	parts := strings.Split(strings.TrimPrefix(req.SampleURL, "https://rea.example"+SampleLinkPath), "/")
	if len(parts) != 3 {
		t.Fatalf("link %q", req.SampleURL)
	}
	transfer := time.Duration(req.TransferSeconds) * time.Second
	if transfer != TransferBudget(13) || req.TimeoutSeconds != 90 {
		t.Fatalf("transfer %s and analysis %ds must be separate budgets", transfer, req.TimeoutSeconds)
	}
	if !SampleLinkValid(f.gateway.sampleKey, parts[0], parts[1], parts[2], time.Now().Add(transfer-time.Second)) {
		t.Fatal("the public sample link must stay valid for the whole transfer budget")
	}
	if SampleLinkValid(f.gateway.sampleKey, parts[0], parts[1], parts[2], time.Now().Add(transfer+time.Minute)) {
		t.Fatal("the public sample link must not outlive the transfer budget")
	}
	f.gateway.mu.Lock()
	expires := f.gateway.runs[req.Run].sampleExpires
	f.gateway.mu.Unlock()
	if time.Until(expires) < transfer-time.Second || time.Until(expires) > transfer+time.Second {
		t.Fatalf("the gateway sample token expires at %s, not at the end of the transfer budget", expires)
	}
}

func TestASampleLinkCoversTheLongestRun(t *testing.T) {
	key := SampleKey(testToken)
	now := time.Now()
	link := SampleLink("https://rea.example", key, "u1", now.Add(maxRunSeconds*time.Second))
	parts := strings.Split(strings.TrimPrefix(link, "https://rea.example"+SampleLinkPath), "/")
	if !SampleLinkValid(key, parts[0], parts[1], parts[2], now) {
		t.Fatal("a link that lasts as long as the longest run must be accepted")
	}
}

func TestASampleThatArrivesTooLateIsNotRetriedAsIfNeverStarted(t *testing.T) {
	f := newFixture(t, fastTimings())
	sessionID := f.hello(1)
	done, stop := f.start(f.spec(), "")
	defer stop()
	code, req := f.next(sessionID)
	if code != http.StatusOK {
		t.Fatal(code)
	}
	if code, _ := f.call(http.MethodPost, routeRuns+req.Run+"/"+partExit, testToken, Exit{Session: sessionID, Code: refusedExit, TimedOut: true, Diagnostics: "the sample transfer did not finish in time"}, nil); code != http.StatusNoContent {
		t.Fatal(code)
	}
	got := <-done
	if !errors.Is(got.err, sandbox.ErrSampleTransfer) || errors.Is(got.err, sandbox.ErrNotStarted) {
		t.Fatalf("a transfer that ran out of time must be told apart from a run that never started: %+v", got)
	}
}
