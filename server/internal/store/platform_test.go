package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func fixedBackoff(int) time.Duration { return 5 * time.Minute }

func TestPlatformStatusStartsOpenAndUnknown(t *testing.T) {
	s := open(t)
	status, err := s.PlatformStatus(context.Background())
	if err != nil || status.Pause != nil || status.LanesAt != nil {
		t.Fatalf("%+v %v", status, err)
	}
}

func TestPausingAgainKeepsTheFirstTimeAndCountsProbes(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	first, err := s.PausePlatform(ctx, PauseRejected, base, fixedBackoff)
	if err != nil || first.Probes != 0 || !first.ProbeAt.Equal(base.Add(5*time.Minute)) {
		t.Fatalf("%+v %v", first, err)
	}
	again, err := s.PausePlatform(ctx, PauseNoCredit, base.Add(time.Hour), fixedBackoff)
	if err != nil || again.Probes != 1 || !again.Since.Equal(base) || again.Reason != PauseNoCredit {
		t.Fatalf("%+v %v", again, err)
	}
	resumed, err := s.ResumePlatform(ctx)
	if err != nil || !resumed {
		t.Fatalf("%v %v", resumed, err)
	}
	if resumed, err := s.ResumePlatform(ctx); err != nil || resumed {
		t.Fatalf("resuming an open platform changes nothing: %v %v", resumed, err)
	}
}

func TestOnlyOneProbeIsTakenPerWindow(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	if taken, err := s.TakePlatformProbe(ctx, base, time.Minute); err != nil || taken {
		t.Fatalf("no pause, no probe: %v %v", taken, err)
	}
	if _, err := s.PausePlatform(ctx, PauseRejected, base, fixedBackoff); err != nil {
		t.Fatal(err)
	}
	if taken, _ := s.TakePlatformProbe(ctx, base.Add(time.Minute), time.Minute); taken {
		t.Fatal("probe before the backoff is over")
	}
	later := base.Add(5 * time.Minute)
	if taken, err := s.TakePlatformProbe(ctx, later, time.Minute); err != nil || !taken {
		t.Fatalf("%v %v", taken, err)
	}
	if taken, _ := s.TakePlatformProbe(ctx, later, time.Minute); taken {
		t.Fatal("a second probe in the same window")
	}
}

func TestLanesAreRecorded(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	if err := s.SetPlatformLanes(ctx, 2, base); err != nil {
		t.Fatal(err)
	}
	status, err := s.PlatformStatus(ctx)
	if err != nil || status.OpenLanes != 2 || status.LanesAt == nil || !status.LanesAt.Equal(base) {
		t.Fatalf("%+v %v", status, err)
	}
}

func TestHoldPutsAnUnpaidPlatformJobBackWithoutItsFindings(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	seedUpload(t, s, "u1", base.Add(time.Hour))
	seedOwnedJob(t, s, "plat", "a", base, false)
	seedOwnedJob(t, s, "own", "b", base.Add(time.Second), true)
	if claimID(t, s, LaneRemote) != "plat" || claimID(t, s, LaneUser) != "own" {
		t.Fatal("claims")
	}
	if _, err := s.AddFinding(ctx, "plat", Finding{Category: "permission", Label: "x", Summary: "y", Confidence: "observed"}); err != nil {
		t.Fatal(err)
	}
	if err := s.HoldForPlatform(ctx, "own"); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("own-key jobs are not held: %v", err)
	}
	if err := s.HoldForPlatform(ctx, "plat"); err != nil {
		t.Fatal(err)
	}
	job, err := s.GetJob(ctx, "plat")
	if err != nil || job.Status != StatusQueued || job.StartedAt != nil {
		t.Fatalf("%+v %v", job, err)
	}
	if findings, err := s.Findings(ctx, "plat", 0); err != nil || len(findings) != 0 {
		t.Fatalf("%+v %v", findings, err)
	}
	if claimID(t, s, LaneRemote) != "plat" {
		t.Fatal("the held job is claimed again")
	}
	if err := s.UpdateProgress(ctx, "plat", 1, 0.01); err != nil {
		t.Fatal(err)
	}
	if err := s.HoldForPlatform(ctx, "plat"); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("a paid run is not held: %v", err)
	}
}
