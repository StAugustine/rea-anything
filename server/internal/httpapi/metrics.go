package httpapi

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

type gauge struct {
	name, help string
	value      float64
}

func age(now time.Time, since *time.Time) float64 {
	if since == nil || since.After(now) {
		return 0
	}
	return now.Sub(*since).Seconds()
}

func (a *API) Metrics() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/metrics" {
			http.NotFound(w, r)
			return
		}
		now := a.Now()
		health, err := a.Store.Health(r.Context(), now)
		if err != nil {
			a.Log.Printf("metrics: %v", err)
			http.Error(w, "metrics unavailable", http.StatusInternalServerError)
			return
		}
		gauges := []gauge{
			{"rea_queue_depth", "Jobs waiting to start.", float64(health.Queued)},
			{"rea_running_jobs", "Jobs being analyzed.", float64(health.Running)},
			{"rea_oldest_queued_seconds", "How long the oldest waiting job has waited.", age(now, health.OldestQueued)},
			{"rea_spend_today_usd_platform", "Model spend on the platform key since midnight UTC.", health.PlatformSpendUSD},
			{"rea_spend_today_usd_user", "Model spend on user keys since midnight UTC.", health.UserSpendUSD},
			{"rea_stored_uploads", "Uploaded files not yet deleted.", float64(health.StoredUploads)},
			{"rea_stored_upload_bytes", "Bytes of uploaded files not yet deleted.", float64(health.StoredBytes)},
			{"rea_oldest_upload_seconds", "Age of the oldest uploaded file not yet deleted.", age(now, health.OldestUpload)},
			{"rea_open_upload_sessions", "Uploads in parts that are not finished.", float64(health.OpenSessions)},
		}
		if a.Uploads.FreeBytes != nil {
			if free, err := a.Uploads.FreeBytes(a.Uploads.Dir); err == nil {
				gauges = append(gauges, gauge{"rea_upload_disk_free_bytes", "Free bytes on the disk that holds uploads.", float64(free)})
			}
		}
		var body strings.Builder
		for _, item := range gauges {
			fmt.Fprintf(&body, "# HELP %s %s\n# TYPE %s gauge\n%s %g\n", item.name, item.help, item.name, item.name, item.value)
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if _, err := w.Write([]byte(body.String())); err != nil {
			a.Log.Printf("metrics: %v", err)
		}
	})
}
