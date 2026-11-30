package worker

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"rea-anything/server/internal/sandbox"
)

type fakeLeftovers struct {
	found   []sandbox.Leftover
	removed []string
	refuse  string
}

func (f *fakeLeftovers) Labeled(_ context.Context, key, value string) ([]sandbox.Leftover, error) {
	if key != appLabel || value != appName {
		return nil, errors.New("asked for the wrong label")
	}
	return f.found, nil
}

func (f *fakeLeftovers) Remove(id string) error {
	if id == f.refuse {
		return errors.New("daemon said no")
	}
	f.removed = append(f.removed, id)
	return nil
}

func leftover(id, job string) sandbox.Leftover {
	return sandbox.Leftover{ID: id, Labels: map[string]string{appLabel: appName, jobLabel: job}}
}

func TestOnlyContainersOfThisDatabasesFinishedJobsAreRemoved(t *testing.T) {
	h := newHarness(t, &fakeSandbox{})
	ctx := context.Background()
	h.enqueue(t, "stale")
	if _, err := h.worker.Store.ClaimNextJob(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := h.worker.Store.FailRunningJobs(ctx, "worker restarted", time.Now()); err != nil {
		t.Fatal(err)
	}
	h.enqueue(t, "live")
	if claimed, err := h.worker.Store.ClaimNextJob(ctx, time.Now()); err != nil || claimed.ID != "live" {
		t.Fatalf("%+v %v", claimed, err)
	}
	engine := &fakeLeftovers{found: []sandbox.Leftover{
		leftover("c-stale", "stale"),
		leftover("c-stale-inspect", "stale"),
		leftover("c-live", "live"),
		leftover("c-elsewhere", "job-of-another-deployment"),
		{ID: "c-unlabeled", Labels: map[string]string{appLabel: appName}},
	}}
	removed, err := RemoveLeftovers(ctx, engine, h.worker.Store)
	if err != nil || removed != 2 || !slices.Equal(engine.removed, []string{"c-stale", "c-stale-inspect"}) {
		t.Fatalf("%d %v %v", removed, engine.removed, err)
	}
}

func TestOneStubbornLeftoverDoesNotStopTheRest(t *testing.T) {
	h := newHarness(t, &fakeSandbox{})
	ctx := context.Background()
	h.enqueue(t, "a")
	h.enqueue(t, "b")
	engine := &fakeLeftovers{refuse: "c-a", found: []sandbox.Leftover{leftover("c-a", "a"), leftover("c-b", "b")}}
	removed, err := RemoveLeftovers(ctx, engine, h.worker.Store)
	if err == nil || removed != 1 || !slices.Equal(engine.removed, []string{"c-b"}) {
		t.Fatalf("%d %v %v", removed, engine.removed, err)
	}
}
