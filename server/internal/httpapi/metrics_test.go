package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"rea-anything/server/internal/store"
)

func scrape(t *testing.T, f *fixture) map[string]float64 {
	t.Helper()
	server := httptest.NewServer(f.api.Metrics())
	defer server.Close()
	resp, err := http.Get(server.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	body, readErr := io.ReadAll(resp.Body)
	if err := resp.Body.Close(); err != nil || readErr != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %v %v", resp.StatusCode, err, readErr)
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/plain") {
		t.Fatalf("content type %q", resp.Header.Get("Content-Type"))
	}
	values := map[string]float64{}
	line := regexp.MustCompile(`(?m)^(rea_[a-z_]+) (\S+)$`)
	for _, match := range line.FindAllStringSubmatch(string(body), -1) {
		value, err := strconv.ParseFloat(match[2], 64)
		if err != nil {
			t.Fatalf("%q: %v", match[0], err)
		}
		values[match[1]] = value
	}
	if strings.Count(string(body), "# TYPE ") != len(values) || strings.Contains(string(body), "sha256") || strings.Contains(string(body), "owner") {
		t.Fatalf("every sample needs a type line, and nothing about uploads or owners may appear:\n%s", body)
	}
	return values
}

func TestMetricsDescribeTheQueueSpendAndStorage(t *testing.T) {
	f := newFixture(t)
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	f.api.Now = func() time.Time { return now }
	f.api.Uploads.FreeBytes = func(string) (int64, error) { return 5 << 30, nil }
	empty := scrape(t, f)
	if empty["rea_queue_depth"] != 0 || empty["rea_oldest_queued_seconds"] != 0 || empty["rea_oldest_upload_seconds"] != 0 || empty["rea_upload_disk_free_bytes"] != 5<<30 {
		t.Fatalf("%v", empty)
	}
	ctx := context.Background()
	add := func(id string, created time.Time, size int64) {
		upload := store.Upload{ID: "u-" + id, Owner: "o", SHA256: "s-" + id, Filename: "f", Kind: "apk", Size: size, Path: "/x/" + id, CreatedAt: created, ExpiresAt: created.Add(24 * time.Hour)}
		if err := f.api.Store.CreateUpload(ctx, upload); err != nil {
			t.Fatal(err)
		}
		if err := f.api.Store.CreateJob(ctx, store.Job{ID: id, UploadID: upload.ID, Owner: "o", CreatedAt: created}, nil); err != nil {
			t.Fatal(err)
		}
	}
	add("ran-today", now.Add(-3*time.Hour), 1000)
	add("ran-yesterday", now.Add(-30*time.Hour), 2000)
	add("waiting-long", now.Add(-10*time.Minute), 300)
	add("waiting-short", now.Add(-1*time.Minute), 40)
	for id, started := range map[string]time.Time{"ran-yesterday": now.Add(-29 * time.Hour), "ran-today": now.Add(-2 * time.Hour)} {
		if _, err := f.api.Store.ClaimNextJob(ctx, started); err != nil {
			t.Fatal(err)
		}
		if err := f.api.Store.FinishJob(ctx, id, store.Result{Status: store.StatusCompleted, Report: "r", SpentUSD: 0.25}, started.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.api.Store.ClaimNextJob(ctx, now.Add(-30*time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Store.MarkUploadDeleted(ctx, "u-ran-yesterday", now); err != nil {
		t.Fatal(err)
	}
	got := scrape(t, f)
	want := map[string]float64{
		"rea_queue_depth": 1, "rea_running_jobs": 1, "rea_oldest_queued_seconds": 60,
		"rea_spend_today_usd_platform": 0.25, "rea_spend_today_usd_user": 0,
		"rea_stored_uploads": 3, "rea_stored_upload_bytes": 1340, "rea_oldest_upload_seconds": 3 * 3600,
		"rea_open_upload_sessions": 0,
	}
	for name, value := range want {
		if got[name] != value {
			t.Errorf("%s = %v, want %v", name, got[name], value)
		}
	}
}

func TestMetricsAreNotServedOnThePublicAddress(t *testing.T) {
	f := newFixture(t)
	for _, path := range []string{"/metrics", "/api/metrics"} {
		if resp, _ := f.do(t, http.MethodGet, path, "", "", nil); resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s answered %d on the public mux", path, resp.StatusCode)
		}
	}
	server := httptest.NewServer(f.api.Metrics())
	defer server.Close()
	for _, path := range []string{"/", "/api/queue", "/metrics/extra"} {
		resp, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		if err := resp.Body.Close(); err != nil || resp.StatusCode != http.StatusNotFound {
			t.Errorf("the metrics listener answered %s with %d", path, resp.StatusCode)
		}
	}
	resp, err := http.Post(server.URL+"/metrics", "text/plain", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil || resp.StatusCode != http.StatusNotFound {
		t.Errorf("POST /metrics: %d", resp.StatusCode)
	}
}
