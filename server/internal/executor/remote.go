package executor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
	"time"

	"rea-anything/server/internal/sandbox"
)

type Remote struct {
	gateway *Gateway
	image   string
}

func (g *Gateway) Sandbox(image string) *Remote {
	return &Remote{gateway: g, image: image}
}

type slotKey struct{}

type slot struct {
	session *session
}

func (r *Remote) Reserve(ctx context.Context) (context.Context, func(), error) {
	g := r.gateway
	for {
		g.mu.Lock()
		g.expireIdleLocked()
		chosen := g.freestLocked()
		if chosen != nil {
			chosen.assigned++
			g.mu.Unlock()
			var once sync.Once
			release := func() {
				once.Do(func() {
					g.mu.Lock()
					chosen.assigned--
					g.broadcastLocked()
					g.mu.Unlock()
				})
			}
			return context.WithValue(ctx, slotKey{}, &slot{session: chosen}), release, nil
		}
		changed := g.changed
		g.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-changed:
		case <-time.After(g.timings.Tick):
		}
	}
}

func (r *Remote) HasRoom() bool {
	g := r.gateway
	g.mu.Lock()
	defer g.mu.Unlock()
	g.expireIdleLocked()
	return g.freestLocked() != nil
}

func (r *Remote) OpenLanes() int {
	g := r.gateway
	g.mu.Lock()
	defer g.mu.Unlock()
	g.expireIdleLocked()
	open := 0
	for _, s := range g.sessions {
		if !s.dead {
			open += s.lanes
		}
	}
	return open
}

func (g *Gateway) freestLocked() *session {
	var best *session
	for _, s := range g.sessions {
		if s.dead || s.assigned >= s.lanes {
			continue
		}
		if best == nil || s.lanes-s.assigned > best.lanes-best.assigned {
			best = s
		}
	}
	return best
}

func (r *Remote) request(ctx context.Context, spec sandbox.Spec) (RunRequest, error) {
	if spec.Remote == nil {
		return RunRequest{}, errors.New("a remote run needs the analysis intent and the sample")
	}
	if spec.Image != r.image {
		return RunRequest{}, fmt.Errorf("a remote run must use the runner image %q, got %q", r.image, spec.Image)
	}
	chosen, err := spec.Remote.Intent.Profile()
	if err != nil {
		return RunRequest{}, err
	}
	if !slices.Equal(chosen.Command(), spec.Command) {
		return RunRequest{}, errors.New("the command is not the analysis command of the intent")
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		return RunRequest{}, errors.New("a remote run needs a deadline")
	}
	if spec.Remote.Analysis <= 0 {
		return RunRequest{}, errors.New("a remote run needs its analysis time")
	}
	transfer := TransferBudget(spec.Remote.Bytes)
	analysis := min(spec.Remote.Analysis, time.Until(deadline)-transfer)
	if analysis < minimumAnalyze {
		return RunRequest{}, context.DeadlineExceeded
	}
	run, err := randomID()
	if err != nil {
		return RunRequest{}, err
	}
	token, err := randomID()
	if err != nil {
		return RunRequest{}, err
	}
	link := ""
	if r.gateway.publicBase != "" && spec.Remote.Upload != "" {
		link = SampleLink(r.gateway.publicBase, r.gateway.sampleKey, spec.Remote.Upload, r.gateway.now().Add(transfer))
	}
	return RunRequest{
		SampleURL: link,
		Run:       run, Job: spec.Remote.Job, Intent: spec.Remote.Intent,
		SampleSHA256: spec.Remote.SHA256, SampleBytes: spec.Remote.Bytes, SampleToken: token, SampleExpires: unixOrZero(spec.Remote.Expires),
		Limits:          Resources{MemoryBytes: spec.MemoryBytes, CPUs: spec.CPUs, PIDs: spec.PIDs},
		TransferSeconds: int64(transfer / time.Second),
		TimeoutSeconds:  int64(analysis / time.Second),
	}, nil
}

