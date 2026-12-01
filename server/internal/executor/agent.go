package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"rea-anything/server/internal/dshrun"
	"rea-anything/server/internal/profile"
	"rea-anything/server/internal/sandbox"
)

const (
	readChunk      = 64 << 10
	maxRunSeconds  = 3 * 60 * 60
	ExecutorLabel  = "executor"
	refusedExit    = -1
	maxReplyBytes  = 64 << 10
	cacheSweep     = time.Minute
	sampleFileMode = 0o644
)

var (
	runID  = regexp.MustCompile(`^[0-9a-f]{32}$`)
	digest = regexp.MustCompile(`^[0-9a-f]{64}$`)
	jobID  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
)

type Engine interface {
	Run(ctx context.Context, spec sandbox.Spec, handle func(io.Reader)) (sandbox.Exit, error)
}

type AgentTimings struct {
	Beat    time.Duration
	GiveUp  time.Duration
	Retry   time.Duration
	Backoff time.Duration
	Stall   time.Duration
	Floor   int64
}

func DefaultAgentTimings() AgentTimings {
	return AgentTimings{Beat: 2 * time.Second, GiveUp: 15 * time.Second, Retry: 5 * time.Second, Backoff: time.Second, Stall: 30 * time.Second, Floor: 64 << 10}
}

func (t AgentTimings) valid() bool {
	return t.Beat > 0 && t.GiveUp > 0 && t.Retry > 0 && t.Backoff > 0 && t.Stall > 0 && t.Floor >= 0
}

type Agent struct {
	Name          string
	Server        string
	Token         string
	Client        *http.Client
	PublicBase    string
	PublicClient  *http.Client
	Engine        Engine
	Image         string
	Runtime       string
	Network       string
	RunnerProxy   string
	Key           string
	RunnerDigest  string
	ProfileDigest string
	Arch          string
	Lanes         int
	Ceiling       Resources
	SampleDir     string
	HostSampleDir string
	CacheBytes    int64
	Recorder      func(ctx context.Context, job string) (dshrun.Recorder, error)
	Limits        dshrun.Limits
	Timings       AgentTimings
	Log           *log.Logger

	cache      sampleCache
	mu         sync.Mutex
	joining    sync.Mutex
	session    string
	generation int
}

type httpStatusError struct{ code int }

func (e httpStatusError) Error() string { return fmt.Sprintf("status %d", e.code) }

func statusIs(err error, code int) bool {
	var status httpStatusError
	return errors.As(err, &status) && status.code == code
}

func (a *Agent) post(ctx context.Context, path string, body, into any) (int, error) {
	encoded, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.Server+path, bytes.NewReader(encoded))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+a.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.Client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			a.Log.Printf("close response: %v", closeErr)
		}
	}()
	if resp.StatusCode == http.StatusNoContent {
		return resp.StatusCode, nil
	}
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, httpStatusError{code: resp.StatusCode}
	}
	if into == nil {
		return resp.StatusCode, nil
	}
	return resp.StatusCode, json.NewDecoder(io.LimitReader(resp.Body, maxReplyBytes)).Decode(into)
}

func (a *Agent) hello(ctx context.Context) error {
	var welcome Welcome
	_, err := a.post(ctx, routeHello, Hello{
		Protocol: Protocol, Executor: a.Name, Arch: a.Arch, RunnerDigest: a.RunnerDigest, ProfileDigest: a.ProfileDigest,
		Lanes: a.Lanes, Ceiling: a.Ceiling,
	}, &welcome)
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.session = welcome.Session
	a.generation++
	a.mu.Unlock()
	a.Log.Printf("joined %s as %s with %d lanes", a.Server, a.Name, a.Lanes)
	return nil
}

func (a *Agent) current() (string, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.session, a.generation
}

func (a *Agent) rejoin(ctx context.Context, seen int) {
	a.joining.Lock()
	defer a.joining.Unlock()
	a.mu.Lock()
	stale := a.generation == seen
	a.mu.Unlock()
	if !stale {
		return
	}
	a.joinLocked(ctx)
}

func (a *Agent) joinPatiently(ctx context.Context) {
	a.joining.Lock()
	defer a.joining.Unlock()
	a.joinLocked(ctx)
}

func (a *Agent) joinLocked(ctx context.Context) {
	for ctx.Err() == nil {
		err := a.hello(ctx)
		if err == nil {
			return
		}
		a.Log.Printf("join %s: %v", a.Server, err)
		a.pause(ctx)
	}
}

func (a *Agent) pause(ctx context.Context) {
	select {
	case <-ctx.Done():
	case <-time.After(a.Timings.Retry):
	}
}

