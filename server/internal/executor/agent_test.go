package executor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"rea-anything/server/internal/cost"
	"rea-anything/server/internal/dshrun"
	"rea-anything/server/internal/sandbox"
)

const executorKey = "sk-executor-own-key-0123456789"

type fakeEngine struct {
	mu      sync.Mutex
	chunks  []string
	block   bool
	exit    sandbox.Exit
	specs   []sandbox.Spec
	samples []string
	stopped bool
	fail    error
}

func (e *fakeEngine) Run(ctx context.Context, spec sandbox.Spec, handle func(io.Reader)) (sandbox.Exit, error) {
	data, err := os.ReadFile(spec.SamplePath)
	e.mu.Lock()
	e.specs = append(e.specs, spec)
	if err == nil {
		e.samples = append(e.samples, string(data))
	}
	e.mu.Unlock()
	reader, writer := io.Pipe()
	go func() {
		for _, chunk := range e.chunks {
			if _, err := io.WriteString(writer, chunk); err != nil {
				return
			}
		}
		if e.block {
			<-ctx.Done()
			e.mu.Lock()
			e.stopped = true
			e.mu.Unlock()
		}
		writer.CloseWithError(ctx.Err())
	}()
	handle(reader)
	if closeErr := reader.Close(); closeErr != nil {
		return sandbox.Exit{}, closeErr
	}
	return e.exit, e.fail
}

type nullRecorder struct{ refuse bool }

func (n nullRecorder) Record(cost.Usage) error {
	if n.refuse {
		return cost.ErrDailyBudgetExceeded
	}
	return nil
}

func (nullRecorder) Spent() float64 { return 0 }

func (f *fixture) agent(engine Engine, recorder nullRecorder) *Agent {
	dir := f.t.TempDir()
	return &Agent{
		Name: "mac", Server: f.server.URL, Token: testToken, Client: http.DefaultClient, Engine: engine,
		Image: testImage, Network: "rea-sandbox", RunnerProxy: "http://proxy:3128", Key: executorKey,
		RunnerDigest: testRunner, ProfileDigest: f.digest, Arch: "arm64", Lanes: 1, Ceiling: roomy,
		SampleDir: dir, HostSampleDir: dir,
		Recorder: func(context.Context, string) (dshrun.Recorder, error) { return recorder, nil },
		Limits:   dshrun.Limits{MaxSteps: 50, MaxTokens: 1 << 40, Timeout: time.Minute},
		Timings:  AgentTimings{Beat: 100 * time.Millisecond, GiveUp: 400 * time.Millisecond, Retry: 50 * time.Millisecond, Backoff: 10 * time.Millisecond, Stall: 300 * time.Millisecond},
		Log:      log.New(io.Discard, "", 0),
	}
}

func (f *fixture) sampledSpec() sandbox.Spec {
	spec := f.spec()
	sum := sha256.Sum256([]byte("program bytes"))
	spec.Remote.SHA256 = hex.EncodeToString(sum[:])
	return spec
}

func runAgent(t *testing.T, a *Agent) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	return func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
}

