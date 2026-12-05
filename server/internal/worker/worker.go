package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"path/filepath"
	"rea-anything/server/internal/activity"
	"rea-anything/server/internal/appid"
	"sync"
	"time"

	"rea-anything/server/internal/cost"
	"rea-anything/server/internal/dshrun"
	"rea-anything/server/internal/finding"
	"rea-anything/server/internal/keys"
	"rea-anything/server/internal/origin"
	"rea-anything/server/internal/profile"
	"rea-anything/server/internal/redact"
	"rea-anything/server/internal/sandbox"
	"rea-anything/server/internal/store"
)

const (
	maxFindings       = 200
	diagnosticsShown  = 2000
	maxConcurrency    = 16
	maxReturns        = 3
	finishTimeout     = 30 * time.Second
	remoteReportGrace = time.Minute
	maxExpansion      = 1000
	firstProbe        = 5 * time.Minute
	longestProbe      = 30 * time.Minute
	probeHold         = 2 * time.Minute
	laneBeat          = 15 * time.Second
)

type disposition int

const (
	finish disposition = iota
	requeue
	hold
)

func probeBackoff(probes int) time.Duration {
	wait := firstProbe
	for range probes {
		wait *= 2
		if wait >= longestProbe {
			return longestProbe
		}
	}
	return wait
}

type Sandbox interface {
	Run(ctx context.Context, spec sandbox.Spec, handle func(io.Reader)) (sandbox.Exit, error)
}

type Worker struct {
	Store       *store.Store
	Sandbox     Sandbox
	Remote      Sandbox
	Rates       func(context.Context) (cost.Rates, error)
	Ledger      *cost.Ledger
	CostLimits  cost.Limits
	RunLimits   dshrun.Limits
	Image       string
	Network     string
	Runtime     string
	MemoryBytes int64
	CPUs        float64
	TimeScale   float64
	PIDs        int64
	APIKey      string
	Sealer      *keys.Sealer
	UserLedger  *cost.Ledger
	Concurrency int
	UserLanes   int
	RemoteLanes int
	UserLimits  cost.Limits
	RunnerProxy string
	HostUploads string
	Poll        time.Duration
	Log         *log.Logger
	Now         func() time.Time
}

type credentials struct {
	key    string
	ledger *cost.Ledger
	limits cost.Limits
}

func (w *Worker) credentials(ctx context.Context, job store.Job) (credentials, error) {
	if job.KeySource != store.KeyUser {
		return credentials{key: w.APIKey, ledger: w.Ledger, limits: w.CostLimits}, nil
	}
	sealed, err := w.Store.TakeJobKey(ctx, job.ID)
	if err != nil {
		return credentials{}, err
	}
	if w.Sealer == nil || w.UserLedger == nil {
		return credentials{}, errors.New("user keys are not enabled on this worker")
	}
	key, err := w.Sealer.Open(sealed, job.ID)
	if err != nil {
		return credentials{}, err
	}
	return credentials{key: key, ledger: w.UserLedger, limits: w.UserLimits}, nil
}

func (w *Worker) environment(key string) []string {
	return sandbox.RunnerEnvironment(key, w.RunnerProxy)
}

func (w *Worker) limitsFor(p profile.Profile, sampleBytes int64) (dshrun.Limits, int64) {
	limits, memory := w.RunLimits, w.MemoryBytes
	if p.MaxSteps > 0 {
		limits.MaxSteps = p.MaxSteps
	}
	timeout, profileMemory := p.Budget(sampleBytes)
	if timeout > 0 {
		limits.Timeout = timeout
	}
	if w.TimeScale > 1 {
		limits.Timeout = time.Duration(float64(limits.Timeout) * w.TimeScale)
	}
	if profileMemory > 0 {
		memory = profileMemory
	}
	return limits, memory
}

