package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestEvidenceDefaultsToFullAndIsOwnerOnly(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	seedUpload(t, s, "u1", base.Add(time.Hour))
	seedJob(t, s, "j", "u1", base)
	if got, _ := s.GetJob(ctx, "j"); got.Evidence != EvidenceFull {
		t.Fatalf("default evidence %q", got.Evidence)
	}
	if err := s.SetEvidence(ctx, "j", "someone-else", EvidenceSources); !errors.Is(err, ErrNotFound) {
		t.Fatalf("non-owner changed evidence: %v", err)
	}
	if err := s.SetEvidence(ctx, "j", "owner-a", "none"); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("unknown evidence: %v", err)
	}
	if err := s.SetEvidence(ctx, "j", "owner-a", EvidenceSources); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetJob(ctx, "j"); got.Evidence != EvidenceSources {
		t.Fatalf("evidence %q", got.Evidence)
	}
}

func TestOpenAddsEvidenceColumnToAnExistingDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "app.db")
	old, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		schema,
		`INSERT INTO uploads (id, owner, sha256, filename, kind, size, path, created_at, expires_at) VALUES ('u1', 'owner-a', 'abc', 'a.apk', 'apk', 10, '/data/u1', 0, 0)`,
		`INSERT INTO jobs (id, upload_id, owner, status, visibility, key_source, created_at) VALUES ('j', 'u1', 'owner-a', 'completed', 'public', 'platform', 0)`,
	} {
		if _, err := old.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		s, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		got, err := s.GetJob(ctx, "j")
		if err != nil || got.Evidence != EvidenceFull || got.Visibility != VisibilityPublic {
			t.Fatalf("%+v %v", got, err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
