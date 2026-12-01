package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type Activity struct {
	Tool     string `json:"tool"`
	Symbol   string `json:"symbol,omitempty"`
	InFlight bool   `json:"in_flight"`
	Calls    int    `json:"calls"`
}

func (s *Store) SetActivity(ctx context.Context, jobID string, a Activity, now time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO job_activity (job_id, tool, symbol, in_flight, calls, updated_at)
		 SELECT id, ?, ?, ?, ?, ? FROM jobs WHERE id = ? AND status = ?
		 ON CONFLICT (job_id) DO UPDATE SET tool = excluded.tool, symbol = excluded.symbol, in_flight = excluded.in_flight, calls = excluded.calls, updated_at = excluded.updated_at`,
		a.Tool, a.Symbol, a.InFlight, a.Calls, millis(now), jobID, StatusRunning)
	if err != nil {
		return fmt.Errorf("set activity: %w", err)
	}
	return nil
}

func (s *Store) CurrentActivity(ctx context.Context, jobID string) (Activity, bool, error) {
	var a Activity
	err := s.db.QueryRowContext(ctx,
		`SELECT a.tool, a.symbol, a.in_flight, a.calls FROM job_activity a JOIN jobs j ON j.id = a.job_id WHERE a.job_id = ? AND j.status = ?`,
		jobID, StatusRunning).Scan(&a.Tool, &a.Symbol, &a.InFlight, &a.Calls)
	if errors.Is(err, sql.ErrNoRows) {
		return Activity{}, false, nil
	}
	if err != nil {
		return Activity{}, false, fmt.Errorf("read activity: %w", err)
	}
	return a, true, nil
}

func (s *Store) ClearActivity(ctx context.Context, jobID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM job_activity WHERE job_id = ?`, jobID); err != nil {
		return fmt.Errorf("clear activity: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM job_prep WHERE job_id = ?`, jobID); err != nil {
		return fmt.Errorf("clear prep: %w", err)
	}
	return nil
}