func (w *Worker) spec(job store.Job, p profile.Profile, samplePath, key string, memory int64) sandbox.Spec {
	return sandbox.Spec{
		Name: "rea-job-" + job.ID, Image: w.Image, Command: p.Command(),
		Env:        w.environment(key),
		SamplePath: samplePath, SampleTarget: p.SampleTarget, WorkingDir: p.Directory(), Scratch: p.Scratch,
		Network: w.Network, Runtime: w.Runtime,
		MemoryBytes: memory, CPUs: w.CPUs, PIDs: w.PIDs,
		Labels: map[string]string{appLabel: appName, jobLabel: job.ID},
	}
}

type scrubber struct {
	redactor *redact.Redactor
	found    int
}

func (s *scrubber) clean(text string) string {
	cleaned, found := s.redactor.Text(text)
	s.found += found
	return cleaned
}

func (w *Worker) storeFinding(ctx context.Context, jobID string, count *int, scrub *scrubber, index *findingIndex) func(finding.Finding) error {
	return func(parsed finding.Finding) error {
		if *count >= maxFindings {
			return nil
		}
		evidence := make([]store.Evidence, 0, len(parsed.Evidence))
		for _, item := range parsed.Evidence {
			source := scrub.clean(item.Source)
			place := origin.Normalize(source)
			place.Key = scrub.clean(place.Key)
			evidence = append(evidence, store.Evidence{Source: source, Detail: scrub.clean(item.Detail), Origin: &place})
		}
		seq, err := w.Store.AddFinding(ctx, jobID, store.Finding{
			Category: parsed.Category, Label: scrub.clean(parsed.Label), Summary: scrub.clean(parsed.Summary),
			Evidence: evidence, Confidence: parsed.Confidence, CreatedAt: w.Now(),
		})
		if err != nil {
			return err
		}
		index.add(parsed.Label, seq, parsed.Confidence)
		*count++
		return nil
	}
}

func (w *Worker) storeOverview(ctx context.Context, jobID string, scrub *scrubber, index *findingIndex) func(finding.Overview) error {
	return func(parsed finding.Overview) error {
		lens := func(l finding.Lens) finding.Lens {
			return finding.Lens{Title: scrub.clean(l.Title), Body: scrub.clean(l.Body)}
		}
		cleaned := finding.Overview{
			AppName: scrub.clean(parsed.AppName), Headline: scrub.clean(parsed.Headline),
			Structure: lens(parsed.Structure), Connections: lens(parsed.Connections),
			Permissions: lens(parsed.Permissions), Lessons: lens(parsed.Lessons),
			Story: resolveStory(parsed.Story, index, scrub.clean),
		}
		for _, item := range parsed.Limitations {
			cleaned.Limitations = append(cleaned.Limitations, finding.Limitation{Kind: item.Kind, Detail: scrub.clean(item.Detail)})
		}
		encoded, err := json.Marshal(cleaned)
		if err != nil {
			return err
		}
		return w.Store.SetOverview(ctx, jobID, string(encoded))
	}
}

const (
	outOfMemory   = "the analysis ran out of memory"
	sampleTooSlow = "the sample did not reach the analysis sandbox in time"
)

func transferPrep(fetched, total int64, started bool) store.Prep {
	if started {
		return store.Prep{Phase: store.PrepSandbox, Done: total, Total: total}
	}
	return store.Prep{Phase: store.PrepTransfer, Done: min(max(fetched, 0), total), Total: total}
}

func (w *Worker) prepRecorder(ctx context.Context, jobID string) func(store.Prep) {
	detached := context.WithoutCancel(ctx)
	return func(p store.Prep) {
		if err := w.Store.SetPrep(detached, jobID, p, w.Now()); err != nil {
			w.Log.Printf("job %s: prep not recorded: %v", jobID, err)
		}
	}
}

func failed(detail string) store.Result {
	return store.Result{Status: store.StatusFailed, Error: detail}
}

