package upload

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func age(t *testing.T, path string, by time.Duration) {
	t.Helper()
	old := time.Now().Add(-by)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
}

func plant(t *testing.T, s *Service, name string, by time.Duration) {
	t.Helper()
	path := filepath.Join(s.Dir, name)
	if err := os.WriteFile(path, []byte("left behind"), 0o600); err != nil {
		t.Fatal(err)
	}
	age(t, path, by)
}

func TestStraysLeftByACrashAreRemovedOnceTheyAreOld(t *testing.T) {
	s, c := newService(t)
	c.now = time.Now()
	ctx := context.Background()
	kept, err := s.Receive(ctx, "o", "a.apk", bytes.NewReader(fakeAPK(t)))
	if err != nil {
		t.Fatal(err)
	}
	age(t, kept.Path, 2*StrayAge)
	session, err := s.Begin(ctx, "o", "b.apk", 10, true)
	if err != nil {
		t.Fatal(err)
	}
	age(t, s.sessionPath(session.ID), 2*StrayAge)
	gone, err := s.Receive(ctx, "o", "c.apk", bytes.NewReader(fakeAPK(t)))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Store.MarkUploadDeleted(ctx, gone.ID, c.now); err != nil {
		t.Fatal(err)
	}
	age(t, gone.Path, 2*StrayAge)

	orphanID := "0123456789abcdef0123456789abcdef"
	plant(t, s, "incoming-123", 2*StrayAge)
	plant(t, s, "incoming-456", StrayAge/2)
	plant(t, s, sessionPrefix+orphanID, 2*StrayAge)
	plant(t, s, orphanID, 2*StrayAge)
	plant(t, s, "notes.txt", 2*StrayAge)

	removed, err := s.SweepStrays(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"incoming-456", "notes.txt", filepath.Base(kept.Path), sessionPrefix + session.ID}
	slices.Sort(want)
	got := storedFiles(t, s)
	slices.Sort(got)
	if removed != 4 || !slices.Equal(got, want) {
		t.Fatalf("removed %d, left %v, want %v", removed, got, want)
	}
}

func TestSweepingStraysWithoutAnUploadDirectoryIsQuiet(t *testing.T) {
	s, _ := newService(t)
	if removed, err := s.SweepStrays(context.Background()); err != nil || removed != 0 {
		t.Fatalf("%d %v", removed, err)
	}
}
