package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"rea-anything/server/internal/store"
)

type EventSettings struct {
	Poll      time.Duration
	Heartbeat time.Duration
	MaxStream time.Duration
}

func DefaultEventSettings() EventSettings {
	return EventSettings{Poll: 500 * time.Millisecond, Heartbeat: 15 * time.Second, MaxStream: 15 * time.Minute}
}

type statusEvent struct {
	Status        string  `json:"status"`
	QueuePosition int     `json:"queue_position"`
	WaitSeconds   int     `json:"wait_seconds"`
	Steps         int     `json:"steps"`
	SpentUSD      float64 `json:"spent_usd"`
	Error         string  `json:"error,omitempty"`
}

type eventStream struct {
	w       http.ResponseWriter
	flusher http.Flusher
}

func (e *eventStream) send(name, id string, payload any) error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if id != "" {
		if _, err := fmt.Fprintf(e.w, "id: %s\n", id); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(e.w, "event: %s\ndata: %s\n\n", name, encoded); err != nil {
		return err
	}
	e.flusher.Flush()
	return nil
}

func (e *eventStream) heartbeat() error {
	if _, err := fmt.Fprint(e.w, ": keep-alive\n\n"); err != nil {
		return err
	}
	e.flusher.Flush()
	return nil
}

func terminal(status string) bool {
	return status != store.StatusQueued && status != store.StatusRunning
}

func resumeFrom(r *http.Request) int {
	seq, err := strconv.Atoi(r.Header.Get("Last-Event-ID"))
	if err != nil || seq < 0 {
		return 0
	}
	return seq
}

func (a *API) snapshot(ctx context.Context, id string) (statusEvent, error) {
	job, err := a.Store.GetJob(ctx, id)
	if err != nil {
		return statusEvent{}, err
	}
	position, err := a.Store.QueuePosition(ctx, id)
	if err != nil {
		return statusEvent{}, err
	}
	return statusEvent{Status: job.Status, QueuePosition: position, WaitSeconds: a.expectedWait(ctx, position), Steps: job.Steps, SpentUSD: job.SpentUSD, Error: job.Error}, nil
}

func (a *API) pump(ctx context.Context, stream *eventStream, jobID string, lastSeq int) error {
	var previous statusEvent
	var shown store.Activity
	sentStatus := false
	lastWrite := a.Now()
	ticker := time.NewTicker(a.Events.Poll)
	defer ticker.Stop()
	for {
		current, err := a.snapshot(ctx, jobID)
		if err != nil {
			return err
		}
		findings, err := a.Store.Findings(ctx, jobID, lastSeq)
		if err != nil {
			return err
		}
		if !sentStatus || current != previous {
			if err := stream.send("status", "", current); err != nil {
				return err
			}
			previous, sentStatus, lastWrite = current, true, a.Now()
		}
		for _, item := range findings {
			if err := stream.send("finding", strconv.Itoa(item.Seq), item); err != nil {
				return err
			}
			lastSeq, lastWrite = item.Seq, a.Now()
		}
		if terminal(current.Status) {
			return stream.send("done", "", current)
		}
		doing, known, err := a.Store.CurrentActivity(ctx, jobID)
		if err != nil {
			return err
		}
		if known && doing != shown {
			if err := stream.send("activity", "", doing); err != nil {
				return err
			}
			shown, lastWrite = doing, a.Now()
		}
		if a.Now().Sub(lastWrite) >= a.Events.Heartbeat {
			if err := stream.heartbeat(); err != nil {
				return err
			}
			lastWrite = a.Now()
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (a *API) streamJob(w http.ResponseWriter, r *http.Request) {
	job, visible, err := a.visibleJob(r)
	if err != nil {
		a.Log.Printf("stream job: %v", err)
		a.fail(w, http.StatusInternalServerError, "job could not be loaded")
		return
	}
	if !visible {
		a.fail(w, http.StatusNotFound, "job not found")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		a.fail(w, http.StatusInternalServerError, "streaming is not supported")
		return
	}
	if err := http.NewResponseController(w).SetWriteDeadline(time.Time{}); err != nil {
		a.Log.Printf("stream job: clear write deadline: %v", err)
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	ctx, cancel := context.WithTimeout(r.Context(), a.Events.MaxStream)
	defer cancel()
	if err := a.pump(ctx, &eventStream{w: w, flusher: flusher}, job.ID, resumeFrom(r)); err != nil && ctx.Err() == nil {
		a.Log.Printf("stream job %s: %v", job.ID, err)
	}
}

const (
	recentRuns        = 20
	waitRoundingSecs  = 30
	runningJobPortion = 0.5
)

func (a *API) expectedWait(ctx context.Context, position int) int {
	if position <= 0 {
		return 0
	}
	typical, err := a.Store.TypicalRunSeconds(ctx, recentRuns)
	if err != nil || typical <= 0 {
		return 0
	}
	running, err := a.Store.RunningJobs(ctx)
	if err != nil {
		return 0
	}
	lanes := max(a.WorkerLanes, 1)
	ahead := float64(position-1) + runningJobPortion*float64(min(running, lanes))
	if ahead == 0 {
		return 0
	}
	seconds := ahead * typical / float64(lanes)
	return int(math.Ceil(seconds/waitRoundingSecs)) * waitRoundingSecs
}