func (w *Worker) sample(ctx context.Context, job store.Job) (path string, upload store.Upload, err error) {
	upload, err = w.Store.GetUpload(ctx, job.UploadID)
	if err != nil {
		return "", store.Upload{}, err
	}
	if upload.DeletedAt != nil {
		return "", store.Upload{}, errors.New("the uploaded file has expired")
	}
	if w.HostUploads != "" {
		return filepath.Join(w.HostUploads, filepath.Base(upload.Path)), upload, nil
	}
	path, err = filepath.Abs(upload.Path)
	return path, upload, err
}

func (w *Worker) analyze(ctx context.Context, job store.Job, analyzer Sandbox) (store.Result, disposition) {
	path, upload, err := w.sample(ctx, job)
	if err != nil {
		w.Log.Printf("job %s: sample unavailable: %v", job.ID, err)
		return failed("the uploaded file is no longer available"), finish
	}
	prep := w.prepRecorder(ctx, job.ID)
	if profile.IsArchive(upload.Kind) {
		prep(store.Prep{Phase: store.PrepUnpack, Total: upload.Size})
	}
	intent, chosen, programBytes, refusal := w.plan(ctx, job, path, upload)
	if refusal != "" {
		return failed(refusal), finish
	}
	limits, memory := w.limitsFor(chosen, programBytes)
	rates, err := w.Rates(ctx)
	if err != nil {
		w.Log.Printf("job %s: pricing unavailable: %v", job.ID, err)
		return failed("model pricing could not be confirmed, so the analysis was not started"), finish
	}
	creds, err := w.credentials(ctx, job)
	if err != nil {
		w.Log.Printf("job %s: model key unavailable: %v", job.ID, err)
		return failed("the supplied model key is no longer available"), finish
	}
	meter, err := cost.NewMeter(job.ID, rates, creds.limits, creds.ledger, w.Now)
	if errors.Is(err, cost.ErrDailyBudgetExceeded) {
		return store.Result{Status: dshrun.StatusBudgetExceeded, Error: "today's platform budget is used up; try again tomorrow"}, finish
	}
	if errors.Is(err, cost.ErrTotalBudgetExceeded) {
		return store.Result{Status: dshrun.StatusBudgetExceeded, Error: "the platform budget is exhausted"}, finish
	}
	if err != nil {
		w.Log.Printf("job %s: meter unavailable: %v", job.ID, err)
		return failed("spend tracking is unavailable, so the analysis was not started"), finish
	}

	overall := limits.Timeout
	if staged, ok := analyzer.(Staging); ok {
		overall += staged.Staging(upload.Size) + remoteReportGrace
	}
	runCtx, cancel := context.WithTimeout(ctx, overall)
	defer cancel()
	stored := 0
	scrub := &scrubber{redactor: redact.New(w.APIKey, creds.key)}
	detached := context.WithoutCancel(ctx)
	answered := false
	index := newFindingIndex()
	events := newCollector(w.storeFinding(detached, job.ID, &stored, scrub, index), w.storeOverview(detached, job.ID, scrub, index), func(steps int) {
		if err := w.Store.UpdateProgress(context.WithoutCancel(ctx), job.ID, steps, meter.Spent()); err != nil {
			w.Log.Printf("job %s: progress not recorded: %v", job.ID, err)
		}
		if !answered && job.KeySource != store.KeyUser && meter.Spent() > 0 {
			answered = true
			w.resumePlatform(detached, job.ID)
		}
	})
	describe := activity.NewDescriber(chosen.Tools, redact.New(w.APIKey, creds.key).Text)
	events.watch = func(tool string, input json.RawMessage, inFlight bool, calls int) {
		seen := describe.Describe(tool, input)
		current := store.Activity{Tool: seen.Tool, Symbol: seen.Symbol, InFlight: inFlight, Calls: calls}
		if err := w.Store.SetActivity(detached, job.ID, current, w.Now()); err != nil {
			w.Log.Printf("job %s: activity not recorded: %v", job.ID, err)
		}
	}
	events.identity = func(raw json.RawMessage) {
		app, err := appid.Accept(raw, job.ID)
		if err != nil {
			w.Log.Printf("job %s: identity from the prepare step not kept: %v", job.ID, err)
			return
		}
		if err := w.Store.SetJobApp(detached, job.ID, app, w.Now()); err != nil {
			w.Log.Printf("job %s: identity not recorded: %v", job.ID, err)
		}
	}
	var outcome dshrun.Outcome
	var streamErr error
	spec := w.spec(job, chosen, path, creds.key, memory)
	spec.Remote = &sandbox.Remote{
		Job: job.ID, Upload: upload.ID, Intent: intent, LocalSample: upload.Path, SHA256: upload.SHA256, Bytes: upload.Size, Analysis: limits.Timeout, Expires: upload.ExpiresAt, RunsOn: meter.RunsOn,
		Progress: func(fetched int64, started bool) { prep(transferPrep(fetched, upload.Size, started)) },
	}
	prep(store.Prep{Phase: store.PrepSandbox, Done: upload.Size, Total: upload.Size})
	exit, runErr := analyzer.Run(runCtx, spec, func(stdout io.Reader) {
		outcome, streamErr = dshrun.Consume(stdout, meter, limits, events.handle)
	})
	if w.returnsToQueue(ctx, job, runErr, meter.Spent(), outcome.Steps+stored) {
		w.Log.Printf("job %s: the remote sandbox never started (%v); the job goes back to the queue", job.ID, runErr)
		return store.Result{}, requeue
	}
	result := store.Result{Report: scrub.clean(events.report), SpentUSD: meter.Spent(), Steps: outcome.Steps}
	switch {
	case exit.OutOfMemory && (outcome.Status == dshrun.StatusFailed || outcome.Status == "" && (runErr != nil || streamErr != nil || exit.Code != 0)):
		w.Log.Printf("job %s: sandbox ran out of memory at %d bytes: exit %d, run %v, stream %v", job.ID, memory, exit.Code, runErr, streamErr)
		result.Status, result.Error = store.StatusFailed, outOfMemory
	case events.modelErr != "" && (outcome.Status == "" || outcome.Status == dshrun.StatusFailed):
		w.Log.Printf("job %s: model request failed on the %s key: %s", job.ID, job.KeySource, events.modelErr)
		if job.KeySource != store.KeyUser && events.modelErr != modelUnreachable {
			w.Log.Printf("ALERT job %s: the platform model key is not usable: %s", job.ID, events.modelErr)
			if meter.Spent() == 0 && ctx.Err() == nil && w.pausePlatform(detached, job.ID, events.modelErr) {
				return store.Result{}, hold
			}
		}
		result.Status, result.Error = store.StatusFailed, events.modelErr
	case outcome.Status == dshrun.StatusFailed:
		w.Log.Printf("job %s: run failed: %s", job.ID, outcome.Detail)
		result.Status, result.Error = store.StatusFailed, "the analysis stopped because of an internal error"
	case outcome.Status != "":
		result.Status, result.Error = outcome.Status, outcome.Detail
	case errors.Is(runErr, sandbox.ErrSampleTransfer):
		w.Log.Printf("job %s: %v", job.ID, runErr)
		result.Status, result.Error = store.StatusFailed, sampleTooSlow
	case exit.TimedOut || errors.Is(runCtx.Err(), context.DeadlineExceeded):
		result.Status, result.Error = dshrun.StatusTimeout, fmt.Sprintf("exceeded %s", limits.Timeout)
	case ctx.Err() != nil:
		result.Status, result.Error = store.StatusFailed, "the worker was stopped during the analysis"
	case runErr != nil || streamErr != nil || exit.Code != 0:
		w.Log.Printf("job %s: sandbox failed: exit %d, run %v, stream %v, last diagnostics %q", job.ID, exit.Code, runErr, streamErr, lastOf(exit.Diagnostics, diagnosticsShown))
		result.Status, result.Error = store.StatusFailed, "the analysis sandbox failed"
	default:
		result.Status = store.StatusCompleted
	}
	result.Redactions = scrub.found
	if !answered && job.KeySource != store.KeyUser && meter.Spent() > 0 {
		w.resumePlatform(detached, job.ID)
	}
	w.Log.Printf("job %s: %s, %d steps, %d findings stored, %d rejected, %d redactions, $%.4f", job.ID, result.Status, result.Steps, stored, events.rejected, scrub.found, result.SpentUSD)
	return result, finish
}

