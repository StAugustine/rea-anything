package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"sync"
	"time"

	"rea-anything/server/internal/estimate"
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
	Status        string           `json:"status"`
	QueuePosition int              `json:"queue_position"`
	WaitSeconds   int              `json:"wait_seconds"`
	Expected      estimate.Range   `json:"expected"`
	Ahead         []estimate.Ahead `json:"ahead"`
	Steps         int              `json:"steps"`
	SpentUSD      float64          `json:"spent_usd"`
	Error         string           `json:"error,omitempty"`
	PlatformState string           `json:"platform_state,omitempty"`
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
	uploaded, err := a.Store.GetUpload(ctx, job.UploadID)
	if err != nil {
		return statusEvent{}, err
	}
	view := a.outlookOf(ctx, job, uploaded.Kind, uploaded.Size)
	if view.Counted {
		position = view.Position
	}
	return statusEvent{
		Status: job.Status, QueuePosition: position, WaitSeconds: view.Wait, Expected: view.Expected, Ahead: view.Ahead,
		Steps: job.Steps, SpentUSD: job.SpentUSD, Error: job.Error, PlatformState: a.platformStateFor(ctx, job),
	}, nil
}

func (a *API) pump(ctx context.Context, stream *eventStream, job store.Job, lastSeq int) error {
	jobID := job.ID
	var previous statusEvent
	var shown store.Activity
	var shownPrep store.Prep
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
		if !sentStatus || !reflect.DeepEqual(current, previous) {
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
		preparing, known, err := a.Store.CurrentPrep(ctx, jobID)
		if err != nil {
			return err
		}
		if known && preparing != shownPrep {
			if err := stream.send("prep", "", preparing); err != nil {
				return err
			}
			shownPrep, lastWrite = preparing, a.Now()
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
	if err := a.pump(ctx, &eventStream{w: w, flusher: flusher}, job, resumeFrom(r)); err != nil && ctx.Err() == nil {
		a.Log.Printf("stream job %s: %v", job.ID, err)
	}
}

const recentRuns = 40

type outlook struct {
	Position int
	Counted  bool
	Wait     int
	OwnKey   *int
	Expected estimate.Range
	Ahead    []estimate.Ahead
}

const rangeKeptFor = time.Minute

type rangeCache struct {
	mu    sync.Mutex
	known map[estimate.Bucket]keptRange
}

type keptRange struct {
	value estimate.Range
	at    time.Time
}

func (c *rangeCache) get(bucket estimate.Bucket, now time.Time) (estimate.Range, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	kept, ok := c.known[bucket]
	return kept.value, ok && now.Sub(kept.at) < rangeKeptFor && !now.Before(kept.at)
}

func (c *rangeCache) put(bucket estimate.Bucket, value estimate.Range, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.known == nil {
		c.known = map[estimate.Bucket]keptRange{}
	}
	c.known[bucket] = keptRange{value: value, at: now}
}

func (a *API) rangeLookup(ctx context.Context) func(estimate.Bucket) estimate.Range {
	return func(bucket estimate.Bucket) estimate.Range {
		now := a.Now()
		if found, ok := a.ranges.get(bucket, now); ok {
			return found
		}
		above, upTo := estimate.SizeBounds(bucket.Tier)
		seconds, err := a.Store.RunSeconds(ctx, bucket.Kind, above, upTo, recentRuns)
		if err != nil {
			a.Log.Printf("run times for %s: %v", bucket.Kind, err)
			return estimate.Default(bucket)
		}
		found := estimate.FromSamples(bucket, seconds)
		a.ranges.put(bucket, found, now)
		return found
	}
}

func (a *API) outlookOf(ctx context.Context, job store.Job, kind string, size int64) outlook {
	if terminal(job.Status) {
		return outlook{Ahead: []estimate.Ahead{}}
	}
	lookup := a.rangeLookup(ctx)
	view := outlook{Expected: lookup(estimate.BucketOf(kind, size)), Ahead: []estimate.Ahead{}}
	if job.Status != store.StatusQueued {
		return view
	}
	around, err := a.Store.QueueAround(ctx, job.ID)
	if err != nil {
		a.Log.Printf("queue around %s: %v", job.ID, err)
		return view
	}
	others := queuedTasks(around, a.Now())
	lane := estimate.ForLane(others, job.KeySource == store.KeyUser, a.WorkerLanes, lookup)
	queued := 0
	for _, task := range lane.Ahead {
		if !task.Running {
			queued++
		}
	}
	view.Position, view.Counted = queued+1, true
	view.Wait = lane.Wait
	if job.KeySource != store.KeyUser {
		switched := estimate.ForLane(others, true, a.WorkerLanes, lookup).Wait
		view.OwnKey = &switched
	}
	view.Ahead = estimate.Listed(lane.Ahead, lookup)
	return view
}

func queuedTasks(items []store.Waiting, now time.Time) []estimate.Queued {
	tasks := make([]estimate.Queued, 0, len(items))
	for _, item := range items {
		task := estimate.Task{Kind: item.Kind, Size: item.Size, Running: item.Running}
		if item.Running {
			task.Elapsed = max(int(now.Sub(item.StartedAt).Seconds()), 0)
		}
		tasks = append(tasks, estimate.Queued{Task: task, OwnKey: item.OwnKey, EarlyOf: item.Earlier})
	}
	return tasks
}
