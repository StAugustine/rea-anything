package httpapi

import (
	"context"
	"time"

	"rea-anything/server/internal/store"
)

const (
	platformOK      = "ok"
	platformPaused  = "paused"
	platformOffline = "offline"
	lanesGoStale    = 2 * time.Minute
)

type platformView struct {
	State string     `json:"state"`
	Since *time.Time `json:"since,omitempty"`
}

func platformStateOf(status store.PlatformStatus, now time.Time) platformView {
	if status.Pause != nil {
		since := status.Pause.Since.UTC()
		return platformView{State: platformPaused, Since: &since}
	}
	if status.LanesAt == nil {
		return platformView{State: platformOK}
	}
	if status.OpenLanes <= 0 || now.Sub(*status.LanesAt) > lanesGoStale {
		return platformView{State: platformOffline}
	}
	return platformView{State: platformOK}
}

func (a *API) platform(ctx context.Context) platformView {
	status, err := a.Store.PlatformStatus(ctx)
	if err != nil {
		a.Log.Printf("platform status: %v", err)
		return platformView{State: platformOK}
	}
	return platformStateOf(status, a.Now())
}

func (a *API) platformStateFor(ctx context.Context, job store.Job) string {
	if job.Status != store.StatusQueued || job.KeySource == store.KeyUser {
		return ""
	}
	if state := a.platform(ctx).State; state != platformOK {
		return state
	}
	return ""
}
