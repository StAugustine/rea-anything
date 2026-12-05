package worker

import (
	"context"
	"strings"
	"testing"
	"time"

	"rea-anything/server/internal/sandbox"
	"rea-anything/server/internal/store"
)

const freeStep = `{"type":"status","phase":"step_end","usage":{"inputTokens":0,"outputTokens":0}}`

func providerError(code, message string) string {
	return `{"type":"status","phase":"turn_end","turn":1,"reason":{"kind":"error","error":{"message":"` + message + `","code":"` + code + `"}}}`
}

func TestQuotaWordingInsideAnAuthErrorMeansNoCredit(t *testing.T) {
	cases := []struct{ code, message, want string }{
		{"AUTH", "403: You have no permission to access this resource", modelKeyRejected},
		{"AUTH", "403 This API key has reached its spending limit", modelKeyNoCredit},
		{"PI_AI_ERROR", "402 Credit required. To prevent abuse, a positive balance is required for this model.", modelKeyNoCredit},
		{"PI_AI_ERROR", "402 You have reached your subscription quota limit.", modelKeyNoCredit},
		{"HTTP_402", "Account overdue", modelKeyNoCredit},
		{"PI_AI_ERROR", "something unexpected", ""},
		{"RATE_LIMIT", "429 quota of requests per minute", modelUnreachable},
		{"QUOTA", "", modelKeyNoCredit},
	}
	for _, c := range cases {
		if got := classifyModelFailure(c.code, c.message); got != c.want {
			t.Errorf("%s %q: got %q, want %q", c.code, c.message, got, c.want)
		}
	}
}

func TestPlatformKeyFailureBeforeAnySpendHoldsTheJobAndPausesThePlatform(t *testing.T) {
	box := &fakeSandbox{lines: []string{call("a", goodInput), result("a", "completed"), freeStep, providerError("AUTH", "403 spending limit reached")}, exit: sandbox.Exit{Code: 1}}
	h := newHarness(t, box)
	job := h.runOne(t, "j1")
	if job.Status != store.StatusQueued || job.Error != "" || job.Steps != 0 || job.StartedAt != nil {
		t.Fatalf("the job should wait in the queue: %+v", job)
	}
	ctx := context.Background()
	if findings, err := h.worker.Store.Findings(ctx, "j1", 0); err != nil || len(findings) != 0 {
		t.Fatalf("findings of the abandoned run must go: %+v %v", findings, err)
	}
	status, err := h.worker.Store.PlatformStatus(ctx)
	if err != nil || status.Pause == nil || status.Pause.Reason != store.PauseNoCredit {
		t.Fatalf("%+v %v", status, err)
	}
	if !strings.Contains(h.logs.String(), "ALERT platform key paused (no_credit)") {
		t.Fatalf("log: %s", h.logs.String())
	}
}

func TestOwnKeyFailureStillFailsTheJobAndLeavesThePlatformAlone(t *testing.T) {
	box := &fakeSandbox{lines: []string{freeStep, providerError("AUTH", "403 forbidden")}, exit: sandbox.Exit{Code: 1}}
	h := newHarness(t, box)
	ctx := context.Background()
	h.enqueue(t, "seed")
	sealed, err := h.worker.Sealer.Seal(ownKey, "own")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.worker.Store.CreateJob(ctx, store.Job{ID: "own", UploadID: "u", Owner: "o", CreatedAt: time.Now()}, sealed); err != nil {
		t.Fatal(err)
	}
	job, err := h.worker.Store.ClaimNextJobIn(ctx, store.LaneUser, time.Now())
	if err != nil || job.ID != "own" {
		t.Fatalf("%+v %v", job, err)
	}
	h.worker.process(ctx, job, h.worker.Sandbox)
	done, err := h.worker.Store.GetJob(ctx, "own")
	if err != nil || done.Status != store.StatusFailed || done.Error != modelKeyRejected {
		t.Fatalf("%+v %v", done, err)
	}
	status, err := h.worker.Store.PlatformStatus(ctx)
	if err != nil || status.Pause != nil {
		t.Fatalf("%+v %v", status, err)
	}
}

func TestPlatformKeyFailureAfterSpendingStillFails(t *testing.T) {
	box := &fakeSandbox{lines: []string{stepEvent, providerError("AUTH", "403 forbidden")}, exit: sandbox.Exit{Code: 1}}
	h := newHarness(t, box)
	job := h.runOne(t, "j1")
	if job.Status != store.StatusFailed || job.Error != modelKeyRejected {
		t.Fatalf("%+v", job)
	}
	status, err := h.worker.Store.PlatformStatus(context.Background())
	if err != nil || status.Pause != nil {
		t.Fatalf("a key that answered is not paused: %+v %v", status, err)
	}
}

func TestPausedPlatformLetsOnlyOwnKeyJobsAndOneProbeThrough(t *testing.T) {
	h := newHarness(t, &fakeSandbox{})
	ctx := context.Background()
	now := time.Now()
	h.worker.Now = func() time.Time { return now }
	if _, err := h.worker.Store.PausePlatform(ctx, store.PauseRejected, now, probeBackoff); err != nil {
		t.Fatal(err)
	}
	if lane, ok := h.worker.claimableLane(ctx, store.LaneRemote); ok {
		t.Fatalf("the remote lane runs only platform-key jobs, got %s", lane)
	}
	if lane, ok := h.worker.claimableLane(ctx, store.LanePlatform); !ok || lane != store.LaneUser {
		t.Fatalf("the local platform lane keeps serving own-key jobs, got %s %v", lane, ok)
	}
	now = now.Add(firstProbe)
	if lane, ok := h.worker.claimableLane(ctx, store.LaneRemote); !ok || lane != store.LaneRemote {
		t.Fatalf("one probe goes through once the backoff is over, got %s %v", lane, ok)
	}
	if _, ok := h.worker.claimableLane(ctx, store.LaneRemote); ok {
		t.Fatal("only one lane probes at a time")
	}
}

func TestAnsweredPlatformRunResumesThePlatform(t *testing.T) {
	h := newHarness(t, &fakeSandbox{lines: []string{stepEvent, finalEvent}})
	ctx := context.Background()
	if _, err := h.worker.Store.PausePlatform(ctx, store.PauseRejected, time.Now(), probeBackoff); err != nil {
		t.Fatal(err)
	}
	if job := h.runOne(t, "j1"); job.Status != store.StatusCompleted {
		t.Fatalf("%+v", job)
	}
	status, err := h.worker.Store.PlatformStatus(ctx)
	if err != nil || status.Pause != nil {
		t.Fatalf("%+v %v", status, err)
	}
}

func TestProbeBackoffDoublesUpToHalfAnHour(t *testing.T) {
	want := []time.Duration{5 * time.Minute, 10 * time.Minute, 20 * time.Minute, 30 * time.Minute, 30 * time.Minute}
	for probes, wait := range want {
		if got := probeBackoff(probes); got != wait {
			t.Errorf("%d probes: %s, want %s", probes, got, wait)
		}
	}
}
