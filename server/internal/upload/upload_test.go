package upload

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"rea-anything/server/internal/filekind"
	"rea-anything/server/internal/store"
)

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func archive(t *testing.T, names ...string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, name := range names {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte("content of " + name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func fakeAPK(t *testing.T) []byte {
	return archive(t, "AndroidManifest.xml", "classes.dex", "res/a.png")
}

func newService(t *testing.T) (*Service, *clock) {
	t.Helper()
	root := t.TempDir()
	db, err := store.Open(context.Background(), filepath.Join(root, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	c := &clock{now: time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)}
	return &Service{Store: db, Dir: filepath.Join(root, "uploads"), MaxBytes: 1 << 20, Accept: filekind.NewSet(filekind.APK), TTL: time.Hour, Now: c.Now}, c
}

func storedFiles(t *testing.T, s *Service) []string {
	t.Helper()
	entries, err := os.ReadDir(s.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestReceiveStoresPrivateFileWithDigest(t *testing.T) {
	s, c := newService(t)
	data := fakeAPK(t)
	got, err := s.Receive(context.Background(), "owner-a", "../../etc/My App.apk", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if got.SHA256 != hex.EncodeToString(sum[:]) || got.Size != int64(len(data)) || got.Kind != string(filekind.APK) || got.Filename != "My App.apk" {
		t.Fatalf("%+v", got)
	}
	if !got.ExpiresAt.Equal(c.now.Add(time.Hour)) || got.Owner != "owner-a" {
		t.Fatalf("%+v", got)
	}
	if filepath.Dir(got.Path) != s.Dir || filepath.Base(got.Path) != got.ID || strings.Contains(got.Path, "My App") {
		t.Fatalf("path %q", got.Path)
	}
	info, err := os.Stat(got.Path)
	if err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("mode %v %v", info, err)
	}
	if dirInfo, err := os.Stat(s.Dir); err != nil || dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode %v %v", dirInfo, err)
	}
	saved, err := s.Store.GetUpload(context.Background(), got.ID)
	if err != nil || saved.SHA256 != got.SHA256 {
		t.Fatalf("%+v %v", saved, err)
	}
}

func TestReceiveRejectsAndLeavesNothingBehind(t *testing.T) {
	cases := map[string]struct {
		data []byte
		want error
	}{
		"empty":           {nil, ErrEmpty},
		"too large":       {bytes.Repeat([]byte("a"), (1<<20)+1), ErrTooLarge},
		"not a zip":       {[]byte("MZ this is an exe"), ErrUnsupportedType},
		"zip without dex": {archive(t, "AndroidManifest.xml"), ErrUnsupportedType},
		"plain zip":       {archive(t, "readme.txt"), ErrUnsupportedType},
		"nested not root": {archive(t, "x/AndroidManifest.xml", "x/classes.dex"), ErrUnsupportedType},
		"truncated zip":   {fakeAPK(t)[:40], ErrUnsupportedType},
	}
	for name, tc := range cases {
		s, _ := newService(t)
		if _, err := s.Receive(context.Background(), "o", "a.apk", bytes.NewReader(tc.data)); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v want %v", name, err, tc.want)
		}
		if left := storedFiles(t, s); len(left) != 0 {
			t.Errorf("%s: left %v", name, left)
		}
	}
}

func TestDisplayName(t *testing.T) {
	cases := map[string]string{
		"a.apk":                  "a.apk",
		`C:\Users\me\app.apk`:    "app.apk",
		"/tmp/x/../y.apk":        "y.apk",
		"na\x00me\n.apk":         "name.apk",
		"":                       "upload",
		"..":                     "upload",
		"dir/":                   "upload",
		strings.Repeat("长", 300): strings.Repeat("长", 200),
	}
	for input, want := range cases {
		if got := DisplayName(input); got != want {
			t.Errorf("%q: got %q want %q", input, got, want)
		}
	}
}

func TestSweepDeletesOnlyExpiredIdleUploads(t *testing.T) {
	s, c := newService(t)
	ctx := context.Background()
	idle, err := s.Receive(ctx, "o", "idle.apk", bytes.NewReader(fakeAPK(t)))
	if err != nil {
		t.Fatal(err)
	}
	busy, err := s.Receive(ctx, "o", "busy.apk", bytes.NewReader(fakeAPK(t)))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Store.CreateJob(ctx, store.Job{ID: "j", UploadID: busy.ID, Owner: "o", CreatedAt: c.now}, nil); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Sweep(ctx); err != nil || n != 0 {
		t.Fatalf("early sweep %d %v", n, err)
	}
	c.now = c.now.Add(2 * time.Hour)
	fresh, err := s.Receive(ctx, "o", "fresh.apk", bytes.NewReader(fakeAPK(t)))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := s.Sweep(ctx); err != nil || n != 1 {
		t.Fatalf("sweep %d %v", n, err)
	}
	if _, err := os.Stat(idle.Path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expired file still present: %v", err)
	}
	for _, kept := range []store.Upload{busy, fresh} {
		if _, err := os.Stat(kept.Path); err != nil {
			t.Errorf("%s removed: %v", kept.Filename, err)
		}
	}
	record, err := s.Store.GetUpload(ctx, idle.ID)
	if err != nil || record.DeletedAt == nil {
		t.Fatalf("%+v %v", record, err)
	}
	if n, err := s.Sweep(ctx); err != nil || n != 0 {
		t.Fatalf("repeat sweep %d %v", n, err)
	}
}

func TestSweepToleratesMissingFileAndRefusesForeignPaths(t *testing.T) {
	s, c := newService(t)
	ctx := context.Background()
	gone, err := s.Receive(ctx, "o", "gone.apk", bytes.NewReader(fakeAPK(t)))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(gone.Path); err != nil {
		t.Fatal(err)
	}
	c.now = c.now.Add(2 * time.Hour)
	if n, err := s.Sweep(ctx); err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
	outside := filepath.Join(t.TempDir(), "precious")
	if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	foreign := store.Upload{ID: "foreign", Owner: "o", SHA256: "s", Filename: "f", Kind: string(filekind.APK), Size: 1, Path: outside, CreatedAt: c.now.Add(-3 * time.Hour), ExpiresAt: c.now.Add(-time.Hour)}
	if err := s.Store.CreateUpload(ctx, foreign); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Sweep(ctx); err == nil {
		t.Fatal("sweep deleted a path outside the upload directory")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("foreign file removed: %v", err)
	}
}

func TestRejectionSaysWhetherTheTypeWasRecognized(t *testing.T) {
	elf := append([]byte("\x7fELF\x02\x01\x01"), make([]byte, 64)...)
	cases := map[string]struct {
		data []byte
		kind filekind.Kind
	}{
		"unknown bytes":      {[]byte("just some text"), ""},
		"recognized elf":     {elf, filekind.ELF},
		"recognized archive": {archive(t, "readme.txt"), filekind.ZIP},
	}
	for name, tc := range cases {
		s, _ := newService(t)
		_, err := s.Receive(context.Background(), "o", "a.apk", bytes.NewReader(tc.data))
		var rejected *UnsupportedError
		if !errors.As(err, &rejected) || rejected.Kind != tc.kind || !errors.Is(err, ErrUnsupportedType) {
			t.Errorf("%s: %v", name, err)
		}
		if left := storedFiles(t, s); len(left) != 0 {
			t.Errorf("%s: left %v", name, left)
		}
	}
	s, _ := newService(t)
	s.Accept = filekind.NewSet(filekind.APK, filekind.ELF)
	got, err := s.Receive(context.Background(), "o", "tool.apk", bytes.NewReader(elf))
	if err != nil || got.Kind != string(filekind.ELF) {
		t.Fatalf("an accepted kind is stored under what it is, not what it is named: %+v %v", got, err)
	}
}

type endless struct {
	left int64
}

func (e *endless) Read(p []byte) (int, error) {
	if e.left == 0 {
		return 0, io.EOF
	}
	n := int64(len(p))
	if n > e.left {
		n = e.left
	}
	clear(p[:n])
	e.left -= n
	return int(n), nil
}

func TestStorageWatermarkRefusesBeforeAnythingIsWritten(t *testing.T) {
	s, _ := newService(t)
	s.MaxBytes, s.MinFreeBytes = 1<<20, 10<<20
	free := int64(0)
	s.FreeBytes = func(dir string) (int64, error) {
		if dir != s.Dir {
			t.Errorf("measured %q, uploads go to %q", dir, s.Dir)
		}
		return free, nil
	}
	for name, tc := range map[string]struct {
		free int64
		full bool
	}{
		"exactly enough":   {11 << 20, false},
		"one byte short":   {11<<20 - 1, true},
		"nothing free":     {0, true},
		"plenty":           {1 << 40, false},
		"less than a file": {1 << 19, true},
	} {
		free = tc.free
		_, err := s.Receive(context.Background(), "o", "a.apk", bytes.NewReader(fakeAPK(t)))
		if errors.Is(err, ErrStorageFull) != tc.full || (!tc.full && err != nil) {
			t.Errorf("%s: %v", name, err)
		}
	}
	entries, err := os.ReadDir(s.Dir)
	if err != nil || len(entries) != 2 {
		t.Fatalf("only the two accepted uploads may be on disk: %d %v", len(entries), err)
	}
	s.FreeBytes = func(string) (int64, error) { return 0, errors.New("statfs broke") }
	if _, err := s.Receive(context.Background(), "o", "a.apk", bytes.NewReader(fakeAPK(t))); err == nil || errors.Is(err, ErrStorageFull) {
		t.Fatalf("an unreadable disk must refuse the upload as a server fault: %v", err)
	}
	s.MinFreeBytes = 0
	if _, err := s.Receive(context.Background(), "o", "a.apk", bytes.NewReader(fakeAPK(t))); err != nil {
		t.Fatalf("a watermark of zero turns the check off: %v", err)
	}
}

func TestFreeSpaceIsReadFromTheRealDisk(t *testing.T) {
	free, err := FreeBytesOnDisk(t.TempDir())
	if err != nil || free <= 0 {
		t.Fatalf("%d %v", free, err)
	}
	if _, err := FreeBytesOnDisk(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("a directory that does not exist has no free space to report")
	}
}

func TestLargeUploadIsStreamedToDiskNotHeldInMemory(t *testing.T) {
	s, _ := newService(t)
	const size = 256 << 20
	s.MaxBytes = size
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	_, err := s.Receive(context.Background(), "o", "big.bin", &endless{left: size})
	runtime.ReadMemStats(&after)
	if !errors.Is(err, ErrUnsupportedType) {
		t.Fatalf("256 MB of zeros is received in full and then declined by type: %v", err)
	}
	if grown := int64(after.TotalAlloc - before.TotalAlloc); grown > 16<<20 {
		t.Fatalf("receiving %d bytes allocated %d", int64(size), grown)
	}
	if entries, err := os.ReadDir(s.Dir); err != nil || len(entries) != 0 {
		t.Fatalf("a declined upload was left on disk: %d %v", len(entries), err)
	}
}
