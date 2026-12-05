package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"rea-anything/server/internal/store"
)

func TestPlatformStateFollowsPauseAndLanes(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	fresh, stale := now.Add(-time.Minute), now.Add(-3*time.Minute)
	cases := []struct {
		name   string
		status store.PlatformStatus
		want   string
	}{
		{"never reported", store.PlatformStatus{}, platformOK},
		{"lanes open", store.PlatformStatus{OpenLanes: 2, LanesAt: &fresh}, platformOK},
		{"no lanes", store.PlatformStatus{OpenLanes: 0, LanesAt: &fresh}, platformOffline},
		{"worker silent", store.PlatformStatus{OpenLanes: 2, LanesAt: &stale}, platformOffline},
		{"paused", store.PlatformStatus{Pause: &store.PlatformPause{Reason: store.PauseNoCredit, Since: fresh}, OpenLanes: 2, LanesAt: &fresh}, platformPaused},
	}
	for _, c := range cases {
		if got := platformStateOf(c.status, now).State; got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestQueuedPlatformJobSaysWhyItWaits(t *testing.T) {
	f := newFixture(t)
	created := f.upload(t, "")
	if _, err := f.api.Store.PausePlatform(context.Background(), store.PauseRejected, f.api.Now(), func(int) time.Duration { return time.Hour }); err != nil {
		t.Fatal(err)
	}
	_, data := f.do(t, http.MethodGet, "/api/jobs/"+created.JobID, created.OwnerToken, "", nil)
	var job jobView
	if err := json.Unmarshal(data, &job); err != nil || job.PlatformState != platformPaused {
		t.Fatalf("%s %v", data, err)
	}
	_, data = f.do(t, http.MethodGet, "/api/queue", "", "", nil)
	var intake intakeView
	if err := json.Unmarshal(data, &intake); err != nil || intake.Platform.State != platformPaused || intake.Platform.Since == nil {
		t.Fatalf("%s %v", data, err)
	}
}