func (w *Worker) returnsToQueue(ctx context.Context, job store.Job, runErr error, spent float64, progress int) bool {
	return errors.Is(runErr, sandbox.ErrNotStarted) && ctx.Err() == nil &&
		job.KeySource == store.KeyPlatform && spent == 0 && progress == 0
}

func (w *Worker) pausePlatform(ctx context.Context, jobID, reason string) bool {
	pause, err := w.Store.PausePlatform(ctx, platformPauseReason(reason), w.Now(), probeBackoff)
	if err != nil {
		w.Log.Printf("job %s: could not pause the platform key: %v", jobID, err)
		return false
	}
	w.Log.Printf("ALERT platform key paused (%s); platform-key jobs wait in the queue, next probe at %s", pause.Reason, pause.ProbeAt.UTC().Format(time.RFC3339))
	return true
}

func platformPauseReason(modelErr string) string {
	if modelErr == modelKeyNoCredit {
		return store.PauseNoCredit
	}
	return store.PauseRejected
}

func (w *Worker) resumePlatform(ctx context.Context, jobID string) {
	resumed, err := w.Store.ResumePlatform(ctx)
	if err != nil {
		w.Log.Printf("job %s: could not resume the platform key: %v", jobID, err)
		return
	}
	if resumed {
		w.Log.Printf("job %s: the platform key answered again; platform-key jobs resume", jobID)
	}
}

