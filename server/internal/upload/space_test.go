package upload

import (
	"bytes"
	"context"
	"errors"
	"io"
	"runtime"
	"sync"
	"testing"
)

func TestOpenSessionsKeepTheirPromisedBytesOutOfOtherUploads(t *testing.T) {
	s, _ := newService(t)
	ctx := context.Background()
	s.MinFreeBytes = 1000
	s.FreeBytes = func(string) (int64, error) { return 1000 + 700, nil }
	if _, err := s.Begin(ctx, "a", "a.apk", 400, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Begin(ctx, "b", "b.apk", 400, true); !errors.Is(err, ErrStorageFull) {
		t.Fatalf("each session fits alone but not both together: %v", err)
	}
	if _, err := s.Begin(ctx, "b", "b.apk", 300, true); err != nil {
		t.Fatalf("what is left after the first promise still fits: %v", err)
	}
	if _, err := s.Receive(ctx, "c", "c.apk", bytes.NewReader(fakeAPK(t))); !errors.Is(err, ErrStorageFull) {
		t.Fatalf("a direct upload must not take bytes promised to sessions: %v", err)
	}
}

func TestAPartCountsItsOwnPromiseButStopsWhenTheDiskShrinks(t *testing.T) {
	s, _ := newService(t)
	ctx := context.Background()
	s.PartBytes = 100
	s.MinFreeBytes = 1000
	free := int64(1000 + 300)
	s.FreeBytes = func(string) (int64, error) { return free, nil }
	begun, err := s.Begin(ctx, "a", "a.apk", 300, true)
	if err != nil {
		t.Fatal(err)
	}
	after, err := s.Append(ctx, begun.ID, "a", 0, bytes.NewReader(bytes.Repeat([]byte{1}, 100)))
	if err != nil || after.Received != 100 {
		t.Fatalf("the session's own promise pays for its parts: %+v %v", after, err)
	}
	free = 1000 + 50
	if _, err := s.Append(ctx, begun.ID, "a", 100, bytes.NewReader(bytes.Repeat([]byte{1}, 100))); !errors.Is(err, ErrStorageFull) {
		t.Fatalf("something else filled the disk; the part must wait: %v", err)
	}
	if state, err := s.Progress(ctx, begun.ID, "a"); err != nil || state.Received != 100 {
		t.Fatalf("a refused part writes nothing: %+v %v", state, err)
	}
}

func TestConcurrentDirectUploadsCannotEachClaimTheSameRoom(t *testing.T) {
	s, _ := newService(t)
	s.MaxBytes = 1 << 20
	s.MinFreeBytes = 1 << 20
	s.FreeBytes = func(string) (int64, error) { return 1<<20 + 3<<20/2, nil }
	block := make(chan struct{})
	var wait sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, err := s.Receive(context.Background(), "o", "a.apk", &held{data: fakeAPK(t), gate: block})
			results <- err
		}()
	}
	refused := <-results
	close(block)
	wait.Wait()
	close(results)
	if !errors.Is(refused, ErrStorageFull) {
		t.Fatalf("the second upload must be refused while the first holds its room: %v", refused)
	}
	if err := <-results; err != nil {
		t.Fatalf("the first upload completes: %v", err)
	}
	if s.space.held != 0 {
		t.Fatalf("every reservation is given back, %d still held", s.space.held)
	}
}

type held struct {
	data []byte
	gate chan struct{}
}

func (h *held) Read(p []byte) (int, error) {
	<-h.gate
	if len(h.data) == 0 {
		return 0, io.EOF
	}
	n := copy(p, h.data)
	h.data = h.data[n:]
	return n, nil
}

func TestDirectUploadReservesRoomAsBytesArrive(t *testing.T) {
	s, _ := newService(t)
	s.MaxBytes = 3 * reserveStep
	s.MinFreeBytes = 1 << 20
	s.FreeBytes = func(string) (int64, error) { return 1<<20 + 2*reserveStep, nil }
	first := &held{data: fakeAPK(t), gate: make(chan struct{})}
	done := make(chan error, 1)
	go func() {
		_, err := s.Receive(context.Background(), "o", "a.apk", first)
		done <- err
	}()
	for heldNow(s) != reserveStep {
		runtime.Gosched()
	}
	if _, err := s.Receive(context.Background(), "p", "b.apk", bytes.NewReader(fakeAPK(t))); err != nil {
		t.Fatalf("a stalled upload holds one step, not the whole limit: %v", err)
	}
	close(first.gate)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if s.space.held != 0 {
		t.Fatalf("every step is given back, %d still held", s.space.held)
	}
}

func TestOversizedUploadIsTooLargeEvenWhenTheDiskIsTight(t *testing.T) {
	s, _ := newService(t)
	s.MaxBytes = 1000
	s.MinFreeBytes = 1 << 20
	s.FreeBytes = func(string) (int64, error) { return 1<<20 + 1000, nil }
	if _, err := s.Receive(context.Background(), "o", "a.apk", bytes.NewReader(make([]byte, 5000))); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("%v", err)
	}
}

func heldNow(s *Service) int64 {
	s.space.mu.Lock()
	defer s.space.mu.Unlock()
	return s.space.held
}
