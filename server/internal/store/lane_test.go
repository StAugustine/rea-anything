package store

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func seedOwnedJob(t *testing.T, s *Store, id, owner string, created time.Time, ownKey bool) {
	t.Helper()
	var sealed []byte
	if ownKey {
		sealed = []byte("sealed-" + id)
	}
	if err := s.CreateJob(context.Background(), Job{ID: id, UploadID: "u1", Owner: owner, CreatedAt: created}, sealed); err != nil {
		t.Fatal(err)
	}
}

func claimID(t *testing.T, s *Store, lane Lane) string {
	t.Helper()
	job, err := s.ClaimNextJobIn(context.Background(), lane, base)
	if errors.Is(err, ErrNotFound) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return job.ID
}

func TestUserLaneNeverTakesPlatformJobs(t *testing.T) {
	s := open(t)
	seedUpload(t, s, "u1", base.Add(time.Hour))
	seedOwnedJob(t, s, "p1", "alice", base, false)
	seedOwnedJob(t, s, "p2", "bob", base.Add(time.Second), false)
	if got := claimID(t, s, LaneUser); got != "" {
		t.Fatalf("user lane claimed %q", got)
	}
}

func TestPlatformLanePrefersPlatformJobs(t *testing.T) {
	s := open(t)
	seedUpload(t, s, "u1", base.Add(time.Hour))
	seedOwnedJob(t, s, "own", "alice", base, true)
	seedOwnedJob(t, s, "plat", "bob", base.Add(time.Second), false)
	if got := claimID(t, s, LanePlatform); got != "plat" {
		t.Fatalf("platform lane claimed %q first", got)
	}
	if got := claimID(t, s, LanePlatform); got != "own" {
		t.Fatalf("idle platform lane claimed %q", got)
	}
}

func TestUserLaneTakesOwnKeyJobsInOrder(t *testing.T) {
	s := open(t)
	seedUpload(t, s, "u1", base.Add(time.Hour))
	seedOwnedJob(t, s, "plat", "carol", base, false)
	seedOwnedJob(t, s, "b", "bob", base.Add(2*time.Second), true)
	seedOwnedJob(t, s, "a", "alice", base.Add(time.Second), true)
	if got := claimID(t, s, LaneUser); got != "a" {
		t.Fatalf("got %q", got)
	}
	if got := claimID(t, s, LaneUser); got != "b" {
		t.Fatalf("got %q", got)
	}
}

func TestOneRunningOwnKeyJobPerOwner(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	seedUpload(t, s, "u1", base.Add(time.Hour))
	seedOwnedJob(t, s, "a1", "alice", base, true)
	seedOwnedJob(t, s, "a2", "alice", base.Add(time.Second), true)
	seedOwnedJob(t, s, "b1", "bob", base.Add(2*time.Second), true)
	if got := claimID(t, s, LaneUser); got != "a1" {
		t.Fatalf("got %q", got)
	}
	if got := claimID(t, s, LanePlatform); got != "b1" {
		t.Fatalf("platform lane picked %q while alice already runs one", got)
	}
	if got := claimID(t, s, LaneUser); got != "" {
		t.Fatalf("second job of a busy owner claimed: %q", got)
	}
	if err := s.FinishJob(ctx, "a1", Result{Status: StatusCompleted}, base); err != nil {
		t.Fatal(err)
	}
	if got := claimID(t, s, LaneUser); got != "a2" {
		t.Fatalf("after alice finished: %q", got)
	}
}

func TestPlatformJobsDoNotCountAgainstOwnKeyCap(t *testing.T) {
	s := open(t)
	seedUpload(t, s, "u1", base.Add(time.Hour))
	seedOwnedJob(t, s, "p", "alice", base, false)
	seedOwnedJob(t, s, "own", "alice", base.Add(time.Second), true)
	if got := claimID(t, s, LanePlatform); got != "p" {
		t.Fatalf("got %q", got)
	}
	if got := claimID(t, s, LaneUser); got != "own" {
		t.Fatalf("got %q", got)
	}
}

func TestRemoteLaneTakesOnlyPlatformJobs(t *testing.T) {
	s := open(t)
	seedUpload(t, s, "u1", base.Add(time.Hour))
	seedOwnedJob(t, s, "own", "alice", base, true)
	seedOwnedJob(t, s, "plat", "bob", base.Add(time.Second), false)
	if got := claimID(t, s, LaneRemote); got != "plat" {
		t.Fatalf("got %q", got)
	}
	if got := claimID(t, s, LaneRemote); got != "" {
		t.Fatalf("the remote lane took a job run with the owner's key: %q", got)
	}
	if got := claimID(t, s, LaneUser); got != "own" {
		t.Fatalf("got %q", got)
	}
}

