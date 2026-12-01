package executor

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	sampleFileMode = 0o644
)

var (
	runID = regexp.MustCompile(`^[0-9a-f]{32}$`)
	jobID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
)

type Engine interface {
	Run(ctx context.Context, spec sandbox.Spec, handle func(io.Reader)) (sandbox.Exit, error)
}

type AgentTimings struct {
	Beat   time.Duration
	GiveUp time.Duration
	Retry  time.Duration
}

func DefaultAgentTimings() AgentTimings {
	return AgentTimings{Beat: 2 * time.Second, GiveUp: 15 * time.Second, Retry: 5 * time.Second}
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
	Recorder      func(ctx context.Context, job string) (dshrun.Recorder, error)
	Limits        dshrun.Limits
	Timings       AgentTimings
	Log           *log.Logger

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
		Executor: a.Name, Arch: a.Arch, RunnerDigest: a.RunnerDigest, ProfileDigest: a.ProfileDigest,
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
	if err := a.Limits.Validate(); err != nil {
		return err
	}
	a.joinPatiently(ctx)
	var lanes sync.WaitGroup
	for range a.Lanes {
		lanes.Go(func() { a.lane(ctx) })
	}
	lanes.Wait()
	return nil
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
	chosen, err := req.Intent.Profile()
	if err != nil {
		return profile.Profile{}, err
	}
	if !a.Ceiling.covers(req.Limits) || req.Limits.MemoryBytes <= 0 || req.Limits.CPUs <= 0 || req.Limits.PIDs <= 0 {
		return profile.Profile{}, fmt.Errorf("limits %+v are outside this executor's ceiling", req.Limits)
	}
	if req.TimeoutSeconds < 1 || req.TimeoutSeconds > maxRunSeconds || req.SampleBytes <= 0 {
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

func (a *Agent) fetchSample(ctx context.Context, req RunRequest) (string, string, error) {
	if link, ok := a.publicLink(req); ok {
		path, err := a.download(ctx, a.PublicClient, link, SampleKey(a.Token), nil, req)
		if err == nil {
			return path, "public", nil
		}
		a.Log.Printf("run %s: public sample link failed, using the gateway: %v", req.Run, err)
	}
	path, err := a.download(ctx, a.Client, a.Server+routeRuns+req.Run+"/"+partSample, a.Token, map[string]string{sampleToken: req.SampleToken}, req)
	return path, "gateway", err
}

func (a *Agent) download(ctx context.Context, client *http.Client, link, bearer string, header map[string]string, req RunRequest) (string, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Authorization", "Bearer "+bearer)
	for key, value := range header {
		httpReq.Header.Set(key, value)
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			a.Log.Printf("close sample: %v", closeErr)
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return "", httpStatusError{code: resp.StatusCode}
	}
	path := filepath.Join(a.SampleDir, req.Run)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, sampleFileMode)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(file, hash), io.LimitReader(resp.Body, req.SampleBytes+1))
	if err := errors.Join(copyErr, file.Chmod(sampleFileMode), file.Close()); err != nil {
		return "", errors.Join(err, os.Remove(path))
	}
	if written != req.SampleBytes || hex.EncodeToString(hash.Sum(nil)) != req.SampleSHA256 {
		return "", errors.Join(errors.New("the sample does not match its size and digest"), os.Remove(path))
	}
	return path, nil
}

func (a *Agent) execute(ctx context.Context, sessionID string, req RunRequest) {
	out := &sender{agent: a, session: sessionID, run: req.Run, scrub: newScrubber(a.Key), lastOK: time.Now()}
	chosen, err := a.check(req)
	if err != nil {
		a.Log.Printf("run %s refused: %v", req.Run, err)
		out.exit(ctx, Exit{Code: refusedExit, Diagnostics: "refused by the executor"})
		return
	}
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(req.TimeoutSeconds)*time.Second)
	defer cancel()
	out.cancel = cancel
	beating, stopBeat := context.WithCancel(runCtx)
	defer stopBeat()
	go out.heartbeat(beating)
	began := time.Now()
	path, route, err := a.fetchSample(runCtx, req)
	discard := func() {
		if path == "" {
			return
		}
		if removeErr := os.Remove(path); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			a.Log.Printf("run %s: remove sample: %v", req.Run, removeErr)
		}
	}
	defer discard()
	if err != nil {
		a.Log.Printf("run %s: sample: %v", req.Run, err)
		stopBeat()
		out.exit(ctx, Exit{Code: refusedExit, Diagnostics: "the sample could not be fetched"})
		return
	}
	fetched := time.Now()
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
	exit, runErr := a.Engine.Run(runCtx, spec, func(stdout io.Reader) { out.relay(runCtx, stdout, recorder, limits) })
	stopBeat()
	discard()
	out.flush(ctx)
	a.Log.Printf("run %s: exit %d (oom %t) after %s, run error %v", req.Run, exit.Code, exit.OutOfMemory, time.Since(began).Round(time.Second), runErr)
	if runErr != nil {
		out.exit(ctx, Exit{Code: refusedExit, OutOfMemory: exit.OutOfMemory, Diagnostics: "the executor lost its sandbox"})
		return
	}
	out.exit(ctx, Exit{Code: exit.Code, OutOfMemory: exit.OutOfMemory, Diagnostics: exit.Diagnostics})
}
