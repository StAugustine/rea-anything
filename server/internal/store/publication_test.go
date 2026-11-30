package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestOpenDropsVisibilityAndPublishesEveryCompletedJob(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "app.db")
	old, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`CREATE TABLE uploads (id TEXT PRIMARY KEY, owner TEXT NOT NULL, sha256 TEXT NOT NULL, filename TEXT NOT NULL, kind TEXT NOT NULL,
		 size INTEGER NOT NULL, path TEXT NOT NULL, created_at INTEGER NOT NULL, expires_at INTEGER NOT NULL, deleted_at INTEGER)`,
		`CREATE TABLE jobs (id TEXT PRIMARY KEY, upload_id TEXT NOT NULL REFERENCES uploads (id), owner TEXT NOT NULL, status TEXT NOT NULL,
		 visibility TEXT NOT NULL, key_source TEXT NOT NULL, error TEXT NOT NULL DEFAULT '', report TEXT NOT NULL DEFAULT '',
		 spent_usd REAL NOT NULL DEFAULT 0, steps INTEGER NOT NULL DEFAULT 0, overview TEXT NOT NULL DEFAULT '',
		 redactions INTEGER NOT NULL DEFAULT 0, taken_down INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL,
		 started_at INTEGER, finished_at INTEGER, public_evidence TEXT NOT NULL DEFAULT 'full')`,
		`CREATE INDEX jobs_public ON jobs (finished_at) WHERE visibility = 'public'`,
		`INSERT INTO uploads (id, owner, sha256, filename, kind, size, path, created_at, expires_at) VALUES ('u1', 'owner-a', 'abc', 'a.apk', 'apk', 10, '/data/u1', 0, 0)`,
		`INSERT INTO jobs (id, upload_id, owner, status, visibility, key_source, created_at, finished_at, public_evidence)
		 VALUES ('private', 'u1', 'owner-a', 'completed', 'private', 'platform', 0, 1, 'sources')`,
		`INSERT INTO jobs (id, upload_id, owner, status, visibility, key_source, created_at, finished_at, taken_down)
		 VALUES ('removed', 'u1', 'owner-a', 'completed', 'private', 'platform', 0, 2, 1)`,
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
		listed, err := s.ListPublic(ctx, PublicFilter{}, 10)
		if err != nil || len(listed) != 1 || listed[0].Job.ID != "private" {
			t.Fatalf("%+v %v", listed, err)
		}
		var left int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_table_info('jobs') WHERE name IN ('visibility', 'public_evidence')`).Scan(&left); err != nil || left != 0 {
			t.Fatalf("columns left %d %v", left, err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
