package worker

import (
	"context"
	"errors"
	"fmt"

	"rea-anything/server/internal/sandbox"
	"rea-anything/server/internal/store"
)

const (
	appLabel = "app"
	appName  = "rea-anything"
	jobLabel = "job"
)

type Leftovers interface {
	Labeled(ctx context.Context, key, value string) ([]sandbox.Leftover, error)
	Remove(id string) error
}

func RemoveLeftovers(ctx context.Context, engine Leftovers, db *store.Store) (int, error) {
	found, err := engine.Labeled(ctx, appLabel, appName)
	if err != nil {
		return 0, err
	}
	removed := 0
	var failures error
	for _, item := range found {
		job, err := db.GetJob(ctx, item.Labels[jobLabel])
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return removed, err
		}
		if job.Status == store.StatusRunning {
			continue
		}
		if err := engine.Remove(item.ID); err != nil {
			failures = errors.Join(failures, fmt.Errorf("remove leftover container of job %s: %w", job.ID, err))
			continue
		}
		removed++
	}
	return removed, failures
}
