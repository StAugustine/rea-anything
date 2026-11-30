package upload

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"rea-anything/server/internal/store"
)

const (
	DefaultPartBytes   = 32 << 20
	DefaultSessionTTL  = time.Hour
	DefaultOpenPerUser = 2
	sessionPrefix      = "part-"
	sessionFileMode    = 0o600
)

var (
	ErrNoSession       = errors.New("no such upload session")
	ErrTooManySessions = errors.New("too many unfinished uploads")
	ErrIncomplete      = errors.New("upload is not complete")
	sessionID          = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

type OffsetError struct {
	Received int64
}

func (e *OffsetError) Error() string {
	return fmt.Sprintf("the upload continues at byte %d", e.Received)
}

type Progress struct {
	ID        string
	Size      int64
	Received  int64
	PartBytes int64
	ExpiresAt time.Time
}

type sessionLocks struct {
	mu   sync.Mutex
	held map[string]*sync.Mutex
}

func (l *sessionLocks) lock(id string) func() {
	l.mu.Lock()
	if l.held == nil {
		l.held = map[string]*sync.Mutex{}
	}
	one, ok := l.held[id]
	if !ok {
		one = &sync.Mutex{}
		l.held[id] = one
	}
	l.mu.Unlock()
	one.Lock()
	return one.Unlock
}

func (l *sessionLocks) forget(id string) {
	l.mu.Lock()
	delete(l.held, id)
	l.mu.Unlock()
}

func (s *Service) partBytes() int64 {
	if s.PartBytes > 0 {
		return s.PartBytes
	}
	return DefaultPartBytes
}

func (s *Service) sessionPath(id string) string {
	return filepath.Join(s.Dir, sessionPrefix+id)
}

func (s *Service) progress(session store.UploadSession) (Progress, error) {
	info, err := os.Stat(s.sessionPath(session.ID))
	if err != nil {
		return Progress{}, fmt.Errorf("read upload session: %w", err)
	}
	return Progress{ID: session.ID, Size: session.Size, Received: info.Size(), PartBytes: s.partBytes(), ExpiresAt: session.ExpiresAt}, nil
}

func (s *Service) owned(ctx context.Context, id, owner string) (store.UploadSession, error) {
	if !sessionID.MatchString(id) || owner == "" {
		return store.UploadSession{}, ErrNoSession
	}
	session, err := s.Store.OwnedUploadSession(ctx, id, owner)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !session.ExpiresAt.After(s.Now())) {
		return store.UploadSession{}, ErrNoSession
	}
	return session, err
}

func (s *Service) Begin(ctx context.Context, owner, filename string, size int64, platformKey bool) (Progress, error) {
	switch {
	case size <= 0:
		return Progress{}, ErrEmpty
	case size > s.MaxBytes:
		return Progress{}, ErrTooLarge
	}
	open, err := s.Store.OpenUploadSessions(ctx, owner, s.Now())
	if err != nil {
		return Progress{}, err
	}
	if open >= DefaultOpenPerUser {
		return Progress{}, ErrTooManySessions
	}
	release, err := s.reserve(ctx, size, 0)
	if err != nil {
		return Progress{}, err
	}
	defer release()
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return Progress{}, fmt.Errorf("prepare storage: %w", err)
	}
	id, err := NewID()
	if err != nil {
		return Progress{}, err
	}
	file, err := os.OpenFile(s.sessionPath(id), os.O_WRONLY|os.O_CREATE|os.O_EXCL, sessionFileMode)
	if err != nil {
		return Progress{}, fmt.Errorf("create upload file: %w", err)
	}
	if err := file.Close(); err != nil {
		return Progress{}, errors.Join(fmt.Errorf("create upload file: %w", err), removeIfPresent(s.sessionPath(id)))
	}
	now := s.Now()
	session := store.UploadSession{ID: id, Owner: owner, Filename: DisplayName(filename), Size: size, PlatformKey: platformKey, CreatedAt: now, ExpiresAt: now.Add(DefaultSessionTTL)}
	if err := s.Store.CreateUploadSession(ctx, session); err != nil {
		return Progress{}, errors.Join(err, removeIfPresent(s.sessionPath(id)))
	}
	return Progress{ID: id, Size: size, PartBytes: s.partBytes(), ExpiresAt: session.ExpiresAt}, nil
}