func (a *Agent) Run(ctx context.Context) error {
	if a.Lanes < 1 || a.Lanes > maxLanes || a.RunnerDigest == "" || a.Key == "" {
		return errors.New("the executor needs 1 to 16 lanes, a runner digest and a model key")
	}
	if !a.Timings.valid() {
		return errors.New("the executor needs positive timings")
	}
	if err := a.Limits.Validate(); err != nil {
		return err
	}
	if a.CacheBytes > 0 {
		dir := filepath.Join(a.SampleDir, CacheDirName)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		a.cache = sampleCache{dir: dir, limit: a.CacheBytes, now: time.Now}
		go a.sweepCache(ctx)
	}
	a.joinPatiently(ctx)
	var lanes sync.WaitGroup
	for range a.Lanes {
		lanes.Go(func() { a.lane(ctx) })
	}
	lanes.Wait()
	return nil
}

func (a *Agent) sweepCache(ctx context.Context) {
	ticker := time.NewTicker(cacheSweep)
	defer ticker.Stop()
	for {
		removed, err := a.cache.sweep()
		if err != nil {
			a.Log.Printf("sample cache sweep: %v", err)
		}
		if removed > 0 {
			a.Log.Printf("sample cache: removed %d expired or excess samples", removed)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *Agent) prepareSample(ctx context.Context, req RunRequest, path string) (string, error) {
	hit, err := a.cache.claim(req, path)
	if err != nil {
		a.Log.Printf("run %s: sample cache: %v", req.Run, err)
	}
	if hit {
		return "cache", nil
	}
	route, err := a.fetchSample(ctx, req, path)
	keep := a.cache.keepPartial
	if err == nil {
		keep = a.cache.keepWhole
	}
	if keepErr := keep(req, path); keepErr != nil {
		a.Log.Printf("run %s: sample not kept for a retry: %v", req.Run, keepErr)
	}
	return route, err
}

func (a *Agent) lane(ctx context.Context) {
	for ctx.Err() == nil {
		sessionID, generation := a.current()
		var req RunRequest
		code, err := a.post(ctx, routeNext, Poll{Session: sessionID}, &req)
		switch {
		case err == nil && code == http.StatusOK:
			a.execute(ctx, sessionID, req)
		case err == nil:
		case statusIs(err, http.StatusConflict):
			a.rejoin(ctx, generation)
		case ctx.Err() == nil:
			a.Log.Printf("poll: %v", err)
			a.pause(ctx)
		}
	}
}

func (a *Agent) check(req RunRequest) (profile.Profile, error) {
	if !runID.MatchString(req.Run) {
		return profile.Profile{}, errors.New("malformed run id")
	}
	if !jobID.MatchString(req.Job) {
		return profile.Profile{}, errors.New("malformed job id")
	}
	if !digest.MatchString(req.SampleSHA256) || req.SampleExpires < 0 {
		return profile.Profile{}, errors.New("malformed sample digest or expiry")
	}
	chosen, err := req.Intent.Profile()
	if err != nil {
		return profile.Profile{}, err
	}
	if !a.Ceiling.covers(req.Limits) || req.Limits.MemoryBytes <= 0 || req.Limits.CPUs <= 0 || req.Limits.PIDs <= 0 {
		return profile.Profile{}, fmt.Errorf("limits %+v are outside this executor's ceiling", req.Limits)
	}
	if req.TimeoutSeconds < 1 || req.TimeoutSeconds > maxRunSeconds || req.TransferSeconds < 1 || req.TransferSeconds > maxRunSeconds || req.SampleBytes <= 0 {
		return profile.Profile{}, errors.New("timeout or sample size out of range")
	}
	return chosen, nil
}

func (a *Agent) publicLink(req RunRequest) (string, bool) {
	if a.PublicBase == "" || a.PublicClient == nil || req.SampleURL == "" {
		return "", false
	}
	return req.SampleURL, strings.HasPrefix(req.SampleURL, a.PublicBase+SampleLinkPath)
}

func (a *Agent) execute(ctx context.Context, sessionID string, req RunRequest) {
	out := &sender{agent: a, session: sessionID, run: req.Run, scrub: newScrubber(a.Key), lastOK: time.Now()}
	chosen, err := a.check(req)
	if err != nil {
		a.Log.Printf("run %s refused: %v", req.Run, err)
		out.exit(ctx, Exit{Code: refusedExit, Diagnostics: "refused by the executor"})
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	out.cancel = cancel
	beating, stopBeat := context.WithCancel(runCtx)
	defer stopBeat()
	go out.heartbeat(beating)
	began := time.Now()
	path := filepath.Join(a.SampleDir, req.Run)
	transferCtx, stopTransfer := context.WithTimeout(runCtx, time.Duration(req.TransferSeconds)*time.Second)
	go out.reportFetch(transferCtx, path, req.SampleBytes)
	route, err := a.prepareSample(transferCtx, req, path)
	late := errors.Is(transferCtx.Err(), context.DeadlineExceeded)
	stopTransfer()
	discard := func() {
		if removeErr := os.Remove(path); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			a.Log.Printf("run %s: remove sample: %v", req.Run, removeErr)
		}
	}
	defer discard()
	if late {
		a.Log.Printf("run %s: the sample did not arrive within %ds (%d of %d bytes)", req.Run, req.TransferSeconds, sizeOf(path), req.SampleBytes)
		stopBeat()
		out.exit(ctx, Exit{Code: refusedExit, TimedOut: true, Diagnostics: "the sample transfer did not finish in time"})
		return
	}
	if err != nil {
		a.Log.Printf("run %s: sample: %v", req.Run, err)
		stopBeat()
		out.exit(ctx, Exit{Code: refusedExit, Diagnostics: "the sample could not be fetched"})
		return
	}
	fetched := time.Now()
	out.noteFetched(req.SampleBytes)
	recorder, err := a.Recorder(runCtx, req.Job)
	if err != nil {
		a.Log.Printf("run %s: local budget: %v", req.Run, err)
		stopBeat()
		out.exit(ctx, Exit{Code: refusedExit, Diagnostics: "the executor's own budget refused the run"})
		return
	}
	if runCtx.Err() != nil {
		stopBeat()
		out.exit(ctx, Exit{Code: refusedExit, Diagnostics: "stopped before the sandbox started"})
		return
	}
	if !out.announce(runCtx) {
		stopBeat()
		return
	}
	spec := sandbox.Spec{
		Name: "rea-job-" + req.Job + "-" + req.Run[:12], Image: a.Image, Command: chosen.Command(),
		Env:        sandbox.RunnerEnvironment(a.Key, a.RunnerProxy),
		SamplePath: filepath.Join(a.HostSampleDir, req.Run), SampleTarget: chosen.SampleTarget,
		WorkingDir: chosen.Directory(), Scratch: chosen.Scratch,
		Network: a.Network, Runtime: a.Runtime,
		MemoryBytes: req.Limits.MemoryBytes, CPUs: req.Limits.CPUs, PIDs: req.Limits.PIDs,
		Labels: map[string]string{ExecutorLabel: a.Name, "job": req.Job, "run": req.Run},
	}
	a.Log.Printf("run %s: job %s (%s) started; sample (%d bytes, %s) took %s, pricing %s", req.Run, req.Job, req.Intent.Kind,
		req.SampleBytes, route, fetched.Sub(began).Round(time.Millisecond), time.Since(fetched).Round(time.Millisecond))
	limits := a.Limits
	limits.Timeout = time.Duration(req.TimeoutSeconds) * time.Second
	analysisCtx, stopAnalysis := context.WithTimeout(runCtx, limits.Timeout)
	defer stopAnalysis()
	analyzed := time.Now()
	exit, runErr := a.Engine.Run(analysisCtx, spec, func(stdout io.Reader) { out.relay(analysisCtx, stdout, recorder, limits) })
	timedOut := errors.Is(analysisCtx.Err(), context.DeadlineExceeded)
	stopBeat()
	discard()
	out.flush(ctx)
	a.Log.Printf("run %s: exit %d (oom %t, timed out %t) after %s analysing, %s in all, run error %v", req.Run, exit.Code, exit.OutOfMemory, timedOut,
		time.Since(analyzed).Round(time.Second), time.Since(began).Round(time.Second), runErr)
	if !timedOut && runErr == nil && exit.Code == 0 {
		if err := a.cache.drop(req.SampleSHA256); err != nil {
			a.Log.Printf("run %s: cached sample not removed: %v", req.Run, err)
		}
	}
	switch {
	case timedOut:
		out.exit(ctx, Exit{Code: exit.Code, OutOfMemory: exit.OutOfMemory, TimedOut: true, Diagnostics: exit.Diagnostics})
	case runErr != nil:
		out.exit(ctx, Exit{Code: refusedExit, OutOfMemory: exit.OutOfMemory, Diagnostics: "the executor lost its sandbox"})
	default:
		out.exit(ctx, Exit{Code: exit.Code, OutOfMemory: exit.OutOfMemory, Diagnostics: exit.Diagnostics})
	}
}