func TestUnknownLaneIsRejected(t *testing.T) {
	s := open(t)
	if _, err := s.ClaimNextJobIn(context.Background(), Lane("any"), base); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestLanesClaimExclusively(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	seedUpload(t, s, "u1", base.Add(time.Hour))
	const owners = 6
	for i := range owners {
		seedOwnedJob(t, s, "own"+string(rune('a'+i)), "owner"+string(rune('a'+i)), base.Add(time.Duration(i)*time.Second), true)
		seedOwnedJob(t, s, "plat"+string(rune('a'+i)), "owner"+string(rune('a'+i)), base.Add(time.Duration(i)*time.Second), false)
	}
	var mu sync.Mutex
	seen := map[string]int{}
	var wg sync.WaitGroup
	for i := range 16 {
		lane := []Lane{LanePlatform, LaneUser, LaneRemote}[i%3]
		wg.Go(func() {
			for {
				job, err := s.ClaimNextJobIn(ctx, lane, base)
				if errors.Is(err, ErrNotFound) {
					return
				}
				if err != nil {
					t.Error(err)
					return
				}
				mu.Lock()
				seen[job.ID]++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if len(seen) != 2*owners {
		t.Fatalf("claimed %v", seen)
	}
	for id, count := range seen {
		if count != 1 {
			t.Errorf("%s claimed %d times", id, count)
		}
	}
}

func TestAReturnedJobIsQueuedAgainAFewTimesAtMost(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	seedUpload(t, s, "u1", base.Add(time.Hour))
	seedOwnedJob(t, s, "first", "alice", base, false)
	seedOwnedJob(t, s, "second", "bob", base.Add(time.Second), false)
	for range 2 {
		if got := claimID(t, s, LaneRemote); got != "first" {
			t.Fatalf("a returned job keeps its place at the front: %q", got)
		}
		if err := s.ReturnToQueue(ctx, "first", 2, base); err != nil {
			t.Fatal(err)
		}
		job, err := s.GetJob(ctx, "first")
		if err != nil || job.Status != StatusQueued || job.StartedAt != nil {
			t.Fatalf("%+v %v", job, err)
		}
	}
	if got := claimID(t, s, LaneRemote); got != "first" {
		t.Fatalf("got %q", got)
	}
	if err := s.ReturnToQueue(ctx, "first", 2, base); !errors.Is(err, ErrReturnedTooOften) {
		t.Fatalf("a third return was allowed: %v", err)
	}
	if job, err := s.GetJob(ctx, "first"); err != nil || job.Status != StatusRunning {
		t.Fatalf("a refused return leaves the job running for the worker to fail: %+v %v", job, err)
	}
}

func TestOnlyAnUntouchedPlatformJobCanBeReturned(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	seedUpload(t, s, "u1", base.Add(time.Hour))
	seedOwnedJob(t, s, "queued", "alice", base, false)
	if err := s.ReturnToQueue(ctx, "queued", 3, base); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("a queued job was returned: %v", err)
	}
	if got := claimID(t, s, LanePlatform); got != "queued" {
		t.Fatalf("got %q", got)
	}
	if err := s.UpdateProgress(ctx, "queued", 1, 0.01); err != nil {
		t.Fatal(err)
	}
	if err := s.ReturnToQueue(ctx, "queued", 3, base); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("a job that already spent was returned: %v", err)
	}
	seedOwnedJob(t, s, "own", "bob", base.Add(time.Second), true)
	if got := claimID(t, s, LaneUser); got != "own" {
		t.Fatalf("got %q", got)
	}
	if err := s.ReturnToQueue(ctx, "own", 3, base); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("an own-key job was returned: %v", err)
	}
}

func TestAReturnedJobCanStillBeDeleted(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	seedUpload(t, s, "u1", base.Add(time.Hour))
	seedOwnedJob(t, s, "j1", "alice", base, false)
	claimID(t, s, LaneRemote)
	if err := s.ReturnToQueue(ctx, "j1", 3, base); err != nil {
		t.Fatal(err)
	}
	claimID(t, s, LaneRemote)
	if err := s.FinishJob(ctx, "j1", Result{Status: StatusFailed, Error: "x"}, base); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteJob(ctx, "j1", "alice", base); err != nil {
		t.Fatal(err)
	}
}
