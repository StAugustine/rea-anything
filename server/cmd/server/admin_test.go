package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"rea-anything/server/internal/store"
)

func seeded(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "app.db")
	ctx := context.Background()
	db, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	add := func(id, owner, kind string, created time.Time) {
		upload := store.Upload{ID: "u-" + id, Owner: owner, SHA256: "s-" + id, Filename: "secret name.apk", Kind: kind, Size: 2048, Path: "p", CreatedAt: created, ExpiresAt: created.Add(time.Hour)}
		if err := db.CreateUpload(ctx, upload); err != nil {
			t.Fatal(err)
		}
		if err := db.CreateJob(ctx, store.Job{ID: id, UploadID: upload.ID, Owner: owner, CreatedAt: created}, nil); err != nil {
			t.Fatal(err)
		}
	}
	add("done", "owner-hash-aaaaaaaaaaaa", "apk", now.Add(-3*time.Hour))
	add("broke", "owner-hash-bbbbbbbbbbbb", "elf", now.Add(-2*time.Hour))
	add("waiting", "owner-hash-aaaaaaaaaaaa", "elf", now.Add(-time.Minute))
	finish := func(id string, result store.Result, started time.Time) {
		if _, err := db.ClaimNextJob(ctx, started); err != nil {
			t.Fatal(err)
		}
		if err := db.FinishJob(ctx, id, result, started.Add(90*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	finish("done", store.Result{Status: store.StatusCompleted, Report: "the whole report text", SpentUSD: 0.02, Steps: 12}, now.Add(-170*time.Minute))
	finish("broke", store.Result{Status: store.StatusFailed, Error: "the analysis sandbox failed\nsecond line", SpentUSD: 0.005, Steps: 3}, now.Add(-110*time.Minute))
	if err := db.SetVisibility(ctx, "done", "owner-hash-aaaaaaaaaaaa", store.VisibilityPublic); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func captured(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out, stderr bytes.Buffer
	previous := report
	report = &out
	defer func() { report = previous }()
	err := dispatch(context.Background(), args, &stderr)
	return out.String(), err
}

func TestJobsCommandListsNewestFirstAndFiltersByStatus(t *testing.T) {
	path := seeded(t)
	all, err := captured(t, "jobs", "-db", path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(all), "\n")
	if len(lines) != 4 || !strings.HasPrefix(lines[0], "ID") || !strings.HasPrefix(lines[1], "waiting") || !strings.HasPrefix(lines[2], "broke") || !strings.HasPrefix(lines[3], "done") {
		t.Fatalf("%s", all)
	}
	for _, want := range []string{"1m30s", "0.0200", "public", "owner-ha", "the analysis sandbox failed second line", "elf", "2048"} {
		if !strings.Contains(all, want) {
			t.Errorf("listing lacks %q:\n%s", want, all)
		}
	}
	for _, private := range []string{"secret name.apk", "the whole report text", "owner-hash-aaaaaaaaaaaa", "s-done"} {
		if strings.Contains(all, private) {
			t.Errorf("listing shows %q", private)
		}
	}
	failed, err := captured(t, "jobs", "-db", path, "-status", "failed")
	if err != nil || strings.Count(failed, "\n") != 2 || !strings.Contains(failed, "broke") {
		t.Fatalf("%q %v", failed, err)
	}
	if limited, err := captured(t, "jobs", "-db", path, "-limit", "1"); err != nil || strings.Count(limited, "\n") != 2 || !strings.Contains(limited, "waiting") {
		t.Fatalf("%q %v", limited, err)
	}
	for _, bad := range [][]string{{"-status", "exploded"}, {"-limit", "0"}, {"-limit", "100000"}} {
		if _, err := captured(t, append([]string{"jobs", "-db", path}, bad...)...); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestStatsCommandSummarizesTheDatabase(t *testing.T) {
	out, err := captured(t, "stats", "-db", seeded(t))
	if err != nil {
		t.Fatal(err)
	}
	squeezed := strings.Join(strings.Fields(out), " ")
	for _, want := range []string{
		"queued 1", "running 0", "oldest queued job has waited 1m", "typical run of the last 50 completed 1m30s",
		"stored uploads 3 6144 bytes", "distinct owners 2", "public reports 1", "jobs taken down 0",
		"BY STATUS JOBS USD", "completed 1 0.0200", "failed 1 0.0050", "queued 1 0.0000",
		"BY KIND JOBS USD", "elf 2 0.0050", "apk 1 0.0200", "BY KEY JOBS USD", "platform 3 0.0250",
	} {
		if !strings.Contains(squeezed, want) {
			t.Errorf("stats lack %q:\n%s", want, out)
		}
	}
	empty, err := captured(t, "stats", "-db", filepath.Join(t.TempDir(), "new.db"))
	if err != nil || !strings.Contains(strings.Join(strings.Fields(empty), " "), "queued 0") {
		t.Fatalf("%q %v", empty, err)
	}
}
