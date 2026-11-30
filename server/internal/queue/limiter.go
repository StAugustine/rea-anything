package queue

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"rea-anything/server/internal/store"
)

const (
	ownerWindow = 24 * time.Hour
	ipWindow    = time.Hour
	retryActive = time.Minute
)

var ErrQueueFull = errors.New("the analysis queue is full")

type LimitedError struct {
	Reason     string
	RetryAfter time.Duration
}

func (e *LimitedError) Error() string { return e.Reason }

type Limits struct {
	MaxQueued       int
	OwnerActive     int
	OwnerDaily      int
	IPHourly        int
	IPPlatformDaily int
}

type Limiter struct {
	Store  *store.Store
	Limits Limits
	Now    func() time.Time
}

type Request struct {
	Owner       string
	ClientIP    string
	PlatformKey bool
	IPCounted   bool
}

func DefaultLimits() Limits {
	return Limits{MaxQueued: 50, OwnerActive: 1, OwnerDaily: 3, IPHourly: 10, IPPlatformDaily: 5}
}

func ipSubject(ip string) string {
	sum := sha256.Sum256([]byte(ip))
	return "ip:" + hex.EncodeToString(sum[:])
}

func ipPlatformSubject(ip string) string {
	sum := sha256.Sum256([]byte(ip))
	return "ip-platform:" + hex.EncodeToString(sum[:])
}

func ownerSubject(owner string) string {
	return "owner:" + owner
}

func (l *Limiter) Check(ctx context.Context, req Request) error {
	now := l.Now()
	queued, err := l.Store.QueuedJobs(ctx)
	if err != nil {
		return err
	}
	if queued >= l.Limits.MaxQueued {
		return ErrQueueFull
	}
	fromIP, err := l.Store.EventsSince(ctx, ipSubject(req.ClientIP), now.Add(-ipWindow))
	if err != nil {
		return err
	}
	if fromIP >= l.Limits.IPHourly {
		return &LimitedError{Reason: "too many uploads from this network", RetryAfter: ipWindow}
	}
	if !req.PlatformKey {
		return nil
	}
	platformFromIP, err := l.Store.EventsSince(ctx, ipPlatformSubject(req.ClientIP), now.Add(-ownerWindow))
	if err != nil {
		return err
	}
	if platformFromIP >= l.Limits.IPPlatformDaily {
		return &LimitedError{Reason: "daily limit for free analyses from this address reached", RetryAfter: ownerWindow}
	}
	if req.Owner == "" {
		return nil
	}
	active, err := l.Store.ActiveJobs(ctx, req.Owner)
	if err != nil {
		return err
	}
	if active >= l.Limits.OwnerActive {
		return &LimitedError{Reason: "an analysis is already queued or running", RetryAfter: retryActive}
	}
	daily, err := l.Store.EventsSince(ctx, ownerSubject(req.Owner), now.Add(-ownerWindow))
	if err != nil {
		return err
	}
	if daily >= l.Limits.OwnerDaily {
		return &LimitedError{Reason: "daily limit for free analyses reached", RetryAfter: ownerWindow}
	}
	return nil
}

func (l *Limiter) RecordAttempt(ctx context.Context, clientIP string) error {
	return l.Store.RecordEvent(ctx, ipSubject(clientIP), l.Now())
}

func (l *Limiter) Record(ctx context.Context, req Request) error {
	now := l.Now()
	if !req.IPCounted {
		if err := l.Store.RecordEvent(ctx, ipSubject(req.ClientIP), now); err != nil {
			return err
		}
	}
	if req.PlatformKey {
		if err := l.Store.RecordEvent(ctx, ipPlatformSubject(req.ClientIP), now); err != nil {
			return err
		}
		if err := l.Store.RecordEvent(ctx, ownerSubject(req.Owner), now); err != nil {
			return err
		}
	}
	return l.Store.PruneEvents(ctx, now.Add(-ownerWindow))
}