func (s *Service) Progress(ctx context.Context, id, owner string) (Progress, error) {
	session, err := s.owned(ctx, id, owner)
	if err != nil {
		return Progress{}, err
	}
	return s.progress(session)
}

func (s *Service) Append(ctx context.Context, id, owner string, offset int64, body io.Reader) (Progress, error) {
	session, err := s.owned(ctx, id, owner)
	if err != nil {
		return Progress{}, err
	}
	defer s.locks.lock(id)()
	before, err := s.progress(session)
	if err != nil {
		return Progress{}, err
	}
	if offset != before.Received {
		return before, &OffsetError{Received: before.Received}
	}
	room := min(s.partBytes(), session.Size-before.Received)
	release, err := s.reserve(ctx, room, session.Size-before.Received)
	if err != nil {
		return before, err
	}
	defer release()
	file, err := os.OpenFile(s.sessionPath(id), os.O_WRONLY|os.O_APPEND, sessionFileMode)
	if err != nil {
		return Progress{}, fmt.Errorf("open upload file: %w", err)
	}
	written, copyErr := io.Copy(file, io.LimitReader(body, room+1))
	closeErr := file.Close()
	if written > room {
		if err := os.Truncate(s.sessionPath(id), before.Received); err != nil {
			return Progress{}, fmt.Errorf("discard oversized part: %w", err)
		}
		return before, ErrTooLarge
	}
	if closeErr != nil {
		return Progress{}, fmt.Errorf("store upload part: %w", closeErr)
	}
	after, err := s.progress(session)
	if err != nil {
		return Progress{}, err
	}
	if copyErr != nil {
		return after, fmt.Errorf("receive upload part: %w", copyErr)
	}
	return after, nil
}

func digestOf(path string) (digest string, err error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func (s *Service) Finish(ctx context.Context, id, owner string) (store.Upload, store.UploadSession, error) {
	session, err := s.owned(ctx, id, owner)
	if err != nil {
		return store.Upload{}, store.UploadSession{}, err
	}
	defer s.locks.lock(id)()
	state, err := s.progress(session)
	if err != nil {
		return store.Upload{}, store.UploadSession{}, err
	}
	if state.Received != session.Size {
		return store.Upload{}, session, fmt.Errorf("%w: %d of %d bytes received", ErrIncomplete, state.Received, session.Size)
	}
	digest, err := digestOf(s.sessionPath(id))
	if err != nil {
		return store.Upload{}, session, fmt.Errorf("hash upload: %w", err)
	}
	saved, adoptErr := s.adopt(ctx, s.sessionPath(id), digest, session.Size, owner, session.Filename)
	s.locks.forget(id)
	if err := s.Store.DeleteUploadSession(ctx, id); err != nil {
		return saved, session, errors.Join(adoptErr, err)
	}
	return saved, session, adoptErr
}

func (s *Service) SweepSessions(ctx context.Context) (int, error) {
	expired, err := s.Store.ExpiredUploadSessions(ctx, s.Now())
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, session := range expired {
		if !sessionID.MatchString(session.ID) {
			return removed, fmt.Errorf("upload session %q has an unsafe id", session.ID)
		}
		if err := removeIfPresent(s.sessionPath(session.ID)); err != nil {
			return removed, err
		}
		if err := s.Store.DeleteUploadSession(ctx, session.ID); err != nil {
			return removed, err
		}
		s.locks.forget(session.ID)
		removed++
	}
	return removed, nil
}
