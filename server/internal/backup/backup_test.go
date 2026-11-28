package backup

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"rea-anything/server/internal/store"
)

func testKey(fill byte) []byte {
	return bytes.Repeat([]byte{fill}, KeyBytes)
}

func TestEncryptionRoundTripsAtEveryChunkBoundary(t *testing.T) {
	for _, size := range []int{0, 1, chunkBytes - 1, chunkBytes, chunkBytes + 1, 3*chunkBytes + 17} {
		plain := make([]byte, size)
		if _, err := rand.Read(plain); err != nil {
			t.Fatal(err)
		}
		var sealed, opened bytes.Buffer
		if err := Encrypt(testKey(1), bytes.NewReader(plain), &sealed); err != nil {
			t.Fatal(err)
		}
		if size > 64 && bytes.Contains(sealed.Bytes(), plain[:64]) {
			t.Fatalf("%d bytes: plaintext is visible in the backup", size)
		}
		if err := Decrypt(testKey(1), bytes.NewReader(sealed.Bytes()), &opened); err != nil || !bytes.Equal(opened.Bytes(), plain) {
			t.Fatalf("%d bytes: %v", size, err)
		}
	}
}

func TestDamagedTruncatedReorderedOrForeignBackupsAreRefused(t *testing.T) {
	plain := bytes.Repeat([]byte("database page "), 3*chunkBytes/14)
	var sealed bytes.Buffer
	if err := Encrypt(testKey(1), bytes.NewReader(plain), &sealed); err != nil {
		t.Fatal(err)
	}
	good := sealed.Bytes()
	header := len(magic) + noncePrefix
	firstChunk := 4 + chunkBytes + 16
	flipped := bytes.Clone(good)
	flipped[header+100] ^= 1
	swapped := bytes.Clone(good)
	copy(swapped[header:], good[header+firstChunk:header+2*firstChunk])
	copy(swapped[header+firstChunk:], good[header:header+firstChunk])
	cases := map[string]struct {
		data []byte
		key  []byte
		want error
	}{
		"wrong key":             {good, testKey(2), ErrCorrupt},
		"one bit flipped":       {flipped, testKey(1), ErrCorrupt},
		"last chunk cut off":    {good[:header+2*firstChunk], testKey(1), ErrCorrupt},
		"cut inside a chunk":    {good[:len(good)-5], testKey(1), ErrCorrupt},
		"chunks swapped":        {swapped, testKey(1), ErrCorrupt},
		"data after the end":    {append(bytes.Clone(good), 0), testKey(1), ErrCorrupt},
		"absurd chunk length":   {append(bytes.Clone(good[:header]), 0xff, 0xff, 0xff, 0xff), testKey(1), ErrCorrupt},
		"not a backup":          {[]byte("SQLite format 3\x00 and so on, long enough to read a header from"), testKey(1), ErrNotBackup},
		"empty":                 {nil, testKey(1), ErrNotBackup},
		"key of the wrong size": {good, []byte("short"), ErrKey},
	}
	for name, tc := range cases {
		var out bytes.Buffer
		if err := Decrypt(tc.key, bytes.NewReader(tc.data), &out); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, text := range []string{"", "abc", strings.Repeat("z", 64), strings.Repeat("ab", 31)} {
		if _, err := ParseKey(text); !errors.Is(err, ErrKey) {
			t.Errorf("key %q accepted", text)
		}
	}
	if key, err := ParseKey(strings.Repeat("ab", 32)); err != nil || len(key) != KeyBytes {
		t.Fatalf("%v", err)
	}
}

func TestBackupOfALiveDatabaseRestoresToTheSameContents(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	live, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, id := range []string{"a", "b", "c"} {
		upload := store.Upload{ID: "u-" + id, Owner: "o", SHA256: "s-" + id, Filename: "f", Kind: "apk", Size: 3, Path: "/x", CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
		if err := live.CreateUpload(ctx, upload); err != nil {
			t.Fatal(err)
		}
		if err := live.CreateJob(ctx, store.Job{ID: id, UploadID: upload.ID, Owner: "o", CreatedAt: now}, nil); err != nil {
			t.Fatal(err)
		}
	}
	backupPath := filepath.Join(dir, "backups", "one.enc")
	if err := os.MkdirAll(filepath.Dir(backupPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Create(ctx, testKey(7), dbPath, backupPath); err != nil {
		t.Fatalf("backing up while the database is open: %v", err)
	}
	if err := live.CreateJob(ctx, store.Job{ID: "after", UploadID: "u-a", Owner: "o", CreatedAt: now}, nil); err != nil {
		t.Fatal(err)
	}
	if err := live.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(backupPath)
	if err != nil || info.Mode().Perm() != privateFile {
		t.Fatalf("%v %v", info, err)
	}
	raw, err := os.ReadFile(backupPath)
	if err != nil || bytes.Contains(raw, []byte("SQLite format 3")) || bytes.Contains(raw, []byte("u-a")) {
		t.Fatalf("the backup is readable without the key: %v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(backupPath))
	if err != nil || len(entries) != 1 {
		t.Fatalf("the unencrypted snapshot was left behind: %v %v", entries, err)
	}
	if err := Create(ctx, testKey(7), dbPath, backupPath); !errors.Is(err, ErrExists) {
		t.Fatalf("overwriting a backup: %v", err)
	}
	if err := Restore(ctx, testKey(7), backupPath, dbPath); !errors.Is(err, ErrExists) {
		t.Fatalf("restoring over a live database: %v", err)
	}
	restoredPath := filepath.Join(dir, "restored.db")
	if err := Restore(ctx, testKey(8), backupPath, restoredPath); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("restoring with the wrong key: %v", err)
	}
	if left, _ := filepath.Glob(restoredPath + "*"); len(left) != 0 {
		t.Fatalf("a failed restore left %v", left)
	}
	if err := Restore(ctx, testKey(7), backupPath, restoredPath); err != nil {
		t.Fatal(err)
	}
	restored, err := store.Open(ctx, restoredPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := restored.Close(); err != nil {
			t.Error(err)
		}
	}()
	for _, id := range []string{"a", "b", "c"} {
		if job, err := restored.GetJob(ctx, id); err != nil || job.Status != store.StatusQueued {
			t.Errorf("%s: %+v %v", id, job, err)
		}
	}
	if _, err := restored.GetJob(ctx, "after"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the backup is a snapshot of the moment it was taken: %v", err)
	}
}