func (w *Worker) platformOpen(ctx context.Context) bool {
	status, err := w.Store.PlatformStatus(ctx)
	if err != nil {
		w.Log.Printf("platform status: %v", err)
		return false
	}
	if status.Pause == nil {
		return true
	}
	taken, err := w.Store.TakePlatformProbe(ctx, w.Now(), probeHold)
	if err != nil {
		w.Log.Printf("platform probe: %v", err)
		return false
	}
	return taken
}

func (w *Worker) process(ctx context.Context, job store.Job, analyzer Sandbox) {
	result, next := w.analyze(ctx, job, analyzer)
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finishTimeout)
	defer cancel()
	if next == hold {
		err := w.Store.HoldForPlatform(finishCtx, job.ID)
		if err == nil {
			w.Log.Printf("job %s: back in the queue until the platform key works again", job.ID)
			return
		}
		w.Log.Printf("job %s: could not hold it in the queue: %v", job.ID, err)
		result = failed(modelKeyRejected)
	}
	if next == requeue {
		err := w.Store.ReturnToQueue(finishCtx, job.ID, maxReturns, w.Now())
		if err == nil {
			return
		}
		w.Log.Printf("job %s: could not return it to the queue: %v", job.ID, err)
		result = failed("the analysis sandbox failed")
	}
	if err := w.Store.FinishJob(finishCtx, job.ID, result, w.Now()); err != nil {
		w.Log.Printf("job %s: could not record result: %v", job.ID, err)
	}
}

