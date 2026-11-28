package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"path/filepath"
	"time"

	"rea-anything/server/internal/cost"
	"rea-anything/server/internal/dshrun"
	"rea-anything/server/internal/finding"
	"rea-anything/server/internal/redact"
	"rea-anything/server/internal/sandbox"
	"rea-anything/server/internal/store"
)

const (
	sampleTarget     = "/in/sample.apk"
	analysisTask     = "Analyze the Android APK at " + sampleTarget + "."
	keyVariable      = "ZENMUX_API_KEY"
	maxFindings      = 200
	diagnosticsShown = 800
	finishTimeout    = 30 * time.Second
)

type Sandbox interface {
	Run(ctx context.Context, spec sandbox.Spec, handle func(io.Reader)) (sandbox.Exit, error)
}

type Worker struct {
	Store       *store.Store
	Sandbox     Sandbox
	Rates       func(context.Context) (cost.Rates, error)
	Ledger      *cost.Ledger
	CostLimits  cost.Limits
	RunLimits   dshrun.Limits
	Image       string
	Network     string
	Runtime     string
	MemoryBytes int64
	CPUs        float64
	PIDs        int64
	APIKey      string
	Redactor    *redact.Redactor
	Poll        time.Duration
	Log         *log.Logger
	Now         func() time.Time
}

func (w *Worker) command() []string {
	return []string{"dsh", "--profile", "headless", "--patch", "/etc/runner/dsh.patch.yml", "--json", analysisTask}
}

func (w *Worker) spec(job store.Job, samplePath string) sandbox.Spec {
	return sandbox.Spec{
		Name: "rea-job-" + job.ID, Image: w.Image, Command: w.command(),
		Env:        []string{keyVariable + "=" + w.APIKey},
		SamplePath: samplePath, SampleTarget: sampleTarget,
		Network: w.Network, Runtime: w.Runtime,
		MemoryBytes: w.MemoryBytes, CPUs: w.CPUs, PIDs: w.PIDs,
		Labels: map[string]string{"app": "rea-anything", "job": job.ID},
	}
}

func (w *Worker) clean(text string, redactions *int) string {
	cleaned, found := w.Redactor.Text(text)
	*redactions += found
	return cleaned
}

func (w *Worker) storeFinding(ctx context.Context, jobID string, count, redactions *int) func(finding.Finding) error {
	return func(parsed finding.Finding) error {
		if *count >= maxFindings {
			return nil
		}
		evidence := make([]store.Evidence, 0, len(parsed.Evidence))
		for _, item := range parsed.Evidence {
			evidence = append(evidence, store.Evidence{Source: w.clean(item.Source, redactions), Detail: w.clean(item.Detail, redactions)})
		}
		_, err := w.Store.AddFinding(ctx, jobID, store.Finding{
			Category: parsed.Category, Label: w.clean(parsed.Label, redactions), Summary: w.clean(parsed.Summary, redactions),
			Evidence: evidence, Confidence: parsed.Confidence, CreatedAt: w.Now(),
		})
		if err != nil {
			return err
		}
		*count++
		return nil
	}
}

func failed(detail string) store.Result {
	return store.Result{Status: store.StatusFailed, Error: detail}
}

func (w *Worker) samplePath(ctx context.Context, job store.Job) (string, error) {
	upload, err := w.Store.GetUpload(ctx, job.UploadID)
	if err != nil {
		return "", err
	}
	if upload.DeletedAt != nil {
		return "", errors.New("the uploaded file has expired")
	}
	return filepath.Abs(upload.Path)
}

