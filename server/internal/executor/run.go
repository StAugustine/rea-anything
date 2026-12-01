package executor

import (
	"crypto/sha256"
	"crypto/subtle"
	"io"
	"sync"
	"sync/atomic"
	"time"
)

type batchOutcome int

const (
	batchTaken batchOutcome = iota
	batchGap
	batchClosed
)

type run struct {
	request    RunRequest
	session    *session
	samplePath string
	writer     *io.PipeWriter
	created    time.Time
	cancelled  atomic.Bool
	exited     chan Exit
	announced  chan struct{}
	ended      chan struct{}

	mu            sync.Mutex
	taken         bool
	sampleTaken   bool
	sampleExpires time.Time
	nextSeq       int64
	lastSeen      time.Time
	output        int64
	closed        bool
	finished      bool
	sandbox       bool
	fetched       int64
}

type Progress struct {
	Fetched int64
	Started bool
}

func (r *run) markTaken(now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.taken = true
	r.lastSeen = now
}

func (r *run) claimSample(token string, now time.Time) bool {
	presented := sha256.Sum256([]byte(token))
	expected := sha256.Sum256([]byte(r.request.SampleToken))
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.taken || r.sampleTaken || now.After(r.sampleExpires) || subtle.ConstantTimeCompare(presented[:], expected[:]) != 1 {
		return false
	}
	r.sampleTaken = true
	r.lastSeen = now
	return true
}

func (r *run) accept(b Batch, now time.Time) batchOutcome {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || !r.taken {
		return batchClosed
	}
	if b.Sandbox && !r.sandbox {
		r.sandbox = true
		close(r.announced)
	}
	r.fetched = max(r.fetched, min(b.Fetched, r.request.SampleBytes))
	switch {
	case b.Seq < r.nextSeq:
		r.lastSeen = now
		return batchTaken
	case b.Seq > r.nextSeq:
		return batchGap
	}
	r.nextSeq++
	r.lastSeen = now
	r.output += int64(len(b.Data))
	if r.output > maxRunOutput {
		r.cancelled.Store(true)
		return batchTaken
	}
	if len(b.Data) > 0 {
		if _, err := r.writer.Write(b.Data); err != nil {
			r.cancelled.Store(true)
		}
	}
	return batchTaken
}

func (r *run) finish(e Exit) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.finished || r.closed {
		return
	}
	r.finished = true
	r.exited <- e
}

func (r *run) close(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	r.closed = true
	close(r.ended)
	r.writer.CloseWithError(err)
}

func (r *run) progress() Progress {
	r.mu.Lock()
	defer r.mu.Unlock()
	return Progress{Fetched: r.fetched, Started: r.sandbox}
}

func (r *run) sandboxAnnounced() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sandbox
}

func (r *run) silentSince(now time.Time, take, silence time.Duration) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.taken {
		return now.Sub(r.created) > take
	}
	return now.Sub(r.lastSeen) > silence
}