func (w *Worker) Run(ctx context.Context) error {
	if err := w.RunLimits.Validate(); err != nil {
		return err
	}
	if w.APIKey == "" || w.Image == "" || w.Poll <= 0 {
		return errors.New("worker needs an API key, a runner image and a poll interval")
	}
	if w.Concurrency < 0 || w.Concurrency > maxConcurrency {
		return fmt.Errorf("concurrency must be between 0 and %d, got %d", maxConcurrency, w.Concurrency)
	}
	if w.RemoteLanes < 0 || w.RemoteLanes > maxConcurrency {
		return fmt.Errorf("remote lanes must be between 0 and %d, got %d", maxConcurrency, w.RemoteLanes)
	}
	if w.RemoteLanes > 0 && w.Remote == nil {
		return errors.New("remote lanes need a remote sandbox")
	}
	if w.Concurrency == 0 && w.RemoteLanes == 0 {
		return errors.New("platform-key jobs need at least one local or remote lane")
	}
	if w.UserLanes < 0 || w.UserLanes > maxConcurrency {
		return fmt.Errorf("own-key lanes must be between 0 and %d, got %d", maxConcurrency, w.UserLanes)
	}
	var running sync.WaitGroup
	start := func(lane store.Lane, count int, analyzer Sandbox) {
		for range count {
			running.Go(func() { w.drain(ctx, lane, analyzer) })
		}
	}
	start(store.LanePlatform, w.Concurrency, w.Sandbox)
	start(store.LaneUser, w.UserLanes, w.Sandbox)
	start(store.LaneRemote, w.RemoteLanes, w.Remote)
	running.Go(func() { w.beat(ctx) })
	running.Wait()
	return nil
}

type LaneCounter interface {
	OpenLanes() int
}

func (w *Worker) openPlatformLanes() int {
	open := w.Concurrency
	if counter, ok := w.Remote.(LaneCounter); ok && w.RemoteLanes > 0 {
		open += min(counter.OpenLanes(), w.RemoteLanes)
	}
	return open
}

func (w *Worker) beat(ctx context.Context) {
	for {
		if err := w.Store.SetPlatformLanes(ctx, w.openPlatformLanes(), w.Now()); err != nil && ctx.Err() == nil {
			w.Log.Printf("platform lanes not recorded: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(laneBeat):
		}
	}
}

type Reserver interface {
	Reserve(ctx context.Context) (context.Context, func(), error)
}

func (w *Worker) reserve(ctx context.Context, analyzer Sandbox) (context.Context, func(), error) {
	reserver, ok := analyzer.(Reserver)
	if !ok {
		return ctx, func() {}, nil
	}
	return reserver.Reserve(ctx)
}

type Staging interface {
	Staging(bytes int64) time.Duration
}

type Roomy interface {
	HasRoom() bool
}

func (w *Worker) yieldsToRemote(lane store.Lane) bool {
	if lane != store.LanePlatform || w.RemoteLanes == 0 {
		return false
	}
	remote, ok := w.Remote.(Roomy)
	return ok && remote.HasRoom()
}

func (w *Worker) claimableLane(ctx context.Context, lane store.Lane) (store.Lane, bool) {
	if lane == store.LaneUser {
		return lane, true
	}
	if w.yieldsToRemote(lane) {
		return lane, false
	}
	if w.platformOpen(ctx) {
		return lane, true
	}
	return store.LaneUser, lane == store.LanePlatform
}

func (w *Worker) drain(ctx context.Context, lane store.Lane, analyzer Sandbox) {
	for {
		laneCtx, release, err := w.reserve(ctx, analyzer)
		if err != nil {
			return
		}
		job, err := store.Job{}, store.ErrNotFound
		if claim, ok := w.claimableLane(ctx, lane); ok {
			job, err = w.Store.ClaimNextJobIn(ctx, claim, w.Now())
		}
		switch {
		case err == nil:
			w.process(laneCtx, job, analyzer)
			release()
			continue
		case ctx.Err() != nil:
			release()
			return
		case !errors.Is(err, store.ErrNotFound):
			w.Log.Printf("claim job: %v", err)
		}
		release()
		select {
		case <-ctx.Done():
			return
		case <-time.After(w.Poll):
		}
	}
}

func lastOf(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return text[len(text)-limit:]
}
