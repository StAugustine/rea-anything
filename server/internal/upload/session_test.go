package upload

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"rea-anything/server/internal/filekind"
)

type cutShort struct {
	data []byte
}

func (c *cutShort) Read(p []byte) (int, error) {
	if len(c.data) == 0 {
		return 0, errors.New("connection reset")
	}
	n := copy(p, c.data)
	c.data = c.data[n:]
	return n, nil
}

func partsDir(t *testing.T, s *Service) []string {
	t.Helper()
	entries, err := os.ReadDir(s.Dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestUploadInPartsSurvivesAnInterruptionAndEndsAsAnOrdinaryUpload(t *testing.T) {
	s, _ := newService(t)
	s.PartBytes = 100
	data := fakeAPK(t)
	ctx := context.Background()
	begun, err := s.Begin(ctx, "owner-a", "../big app.apk", int64(len(data)), true)
	if err != nil || begun.Received != 0 || begun.PartBytes != 100 || begun.Size != int64(len(data)) {
		t.Fatalf("%+v %v", begun, err)
	}
	state, err := s.Append(ctx, begun.ID, "owner-a", 0, bytes.NewReader(data[:100]))
	if err != nil || state.Received != 100 {
		t.Fatalf("%+v %v", state, err)
	}
	state, err = s.Append(ctx, begun.ID, "owner-a", 100, &cutShort{data: data[100:140]})
	if err == nil || state.Received != 140 {
		t.Fatalf("a part cut off mid-way keeps what arrived: %+v %v", state, err)
	}
	resumed, err := s.Progress(ctx, begun.ID, "owner-a")
	if err != nil || resumed.Received != 140 {
		t.Fatalf("%+v %v", resumed, err)
	}
	var wrong *OffsetError
	if state, err := s.Append(ctx, begun.ID, "owner-a", 100, bytes.NewReader(data[100:200])); !errors.As(err, &wrong) || wrong.Received != 140 || state.Received != 140 {
		t.Fatalf("resending from the old offset must be refused with the real one: %+v %v", state, err)
	}
	if _, _, err := s.Finish(ctx, begun.ID, "owner-a"); !errors.Is(err, ErrIncomplete) {
		t.Fatalf("finishing early: %v", err)
	}
	for offset := 140; offset < len(data); offset += 100 {
		end := min(offset+100, len(data))
		if state, err = s.Append(ctx, begun.ID, "owner-a", int64(offset), bytes.NewReader(data[offset:end])); err != nil {
			t.Fatal(err)
		}
	}
	saved, session, err := s.Finish(ctx, begun.ID, "owner-a")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if saved.SHA256 != hex.EncodeToString(sum[:]) || saved.Size != int64(len(data)) || saved.Kind != string(filekind.APK) || saved.Filename != "big app.apk" || !session.PlatformKey {
		t.Fatalf("%+v %+v", saved, session)
	}
	stored, err := os.ReadFile(saved.Path)
	if err != nil || !bytes.Equal(stored, data) {
		t.Fatalf("the assembled file differs from what was sent: %v", err)
	}
	if names := partsDir(t, s); len(names) != 1 || strings.HasPrefix(names[0], sessionPrefix) {
		t.Fatalf("only the finished upload may remain: %v", names)
	}
	if _, err := s.Progress(ctx, begun.ID, "owner-a"); !errors.Is(err, ErrNoSession) {
		t.Fatalf("a finished session is gone: %v", err)
	}
}

func TestSessionsAreBoundedOwnedAndExpire(t *testing.T) {
	s, c := newService(t)
	s.PartBytes = 64
	ctx := context.Background()
	if _, err := s.Begin(ctx, "o", "a.apk", 0, true); !errors.Is(err, ErrEmpty) {
		t.Fatalf("%v", err)
	}
	if _, err := s.Begin(ctx, "o", "a.apk", s.MaxBytes+1, true); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("%v", err)
	}
	s.MinFreeBytes, s.FreeBytes = 1<<20, func(string) (int64, error) { return 1<<20 + 499, nil }
	if _, err := s.Begin(ctx, "o", "a.apk", 500, true); !errors.Is(err, ErrStorageFull) {
		t.Fatalf("the declared size is what must fit: %v", err)
	}
	first, err := s.Begin(ctx, "o", "a.apk", 499, true)
	if err != nil {
		t.Fatal(err)
	}
	s.MinFreeBytes = 0
	if _, err := s.Begin(ctx, "o", "b.apk", 200, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Begin(ctx, "o", "c.apk", 200, true); !errors.Is(err, ErrTooManySessions) {
		t.Fatalf("a third unfinished upload for one owner: %v", err)
	}
	if _, err := s.Begin(ctx, "someone-else", "c.apk", 200, true); err != nil {
		t.Fatalf("another owner is not affected: %v", err)
	}
	for name, attempt := range map[string]func() error{
		"another owner appends": func() error { _, err := s.Append(ctx, first.ID, "intruder", 0, strings.NewReader("x")); return err },
		"another owner reads":   func() error { _, err := s.Progress(ctx, first.ID, "intruder"); return err },
		"another owner ends":    func() error { _, _, err := s.Finish(ctx, first.ID, "intruder"); return err },
		"no owner":              func() error { _, err := s.Progress(ctx, first.ID, ""); return err },
		"id that is a path":     func() error { _, err := s.Progress(ctx, "../../etc/passwd", "o"); return err },
		"unknown id":            func() error { _, err := s.Progress(ctx, strings.Repeat("0", 32), "o"); return err },
	} {
		if err := attempt(); !errors.Is(err, ErrNoSession) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if state, err := s.Append(ctx, first.ID, "o", 0, strings.NewReader(strings.Repeat("x", 65))); !errors.Is(err, ErrTooLarge) || state.Received != 0 {
		t.Fatalf("a part larger than allowed leaves nothing behind: %+v %v", state, err)
	}
	if _, err := s.Append(ctx, first.ID, "o", 0, strings.NewReader(strings.Repeat("x", 64))); err != nil {
		t.Fatal(err)
	}
	short, err := s.Begin(ctx, "third", "d.apk", 10, true)
	if err != nil {
		t.Fatal(err)
	}
	if state, err := s.Append(ctx, short.ID, "third", 0, strings.NewReader("12345678901")); !errors.Is(err, ErrTooLarge) || state.Received != 0 {
		t.Fatalf("more bytes than the declared size: %+v %v", state, err)
	}
	if _, err := s.Append(ctx, short.ID, "third", 0, strings.NewReader("1234567890")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Finish(ctx, short.ID, "third"); !errors.Is(err, ErrUnsupportedType) {
		t.Fatalf("a finished upload of an unknown type is declined like any other: %v", err)
	}
	c.now = c.now.Add(DefaultSessionTTL + time.Second)
	if _, err := s.Append(ctx, first.ID, "o", 64, strings.NewReader("x")); !errors.Is(err, ErrNoSession) {
		t.Fatalf("an expired session cannot be continued: %v", err)
	}
	removed, err := s.SweepSessions(ctx)
	if err != nil || removed != 3 {
		t.Fatalf("%d %v", removed, err)
	}
	if names := partsDir(t, s); len(names) != 0 {
		t.Fatalf("expired parts left on disk: %v", names)
	}
	if _, err := s.Begin(ctx, "o", "again.apk", 200, true); err != nil {
		t.Fatalf("expired sessions no longer count against the owner: %v", err)
	}
}

func TestTwoWritersToOneSessionCannotInterleave(t *testing.T) {
	s, _ := newService(t)
	s.PartBytes = 1 << 20
	ctx := context.Background()
	begun, err := s.Begin(ctx, "o", "a.apk", 200_000, true)
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for _, fill := range []string{"a", "b"} {
		go func() {
			_, err := s.Append(ctx, begun.ID, "o", 0, io.LimitReader(strings.NewReader(strings.Repeat(fill, 100_000)), 100_000))
			results <- err
		}()
	}
	first, second := <-results, <-results
	var wrong *OffsetError
	if (first == nil) == (second == nil) || (!errors.As(first, &wrong) && !errors.As(second, &wrong)) {
		t.Fatalf("exactly one writer wins and the other is told the offset: %v / %v", first, second)
	}
	state, err := s.Progress(ctx, begun.ID, "o")
	if err != nil || state.Received != 100_000 {
		t.Fatalf("%+v %v", state, err)
	}
	stored, err := os.ReadFile(s.sessionPath(begun.ID))
	if err != nil || (bytes.Count(stored, []byte("a")) != 100_000 && bytes.Count(stored, []byte("b")) != 100_000) {
		t.Fatalf("the two parts were mixed: %v", err)
	}
}
