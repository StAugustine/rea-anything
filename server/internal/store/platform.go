package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const (
	PauseRejected = "key_rejected"
	PauseNoCredit = "no_credit"
)

type PlatformPause struct {
	Reason  string
	Since   time.Time
	ProbeAt time.Time
	Probes  int
}

type PlatformStatus struct {
	Pause     *PlatformPause
	OpenLanes int
	LanesAt   *time.Time
}

const ensurePlatformRow = `INSERT INTO platform_status (id) VALUES (1) ON CONFLICT (id) DO NOTHING`

func (s *Store) platformExec(ctx context.Context, action, query string, args ...any) (sql.Result, error) {
	if _, err := s.db.ExecContext(ctx, ensurePlatformRow); err != nil {
		return nil, fmt.Errorf("%s: %w", action, err)
	}
	result, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", action, err)
	}
	return result, nil
}

func (s *Store) PausePlatform(ctx context.Context, reason string, now time.Time, backoff func(probes int) time.Duration) (PlatformPause, error) {
	current, err := s.PlatformStatus(ctx)
	if err != nil {
		return PlatformPause{}, err
	}
	next := PlatformPause{Reason: reason, Since: now}
	if current.Pause != nil {
		next.Since, next.Probes = current.Pause.Since, current.Pause.Probes+1
	}
	next.ProbeAt = now.Add(backoff(next.Probes))
	if _, err := s.platformExec(ctx, "pause platform",
		`UPDATE platform_status SET pause_reason = ?, paused_at = ?, probe_at = ?, probes = ? WHERE id = 1`,
		next.Reason, millis(next.Since), millis(next.ProbeAt), next.Probes); err != nil {
		return PlatformPause{}, err
	}
	return next, nil
}

func (s *Store) ResumePlatform(ctx context.Context) (bool, error) {
	result, err := s.platformExec(ctx, "resume platform",
		`UPDATE platform_status SET pause_reason = '', paused_at = NULL, probe_at = NULL, probes = 0 WHERE id = 1 AND pause_reason <> ''`)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("resume platform: %w", err)
	}
	return changed == 1, nil
}

func (s *Store) TakePlatformProbe(ctx context.Context, now time.Time, hold time.Duration) (bool, error) {
	result, err := s.platformExec(ctx, "take platform probe",
		`UPDATE platform_status SET probe_at = ? WHERE id = 1 AND pause_reason <> '' AND probe_at <= ?`,
		millis(now.Add(hold)), millis(now))
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("take platform probe: %w", err)
	}
	return changed == 1, nil
}

func (s *Store) SetPlatformLanes(ctx context.Context, open int, now time.Time) error {
	_, err := s.platformExec(ctx, "set platform lanes",
		`UPDATE platform_status SET open_lanes = ?, lanes_at = ? WHERE id = 1`, open, millis(now))
	return err
}

func (s *Store) PlatformStatus(ctx context.Context) (PlatformStatus, error) {
	var (
		reason            string
		pausedAt, probeAt sql.NullInt64
		probes, openLanes int
		lanesAt           sql.NullInt64
		status            PlatformStatus
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT pause_reason, paused_at, probe_at, probes, open_lanes, lanes_at FROM platform_status WHERE id = 1`).
		Scan(&reason, &pausedAt, &probeAt, &probes, &openLanes, &lanesAt)
	if errors.Is(err, sql.ErrNoRows) {
		return status, nil
	}
	if err != nil {
		return status, fmt.Errorf("platform status: %w", err)
	}
	status.OpenLanes = openLanes
	if lanesAt.Valid {
		at := fromMillis(lanesAt.Int64)
		status.LanesAt = &at
	}
	if reason != "" && pausedAt.Valid && probeAt.Valid {
		status.Pause = &PlatformPause{Reason: reason, Since: fromMillis(pausedAt.Int64), ProbeAt: fromMillis(probeAt.Int64), Probes: probes}
	}
	return status, nil
}

func (s *Store) HoldForPlatform(ctx context.Context, id string) error {
	return s.inTx(ctx, "hold job for the platform", func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx,
			`UPDATE jobs SET status = ?, started_at = NULL, steps = 0, spent_usd = 0, redactions = 0, report = '', overview = '', error = ''
			 WHERE id = ? AND status = ? AND key_source = ? AND spent_usd = 0`,
			StatusQueued, id, StatusRunning, KeyPlatform)
		if err := expectOneRow(result, err, "update job", ErrInvalidTransition); err != nil {
			return err
		}
		for _, table := range []string{"findings", "job_activity", "job_prep"} {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE job_id = ?`, id); err != nil {
				return fmt.Errorf("clear %s: %w", table, err)
			}
		}
		return nil
	})
}
