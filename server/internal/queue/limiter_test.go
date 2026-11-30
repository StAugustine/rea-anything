package queue

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"rea-anything/server/internal/store"
)

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func newLimiter(t *testing.T, limits Limits) (*Limiter, *clock) {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	c := &clock{now: time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)}
	return &Limiter{Store: db, Limits: limits, Now: c.Now}, c
}

var jobSerial int

func addJob(t *testing.T, l *Limiter, owner string) {
	t.Helper()
	ctx := context.Background()
	jobSerial++
	id := fmt.Sprintf("j%d", jobSerial)
	upload := store.Upload{ID: "u-" + id, Owner: owner, SHA256: "s", Filename: "f", Kind: "apk", Size: 1, Path: "p", CreatedAt: l.Now(), ExpiresAt: l.Now().Add(time.Hour)}
	if err := l.Store.CreateUpload(ctx, upload); err != nil {
		t.Fatal(err)
	}
	if err := l.Store.CreateJob(ctx, store.Job{ID: id, UploadID: upload.ID, Owner: owner, CreatedAt: l.Now().Add(time.Duration(jobSerial) * time.Millisecond)}, nil); err != nil {
		t.Fatal(err)
	}
}

func finish(t *testing.T, l *Limiter) {
	t.Helper()
	ctx := context.Background()
	job, err := l.Store.ClaimNextJob(ctx, l.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Store.FinishJob(ctx, job.ID, store.Result{Status: store.StatusCompleted}, l.Now()); err != nil {
		t.Fatal(err)
	}
}

func limited(err error) bool {
	var target *LimitedError
	return errors.As(err, &target) && target.RetryAfter > 0
}

func TestOwnerMayHaveOneActivePlatformJob(t *testing.T) {
	l, _ := newLimiter(t, Limits{MaxQueued: 50, OwnerActive: 1, OwnerDaily: 10, IPHourly: 100, IPPlatformDaily: 500})
	ctx := context.Background()
	req := Request{Owner: "alice", ClientIP: "203.0.113.5", PlatformKey: true}
	if err := l.Check(ctx, req); err != nil {
		t.Fatal(err)
	}
	addJob(t, l, "alice")
	if err := l.Check(ctx, req); !limited(err) {
		t.Fatalf("second active job allowed: %v", err)
	}
	if err := l.Check(ctx, Request{Owner: "bob", ClientIP: "203.0.113.6", PlatformKey: true}); err != nil {
		t.Fatalf("other owner blocked: %v", err)
	}
	if err := l.Check(ctx, Request{Owner: "alice", ClientIP: "203.0.113.5", PlatformKey: false}); err != nil {
		t.Fatalf("own-key job blocked by platform quota: %v", err)
	}
	finish(t, l)
	if err := l.Check(ctx, req); err != nil {
		t.Fatalf("blocked after completion: %v", err)
	}
}

func TestOwnerDailyQuotaResetsAfterWindow(t *testing.T) {
	l, c := newLimiter(t, Limits{MaxQueued: 50, OwnerActive: 5, OwnerDaily: 2, IPHourly: 100, IPPlatformDaily: 500})
	ctx := context.Background()
	req := Request{Owner: "alice", ClientIP: "203.0.113.5", PlatformKey: true}
	for range 2 {
		if err := l.Check(ctx, req); err != nil {
			t.Fatal(err)
		}
		if err := l.Record(ctx, req); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.Check(ctx, req); !limited(err) {
		t.Fatalf("third free analysis allowed: %v", err)
	}
	if err := l.Check(ctx, Request{Owner: "alice", ClientIP: "203.0.113.5"}); err != nil {
		t.Fatalf("own-key job blocked by daily quota: %v", err)
	}
	c.now = c.now.Add(25 * time.Hour)
	if err := l.Check(ctx, req); err != nil {
		t.Fatalf("quota did not reset: %v", err)
	}
}

func TestIPLimitAppliesToEveryUploadAcrossOwners(t *testing.T) {
	l, c := newLimiter(t, Limits{MaxQueued: 50, OwnerActive: 5, OwnerDaily: 50, IPHourly: 3, IPPlatformDaily: 500})
	ctx := context.Background()
	for i := range 3 {
		req := Request{Owner: fmt.Sprintf("fresh-%d", i), ClientIP: "198.51.100.7", PlatformKey: i%2 == 0}
		if err := l.Check(ctx, req); err != nil {
			t.Fatal(err)
		}
		if err := l.Record(ctx, req); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.Check(ctx, Request{Owner: "fresh-9", ClientIP: "198.51.100.7"}); !limited(err) {
		t.Fatalf("fourth upload from one address allowed: %v", err)
	}
	if err := l.Check(ctx, Request{Owner: "fresh-9", ClientIP: "198.51.100.8", PlatformKey: true}); err != nil {
		t.Fatalf("other address blocked: %v", err)
	}
	c.now = c.now.Add(61 * time.Minute)
	if err := l.Check(ctx, Request{Owner: "fresh-9", ClientIP: "198.51.100.7"}); err != nil {
		t.Fatalf("address limit did not reset: %v", err)
	}
}

func TestAddressDailyQuotaCoversEveryOwner(t *testing.T) {
	l, c := newLimiter(t, Limits{MaxQueued: 50, OwnerActive: 5, OwnerDaily: 50, IPHourly: 100, IPPlatformDaily: 2})
	ctx := context.Background()
	for i := range 2 {
		req := Request{Owner: fmt.Sprintf("rotated-%d", i), ClientIP: "198.51.100.9", PlatformKey: true}
		if err := l.Check(ctx, req); err != nil {
			t.Fatal(err)
		}
		if err := l.Record(ctx, req); err != nil {
			t.Fatal(err)
		}
	}
	for _, owner := range []string{"rotated-9", ""} {
		if err := l.Check(ctx, Request{Owner: owner, ClientIP: "198.51.100.9", PlatformKey: true}); !limited(err) {
			t.Fatalf("free analysis allowed for owner %q past the address quota: %v", owner, err)
		}
	}
	if err := l.Check(ctx, Request{Owner: "rotated-9", ClientIP: "198.51.100.9"}); err != nil {
		t.Fatalf("own-key job blocked by the address quota: %v", err)
	}
	if err := l.Check(ctx, Request{Owner: "rotated-9", ClientIP: "198.51.100.10", PlatformKey: true}); err != nil {
		t.Fatalf("other address blocked: %v", err)
	}
	c.now = c.now.Add(25 * time.Hour)
	if err := l.Check(ctx, Request{Owner: "rotated-9", ClientIP: "198.51.100.9", PlatformKey: true}); err != nil {
		t.Fatalf("address quota did not reset: %v", err)
	}
}

func TestQueueCap(t *testing.T) {
	l, _ := newLimiter(t, Limits{MaxQueued: 2, OwnerActive: 5, OwnerDaily: 50, IPHourly: 100, IPPlatformDaily: 500})
	ctx := context.Background()
	addJob(t, l, "a")
	addJob(t, l, "b")
	if err := l.Check(ctx, Request{Owner: "c", ClientIP: "203.0.113.9"}); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("got %v", err)
	}
	finish(t, l)
	if err := l.Check(ctx, Request{Owner: "c", ClientIP: "203.0.113.9"}); err != nil {
		t.Fatalf("still full: %v", err)
	}
}

func TestRecordedSubjectsDoNotContainTheAddress(t *testing.T) {
	if subject := ipSubject("203.0.113.5"); len(subject) != 3+64 || subject == "ip:203.0.113.5" {
		t.Fatalf("subject %q", subject)
	}
}

func TestUploadsInFlightCountAgainstTheLimits(t *testing.T) {
	l, _ := newLimiter(t, Limits{MaxQueued: 50, OwnerActive: 1, OwnerDaily: 10, IPHourly: 2, IPPlatformDaily: 500})
	ctx := context.Background()
	anonymous := Request{ClientIP: "203.0.113.5", PlatformKey: true}
	first, err := l.Admit(ctx, anonymous)
	if err != nil {
		t.Fatal(err)
	}
	second, err := l.Admit(ctx, anonymous)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Admit(ctx, anonymous); !limited(err) {
		t.Fatalf("a third upload in flight from one address: %v", err)
	}
	first.Release()
	first.Release()
	third, err := l.Admit(ctx, anonymous)
	if err != nil {
		t.Fatalf("a released slot is free again, once: %v", err)
	}
	if _, err := l.Admit(ctx, anonymous); !limited(err) {
		t.Fatalf("a double release freed two slots: %v", err)
	}
	second.Release()
	third.Release()

	owned := Request{Owner: "alice", ClientIP: "203.0.113.9", PlatformKey: true}
	pass, err := l.Admit(ctx, owned)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Admit(ctx, Request{Owner: "alice", ClientIP: "198.51.100.1", PlatformKey: true}); !limited(err) {
		t.Fatalf("an owner's upload in flight is an active analysis: %v", err)
	}
	if _, err := l.AdmitActive(ctx, "alice"); !limited(err) {
		t.Fatalf("finishing a session while another upload is in flight: %v", err)
	}
	pass.Release()
	if _, err := l.AdmitActive(ctx, "alice"); err != nil {
		t.Fatal(err)
	}
}

func TestLinkFetchIsCountedTheMomentItIsAdmitted(t *testing.T) {
	l, _ := newLimiter(t, Limits{MaxQueued: 50, OwnerActive: 50, OwnerDaily: 50, IPHourly: 1, IPPlatformDaily: 500})
	ctx := context.Background()
	link := Request{ClientIP: "203.0.113.5", IPCounted: true}
	pass, err := l.Admit(ctx, link)
	if err != nil {
		t.Fatal(err)
	}
	pass.Release()
	if _, err := l.Admit(ctx, link); !limited(err) {
		t.Fatalf("a failed fetch still spends its attempt: %v", err)
	}
}
