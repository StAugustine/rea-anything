package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type Health struct {
	Queued           int
	Running          int
	OldestQueued     *time.Time
	OldestUpload     *time.Time
	StoredUploads    int
	StoredBytes      int64
	PlatformSpendUSD float64
	UserSpendUSD     float64
	OpenSessions     int
}

func instant(value sql.NullInt64) *time.Time {
	if !value.Valid {
		return nil
	}
	at := fromMillis(value.Int64)
	return &at
}

func (s *Store) Health(ctx context.Context, now time.Time) (Health, error) {
	var health Health
	var oldestQueued, oldestUpload sql.NullInt64
	dayStart := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
	err := s.db.QueryRowContext(ctx,
		`SELECT
			(SELECT COUNT(*) FROM jobs WHERE status = ?),
			(SELECT COUNT(*) FROM jobs WHERE status = ?),
			(SELECT MIN(created_at) FROM jobs WHERE status = ?),
			(SELECT MIN(created_at) FROM uploads WHERE deleted_at IS NULL),
			(SELECT COUNT(*) FROM uploads WHERE deleted_at IS NULL),
			(SELECT COALESCE(SUM(size), 0) FROM uploads WHERE deleted_at IS NULL),
			(SELECT COALESCE(SUM(spent_usd), 0) FROM jobs WHERE key_source = ? AND started_at >= ?),
			(SELECT COALESCE(SUM(spent_usd), 0) FROM jobs WHERE key_source = ? AND started_at >= ?),
			(SELECT COUNT(*) FROM upload_sessions WHERE expires_at > ?)`,
		StatusQueued, StatusRunning, StatusQueued, KeyPlatform, millis(dayStart), KeyUser, millis(dayStart), millis(now),
	).Scan(&health.Queued, &health.Running, &oldestQueued, &oldestUpload, &health.StoredUploads, &health.StoredBytes,
		&health.PlatformSpendUSD, &health.UserSpendUSD, &health.OpenSessions)
	if err != nil {
		return Health{}, fmt.Errorf("read health: %w", err)
	}
	health.OldestQueued, health.OldestUpload = instant(oldestQueued), instant(oldestUpload)
	return health, nil
}

type AdminJob struct {
	Job
	Kind string
	Size int64
}

func (s *Store) AdminJobs(ctx context.Context, status string, limit int) (jobs []AdminJob, err error) {
	where, args := `1 = 1`, []any{}
	if status != "" {
		where, args = `j.status = ?`, []any{status}
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT j.id, j.owner, j.status, j.visibility, j.key_source, COALESCE(j.error, ''), j.spent_usd, j.steps, j.taken_down,
		 j.created_at, j.started_at, j.finished_at, u.kind, u.size
		 FROM jobs j JOIN uploads u ON u.id = j.upload_id WHERE `+where+` ORDER BY j.created_at DESC, j.id LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var job AdminJob
		var created int64
		var started, finished sql.NullInt64
		if err := rows.Scan(&job.ID, &job.Owner, &job.Status, &job.Visibility, &job.KeySource, &job.Error, &job.SpentUSD, &job.Steps, &job.TakenDown,
			&created, &started, &finished, &job.Kind, &job.Size); err != nil {
			return nil, fmt.Errorf("list jobs: %w", err)
		}
		job.CreatedAt, job.StartedAt, job.FinishedAt = fromMillis(created), instant(started), instant(finished)
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

type Tally struct {
	Name     string
	Jobs     int
	SpentUSD float64
}

func (s *Store) tally(ctx context.Context, column string) (tallies []Tally, err error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+column+`, COUNT(*), COALESCE(SUM(j.spent_usd), 0) FROM jobs j JOIN uploads u ON u.id = j.upload_id GROUP BY 1 ORDER BY 2 DESC, 1`)
	if err != nil {
		return nil, fmt.Errorf("tally jobs: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var item Tally
		if err := rows.Scan(&item.Name, &item.Jobs, &item.SpentUSD); err != nil {
			return nil, fmt.Errorf("tally jobs: %w", err)
		}
		tallies = append(tallies, item)
	}
	return tallies, rows.Err()
}

type Totals struct {
	ByStatus    []Tally
	ByKind      []Tally
	ByKeySource []Tally
	Owners      int
	Public      int
	TakenDown   int
}

func (s *Store) Totals(ctx context.Context) (Totals, error) {
	var totals Totals
	var err error
	if totals.ByStatus, err = s.tally(ctx, `j.status`); err != nil {
		return Totals{}, err
	}
	if totals.ByKind, err = s.tally(ctx, `u.kind`); err != nil {
		return Totals{}, err
	}
	if totals.ByKeySource, err = s.tally(ctx, `j.key_source`); err != nil {
		return Totals{}, err
	}
	err = s.db.QueryRowContext(ctx,
		`SELECT (SELECT COUNT(DISTINCT owner) FROM jobs), (SELECT COUNT(*) FROM jobs WHERE visibility = ? AND taken_down = 0), (SELECT COUNT(*) FROM jobs WHERE taken_down = 1)`,
		VisibilityPublic).Scan(&totals.Owners, &totals.Public, &totals.TakenDown)
	if err != nil {
		return Totals{}, fmt.Errorf("count totals: %w", err)
	}
	return totals, nil
}
