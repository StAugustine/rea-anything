package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type UploadSession struct {
	ID          string
	Owner       string
	Filename    string
	Size        int64
	PlatformKey bool
	CreatedAt   time.Time
	ExpiresAt   time.Time
}

func (s *Store) CreateUploadSession(ctx context.Context, session UploadSession) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO upload_sessions (id, owner, filename, size, platform_key, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		session.ID, session.Owner, session.Filename, session.Size, session.PlatformKey, millis(session.CreatedAt), millis(session.ExpiresAt))
	if err != nil {
		return fmt.Errorf("create upload session: %w", err)
	}
	return nil
}

func scanSession(row interface{ Scan(...any) error }) (UploadSession, error) {
	var session UploadSession
	var created, expires int64
	if err := row.Scan(&session.ID, &session.Owner, &session.Filename, &session.Size, &session.PlatformKey, &created, &expires); err != nil {
		return UploadSession{}, err
	}
	session.CreatedAt, session.ExpiresAt = time.UnixMilli(created).UTC(), time.UnixMilli(expires).UTC()
	return session, nil
}

const sessionColumns = `id, owner, filename, size, platform_key, created_at, expires_at`

func (s *Store) OwnedUploadSession(ctx context.Context, id, owner string) (UploadSession, error) {
	session, err := scanSession(s.db.QueryRowContext(ctx, `SELECT `+sessionColumns+` FROM upload_sessions WHERE id = ? AND owner = ?`, id, owner))
	if errors.Is(err, sql.ErrNoRows) {
		return UploadSession{}, ErrNotFound
	}
	if err != nil {
		return UploadSession{}, fmt.Errorf("get upload session: %w", err)
	}
	return session, nil
}

func (s *Store) OpenUploadSessions(ctx context.Context, owner string, now time.Time) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM upload_sessions WHERE owner = ? AND expires_at > ?`, owner, millis(now)).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count upload sessions: %w", err)
	}
	return count, nil
}

func (s *Store) DeleteUploadSession(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM upload_sessions WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete upload session: %w", err)
	}
	return nil
}

func (s *Store) ExpiredUploadSessions(ctx context.Context, now time.Time) ([]UploadSession, error) {
	return s.sessionsWhere(ctx, "expired", `expires_at <= ?`, millis(now))
}

func (s *Store) LiveUploadSessions(ctx context.Context, now time.Time) ([]UploadSession, error) {
	return s.sessionsWhere(ctx, "live", `expires_at > ?`, millis(now))
}

func (s *Store) sessionsWhere(ctx context.Context, which, where string, args ...any) (sessions []UploadSession, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+sessionColumns+` FROM upload_sessions WHERE `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("list %s upload sessions: %w", which, err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		session, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("read upload session: %w", err)
		}
		sessions = append(sessions, session)
	}
	return sessions, rows.Err()
}

func (s *Store) UploadSessionExists(ctx context.Context, id string) (bool, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM upload_sessions WHERE id = ?`, id).Scan(&count); err != nil {
		return false, fmt.Errorf("look up upload session: %w", err)
	}
	return count > 0, nil
}
