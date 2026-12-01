package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const (
	PrepUnpack   = "unpack"
	PrepTransfer = "transfer"
	PrepSandbox  = "sandbox"
)

type Prep struct {
	Phase string `json:"phase"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
}

func (s *Store) SetPrep(ctx context.Context, jobID string, p Prep, now time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO job_prep (job_id, phase, done, total, updated_at)
		 SELECT id, ?, ?, ?, ? FROM jobs WHERE id = ? AND status = ?
		 ON CONFLICT (job_id) DO UPDATE SET phase = excluded.phase, done = excluded.done, total = excluded.total, updated_at = excluded.updated_at`,
		p.Phase, p.Done, p.Total, millis(now), jobID, StatusRunning)
	if err != nil {
		return fmt.Errorf("set prep: %w", err)
	}
	return nil
}

func (s *Store) CurrentPrep(ctx context.Context, jobID string) (Prep, bool, error) {
	var p Prep
	err := s.db.QueryRowContext(ctx,
		`SELECT p.phase, p.done, p.total FROM job_prep p JOIN jobs j ON j.id = p.job_id WHERE p.job_id = ? AND j.status = ?`,
		jobID, StatusRunning).Scan(&p.Phase, &p.Done, &p.Total)
	if errors.Is(err, sql.ErrNoRows) {
		return Prep{}, false, nil
	}
	if err != nil {
		return Prep{}, false, fmt.Errorf("read prep: %w", err)
	}
	return p, true, nil
}