func (w *Worker) analyze(ctx context.Context, job store.Job) store.Result {
	path, err := w.samplePath(ctx, job)
	if err != nil {
		w.Log.Printf("job %s: sample unavailable: %v", job.ID, err)
		return failed("the uploaded file is no longer available")
	}
	rates, err := w.Rates(ctx)
	if err != nil {
		w.Log.Printf("job %s: pricing unavailable: %v", job.ID, err)
		return failed("model pricing could not be confirmed, so the analysis was not started")
	}
	meter, err := cost.NewMeter(job.ID, rates, w.CostLimits, w.Ledger, w.Now)
	if errors.Is(err, cost.ErrTotalBudgetExceeded) {
		return store.Result{Status: dshrun.StatusBudgetExceeded, Error: "the platform budget is exhausted"}
	}
	if err != nil {
		w.Log.Printf("job %s: meter unavailable: %v", job.ID, err)
		return failed("spend tracking is unavailable, so the analysis was not started")
	}

	runCtx, cancel := context.WithTimeout(ctx, w.RunLimits.Timeout)
	defer cancel()
	stored, redactions := 0, 0
	events := newCollector(w.storeFinding(context.WithoutCancel(ctx), job.ID, &stored, &redactions), func(steps int) {
		if err := w.Store.UpdateProgress(context.WithoutCancel(ctx), job.ID, steps, meter.Spent()); err != nil {
			w.Log.Printf("job %s: progress not recorded: %v", job.ID, err)
		}
	})
	var outcome dshrun.Outcome
	var streamErr error
	exit, runErr := w.Sandbox.Run(runCtx, w.spec(job, path), func(stdout io.Reader) {
		outcome, streamErr = dshrun.Consume(stdout, meter, w.RunLimits, events.handle)
	})
	result := store.Result{Report: w.clean(events.report, &redactions), SpentUSD: meter.Spent(), Steps: outcome.Steps}
	switch {
	case outcome.Status == dshrun.StatusFailed:
		w.Log.Printf("job %s: run failed: %s", job.ID, outcome.Detail)
		result.Status, result.Error = store.StatusFailed, "the analysis stopped because of an internal error"
	case outcome.Status != "":
		result.Status, result.Error = outcome.Status, outcome.Detail
	case errors.Is(runCtx.Err(), context.DeadlineExceeded):
		result.Status, result.Error = dshrun.StatusTimeout, fmt.Sprintf("exceeded %s", w.RunLimits.Timeout)
	case ctx.Err() != nil:
		result.Status, result.Error = store.StatusFailed, "the worker was stopped during the analysis"
	case runErr != nil || streamErr != nil || exit.Code != 0:
		w.Log.Printf("job %s: sandbox failed: exit %d, run %v, stream %v, diagnostics %.*q", job.ID, exit.Code, runErr, streamErr, diagnosticsShown, exit.Diagnostics)
		result.Status, result.Error = store.StatusFailed, "the analysis sandbox failed"
	default:
		result.Status = store.StatusCompleted
	}
	w.Log.Printf("job %s: %s, %d steps, %d findings stored, %d rejected, %d redactions, $%.4f", job.ID, result.Status, result.Steps, stored, events.rejected, redactions, result.SpentUSD)
	return result
}

func (w *Worker) process(ctx context.Context, job store.Job) {
	result := w.analyze(ctx, job)
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finishTimeout)
	defer cancel()
	if err := w.Store.FinishJob(finishCtx, job.ID, result, w.Now()); err != nil {
		w.Log.Printf("job %s: could not record result: %v", job.ID, err)
	}
}

func (w *Worker) Run(ctx context.Context) error {
	if err := w.RunLimits.Validate(); err != nil {
		return err
	}
	if w.APIKey == "" || w.Image == "" || w.Poll <= 0 || w.Redactor == nil {
		return errors.New("worker needs an API key, a runner image, a poll interval and a redactor")
	}
	for {
		job, err := w.Store.ClaimNextJob(ctx, w.Now())
		switch {
		case err == nil:
			w.process(ctx, job)
			continue
		case ctx.Err() != nil:
			return nil
		case !errors.Is(err, store.ErrNotFound):
			w.Log.Printf("claim job: %v", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(w.Poll):
		}
	}
}