func (r *Remote) Run(ctx context.Context, spec sandbox.Spec, handle func(io.Reader)) (sandbox.Exit, error) {
	reserved, ok := ctx.Value(slotKey{}).(*slot)
	if !ok {
		return sandbox.Exit{}, errors.New("no executor lane was reserved for this run")
	}
	req, err := r.request(ctx, spec)
	if err != nil {
		return sandbox.Exit{}, err
	}
	g := r.gateway
	reader, writer := io.Pipe()
	now := g.now()
	work := &run{
		request: req, session: reserved.session, samplePath: spec.Remote.LocalSample, writer: writer,
		created: now, exited: make(chan Exit, 1), announced: make(chan struct{}), ended: make(chan struct{}),
		sampleExpires: now.Add(time.Duration(req.TransferSeconds) * time.Second),
	}
	g.mu.Lock()
	if reserved.session.dead {
		g.mu.Unlock()
		return sandbox.Exit{}, notStarted(ErrExecutorLost)
	}
	g.runs[req.Run] = work
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		delete(g.runs, req.Run)
		g.mu.Unlock()
	}()
	select {
	case reserved.session.queue <- work:
	default:
		return sandbox.Exit{}, notStarted(errors.New("the executor has no free lane"))
	}
	if spec.Remote.RunsOn != nil {
		spec.Remote.RunsOn(reserved.session.name)
	}
	if spec.Remote.Progress != nil {
		spec.Remote.Progress(0, false)
	}
	g.log.Printf("job %s: run %s handed to executor %s", req.Job, req.Run, reserved.session.name)
	handled := make(chan struct{})
	go func() {
		defer close(handled)
		select {
		case <-work.announced:
		case <-work.ended:
			return
		}
		handle(reader)
		work.cancelled.Store(true)
		if _, err := io.Copy(io.Discard, reader); err != nil {
			return
		}
	}()
	exit, err := r.await(ctx, work, spec.Remote.Progress)
	switch {
	case !work.sandboxAnnounced() && exit.TimedOut:
		err = fmt.Errorf("%w: %s", sandbox.ErrSampleTransfer, exit.Diagnostics)
	case !work.sandboxAnnounced():
		err = notStarted(err)
	}
	work.close(err)
	<-handled
	return exit, err
}

func unixOrZero(at time.Time) int64 {
	if at.IsZero() {
		return 0
	}
	return at.Unix()
}

func notStarted(err error) error {
	if err == nil {
		err = errors.New("the executor ended the run before its sandbox")
	}
	return fmt.Errorf("%w: %w", sandbox.ErrNotStarted, err)
}

func (r *Remote) await(ctx context.Context, work *run, report func(fetched int64, started bool)) (sandbox.Exit, error) {
	g := r.gateway
	ticker := time.NewTicker(g.timings.Tick)
	defer ticker.Stop()
	var reported Progress
	tell := func() {
		if now := work.progress(); report != nil && now != reported {
			reported = now
			report(now.Fetched, now.Started)
		}
	}
	var stopping <-chan time.Time
	done := ctx.Done()
	for {
		select {
		case e := <-work.exited:
			tell()
			return sandbox.Exit{Code: e.Code, OutOfMemory: e.OutOfMemory, TimedOut: e.TimedOut, Diagnostics: e.Diagnostics}, nil
		case <-done:
			work.cancelled.Store(true)
			done = nil
			stopping = time.After(g.timings.ExitWait)
		case <-stopping:
			return sandbox.Exit{}, ErrExecutorLost
		case <-ticker.C:
			g.mu.Lock()
			gone := work.session.dead
			g.mu.Unlock()
			if gone || work.silentSince(g.now(), g.timings.TakeWait, g.timings.RunSilence) {
				g.log.Printf("job %s: executor %s lost the run %s", work.request.Job, work.session.name, work.request.Run)
				return sandbox.Exit{}, ErrExecutorLost
			}
			tell()
		}
	}
}