func TestAnExecutorRunsTheAnalysisAndScrubsItsOwnKey(t *testing.T) {
	f := newFixture(t, fastTimings())
	engine := &fakeEngine{chunks: []string{"line one sk-executor-own", "-key-0123456789 tail\n", "line two\n"}, exit: sandbox.Exit{Code: 0, Diagnostics: "boom " + executorKey}}
	a := f.agent(engine, nullRecorder{})
	defer runAgent(t, a)()
	done, stop := f.start(f.sampledSpec(), "")
	defer stop()
	got := <-done
	if got.err != nil || got.exit.Code != 0 {
		t.Fatalf("%+v", got)
	}
	if strings.Contains(got.stdout, executorKey) || got.stdout != "line one [redacted] tail\nline two\n" {
		t.Fatalf("the executor's key must not reach the host: %q", got.stdout)
	}
	if strings.Contains(got.exit.Diagnostics, executorKey) {
		t.Fatalf("diagnostics leaked the key: %q", got.exit.Diagnostics)
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if len(engine.specs) != 1 || len(engine.samples) != 1 || engine.samples[0] != "program bytes" {
		t.Fatalf("%+v %q", engine.specs, engine.samples)
	}
	spec := engine.specs[0]
	if spec.Env[0] != "ZENMUX_API_KEY="+executorKey || spec.Labels[ExecutorLabel] != "mac" || spec.Image != testImage || spec.Network != "rea-sandbox" {
		t.Fatalf("%+v", spec)
	}
	if _, err := os.Stat(spec.SamplePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the sample must be deleted after the run: %v", err)
	}
}

func TestTheHostCanStopARemoteRun(t *testing.T) {
	f := newFixture(t, fastTimings())
	engine := &fakeEngine{chunks: []string{"step\n"}, block: true, exit: sandbox.Exit{Code: 137}}
	a := f.agent(engine, nullRecorder{})
	defer runAgent(t, a)()
	done, stop := f.start(f.sampledSpec(), "step")
	defer stop()
	got := <-done
	if got.err != nil || got.exit.Code != 137 {
		t.Fatalf("%+v", got)
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if !engine.stopped {
		t.Fatal("the container kept running after the host asked to stop")
	}
}

func TestTheExecutorsOwnBudgetStopsTheRun(t *testing.T) {
	f := newFixture(t, fastTimings())
	step := `{"type":"status","phase":"step_end","usage":{"inputTokens":10,"outputTokens":0}}` + "\n"
	engine := &fakeEngine{chunks: []string{step}, block: true, exit: sandbox.Exit{Code: 137}}
	a := f.agent(engine, nullRecorder{refuse: true})
	defer runAgent(t, a)()
	done, stop := f.start(f.sampledSpec(), "")
	defer stop()
	if got := <-done; got.err != nil || got.exit.Code != 137 {
		t.Fatalf("%+v", got)
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if !engine.stopped {
		t.Fatal("the local budget did not stop the container")
	}
}

func TestATamperedSampleIsNotAnalyzed(t *testing.T) {
	f := newFixture(t, fastTimings())
	engine := &fakeEngine{}
	a := f.agent(engine, nullRecorder{})
	defer runAgent(t, a)()
	spec := f.sampledSpec()
	spec.Remote.SHA256 = strings.Repeat("0", 64)
	done, stop := f.start(spec, "")
	defer stop()
	if got := <-done; !errors.Is(got.err, sandbox.ErrNotStarted) || got.exit.Code != refusedExit {
		t.Fatalf("a run refused before its sandbox must say it never started: %+v", got)
	}
	if len(engine.specs) != 0 {
		t.Fatal("a sample that does not match its digest was analyzed")
	}
}

func TestAnExecutorThatLosesTheHostStopsItsContainer(t *testing.T) {
	f := newFixture(t, fastTimings())
	engine := &fakeEngine{chunks: []string{"step\n"}, block: true}
	a := f.agent(engine, nullRecorder{})
	defer runAgent(t, a)()
	done, stop := f.start(f.sampledSpec(), "")
	defer stop()
	deadline := time.Now().Add(3 * time.Second)
	for {
		engine.mu.Lock()
		started := len(engine.specs) == 1
		engine.mu.Unlock()
		if started {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the run never started")
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.down.Store(true)
	<-done
	deadline = time.Now().Add(3 * time.Second)
	for {
		engine.mu.Lock()
		stopped := engine.stopped
		engine.mu.Unlock()
		if stopped {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the container kept running after the host became unreachable")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestScrubberHoldsBackOnlyWhatCouldStartTheKey(t *testing.T) {
	s := newScrubber(executorKey)
	if got := string(s.push([]byte("step\n"))); got != "step\n" {
		t.Fatalf("plain output must pass straight through: %q", got)
	}
	if got := string(s.push([]byte("x sk-exec"))); got != "x " {
		t.Fatalf("%q", got)
	}
	if got := string(s.push([]byte("ution\n"))); got != "sk-execution\n" {
		t.Fatalf("%q", got)
	}
}

func TestScrubberCatchesTheKeyAcrossAnySplit(t *testing.T) {
	text := "a" + executorKey + "b" + executorKey + executorKey + "c"
	for cut := range len(text) {
		s := newScrubber(executorKey)
		got := string(s.push([]byte(text[:cut]))) + string(s.push([]byte(text[cut:]))) + string(s.flush())
		if strings.Contains(got, executorKey) || got != "a[redacted]b[redacted][redacted]c" {
			t.Fatalf("cut %d: %q", cut, got)
		}
	}
}

func TestTheAgentFetchesFromThePublicLinkOnlyWhenItIsItsOwnSite(t *testing.T) {
	a := &Agent{PublicBase: "https://rea.example", PublicClient: http.DefaultClient}
	if _, ok := a.publicLink(RunRequest{SampleURL: "https://rea.example" + SampleLinkPath + "u1/1/ab"}); !ok {
		t.Fatal("its own site's sample link was refused")
	}
	for _, link := range []string{"https://evil.example" + SampleLinkPath + "u1/1/ab", "https://rea.example.evil" + SampleLinkPath + "x", "https://rea.example/api/jobs/x", "http://169.254.169.254/latest"} {
		if _, ok := a.publicLink(RunRequest{SampleURL: link}); ok {
			t.Errorf("followed %q with the executor token", link)
		}
	}
	if _, ok := (&Agent{}).publicLink(RunRequest{SampleURL: "https://rea.example" + SampleLinkPath + "u1/1/ab"}); ok {
		t.Fatal("an executor without a public site must use the gateway")
	}
}

func TestABrokenPublicLinkFallsBackToTheGateway(t *testing.T) {
	f := newFixture(t, fastTimings())
	f.gateway.publicBase = "http://127.0.0.1:1"
	engine := &fakeEngine{chunks: []string{"done\n"}}
	a := f.agent(engine, nullRecorder{})
	a.PublicBase, a.PublicClient = "http://127.0.0.1:1", http.DefaultClient
	defer runAgent(t, a)()
	spec := f.sampledSpec()
	spec.Remote.Upload = "u1"
	done, stop := f.start(spec, "")
	defer stop()
	if got := <-done; got.err != nil || got.exit.Code != 0 || got.stdout != "done\n" {
		t.Fatalf("%+v", got)
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if len(engine.samples) != 1 || engine.samples[0] != "program bytes" {
		t.Fatalf("%q", engine.samples)
	}
}

func TestThePublicSiteSeesTheSampleKeyNeverTheGatewayToken(t *testing.T) {
	f := newFixture(t, fastTimings())
	var mu sync.Mutex
	var presented []string
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		presented = append(presented, r.Header.Get("Authorization"))
		mu.Unlock()
		if _, err := io.WriteString(w, "program bytes"); err != nil {
			t.Error(err)
		}
	}))
	defer site.Close()
	f.gateway.publicBase = site.URL
	engine := &fakeEngine{chunks: []string{"done\n"}}
	a := f.agent(engine, nullRecorder{})
	a.PublicBase, a.PublicClient = site.URL, site.Client()
	defer runAgent(t, a)()
	spec := f.sampledSpec()
	spec.Remote.Upload = "u1"
	done, stop := f.start(spec, "")
	defer stop()
	if got := <-done; got.err != nil || got.exit.Code != 0 {
		t.Fatalf("%+v", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(presented) != 1 || presented[0] != "Bearer "+SampleKey(testToken) || strings.Contains(presented[0], testToken) {
		t.Fatalf("%q", presented)
	}
}

func TestAnExecutorRefusesAMalformedJobID(t *testing.T) {
	f := newFixture(t, fastTimings())
	engine := &fakeEngine{chunks: []string{"done\n"}}
	a := f.agent(engine, nullRecorder{})
	defer runAgent(t, a)()
	spec := f.sampledSpec()
	spec.Remote.Job = "j1\ninjected"
	done, stop := f.start(spec, "")
	defer stop()
	if got := <-done; !errors.Is(got.err, sandbox.ErrNotStarted) || got.exit.Code != refusedExit {
		t.Fatalf("a run refused before its sandbox must say it never started: %+v", got)
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if len(engine.specs) != 0 {
		t.Fatalf("a refused run must not start a container: %+v", engine.specs)
	}
}

func TestASandboxErrorIsNeverReportedAsASuccessfulExit(t *testing.T) {
	f := newFixture(t, fastTimings())
	engine := &fakeEngine{chunks: []string{"partial\n"}, fail: errors.New("docker daemon went away")}
	a := f.agent(engine, nullRecorder{})
	defer runAgent(t, a)()
	done, stop := f.start(f.sampledSpec(), "")
	defer stop()
	got := <-done
	if got.err != nil || got.exit.Code == 0 || strings.Contains(got.exit.Diagnostics, "docker") {
		t.Fatalf("a run whose sandbox failed must not look like a finished analysis: %+v", got)
	}
}

func TestTheExecutorTellsTheHostTheWholeSampleArrivedBeforeTheSandbox(t *testing.T) {
	f := newFixture(t, fastTimings())
	engine := &fakeEngine{chunks: []string{"line\n"}}
	a := f.agent(engine, nullRecorder{})
	defer runAgent(t, a)()
	heard := &progressLog{}
	spec := f.sampledSpec()
	spec.Remote.Progress = heard.record
	done, stop := f.start(spec, "")
	defer stop()
	if got := <-done; got.err != nil {
		t.Fatalf("%+v", got)
	}
	heard.mu.Lock()
	defer heard.mu.Unlock()
	if len(heard.seen) == 0 || heard.seen[len(heard.seen)-1] != (Progress{Fetched: 13, Started: true}) {
		t.Fatalf("%+v", heard.seen)
	}
}

type slowRecorderEngine struct {
	fakeEngine
	left time.Duration
}

func (e *slowRecorderEngine) Run(ctx context.Context, spec sandbox.Spec, handle func(io.Reader)) (sandbox.Exit, error) {
	if deadline, ok := ctx.Deadline(); ok {
		e.mu.Lock()
		e.left = time.Until(deadline)
		e.mu.Unlock()
	}
	return e.fakeEngine.Run(ctx, spec, handle)
}

func TestTheAnalysisClockStartsWithTheSandboxNotWithTheTransfer(t *testing.T) {
	f := newFixture(t, fastTimings())
	engine := &slowRecorderEngine{fakeEngine: fakeEngine{chunks: []string{"line\n"}}}
	a := f.agent(engine, nullRecorder{})
	a.Recorder = func(context.Context, string) (dshrun.Recorder, error) {
		time.Sleep(1500 * time.Millisecond)
		return nullRecorder{}, nil
	}
	defer runAgent(t, a)()
	spec := f.sampledSpec()
	spec.Remote.Analysis = 5 * time.Second
	done, stop := f.start(spec, "")
	defer stop()
	if got := <-done; got.err != nil {
		t.Fatalf("%+v", got)
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if engine.left < 4500*time.Millisecond || engine.left > 5*time.Second {
		t.Fatalf("the sandbox must get its whole analysis time whatever preparing took, got %s of 5s", engine.left)
	}
}

func TestAnAnalysisThatRunsOutOfTimeIsReportedAsATimeout(t *testing.T) {
	f := newFixture(t, fastTimings())
	engine := &fakeEngine{chunks: []string{"step\n"}, block: true, exit: sandbox.Exit{Code: 137}}
	a := f.agent(engine, nullRecorder{})
	defer runAgent(t, a)()
	spec := f.sampledSpec()
	spec.Remote.Analysis = time.Second
	done, stop := f.start(spec, "")
	defer stop()
	got := <-done
	if got.err != nil || !got.exit.TimedOut || got.exit.Code != 137 {
		t.Fatalf("the executor must say the analysis ran out of time, not that the sandbox failed: %+v", got)
	}
}
