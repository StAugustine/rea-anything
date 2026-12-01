package executor

import (
	"context"
	"io"
	"net/http"
	"sync"
	"time"

	"rea-anything/server/internal/dshrun"
)

type sender struct {
	agent   *Agent
	session string
	run     string
	scrub   *scrubber
	cancel  context.CancelFunc

	mu      sync.Mutex
	seq     int64
	lastOK  time.Time
	sent    time.Time
	gone    bool
	sandbox bool
	fetched int64
}

func (s *sender) stop() {
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *sender) send(ctx context.Context, data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gone {
		return
	}
	batch := Batch{Session: s.session, Seq: s.seq, Data: data, Sandbox: s.sandbox, Fetched: s.fetched}
	for {
		var reply BatchReply
		_, err := s.agent.post(context.WithoutCancel(ctx), routeRuns+s.run+"/"+partOutput, batch, &reply)
		now := time.Now()
		switch {
		case err == nil:
			s.seq++
			s.lastOK, s.sent = now, now
			if reply.Cancel {
				s.agent.Log.Printf("run %s: the host asked to stop", s.run)
				s.stop()
			}
			return
		case statusIs(err, http.StatusNotFound) || statusIs(err, http.StatusBadRequest) || statusIs(err, http.StatusConflict):
			s.agent.Log.Printf("run %s: the host no longer takes this run (%v)", s.run, err)
			s.gone = true
			s.stop()
			return
		case now.Sub(s.lastOK) > s.agent.Timings.GiveUp:
			s.agent.Log.Printf("run %s: the host is unreachable, stopping: %v", s.run, err)
			s.gone = true
			s.stop()
			return
		}
		time.Sleep(s.agent.Timings.Beat / 4)
	}
}

func (s *sender) announce(ctx context.Context) bool {
	s.mu.Lock()
	s.sandbox = true
	s.mu.Unlock()
	s.send(ctx, nil)
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.gone
}

func (s *sender) reportFetch(ctx context.Context, path string, total int64) {
	ticker := time.NewTicker(s.agent.Timings.Beat / 2)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if s.noteFetched(min(sizeOf(path), total)) {
				s.send(ctx, nil)
			}
		}
	}
}

func (s *sender) noteFetched(have int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if have <= s.fetched {
		return false
	}
	s.fetched = have
	return true
}

func (s *sender) idle() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.sent) >= s.agent.Timings.Beat
}

func (s *sender) heartbeat(ctx context.Context) {
	ticker := time.NewTicker(s.agent.Timings.Beat / 2)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if s.idle() {
				s.send(ctx, nil)
			}
		}
	}
}

func (s *sender) relay(ctx context.Context, stdout io.Reader, recorder dshrun.Recorder, limits dshrun.Limits) {
	local, feed := io.Pipe()
	metered := make(chan struct{})
	go func() {
		defer close(metered)
		outcome, err := dshrun.Consume(local, recorder, limits, func([]byte) error { return nil })
		if outcome.Status != "" || err != nil {
			s.agent.Log.Printf("run %s: local limit reached (%s %s %v)", s.run, outcome.Status, outcome.Detail, err)
			s.stop()
		}
		if _, err := io.Copy(io.Discard, local); err != nil {
			return
		}
	}()
	buffer := make([]byte, readChunk)
	for {
		n, err := stdout.Read(buffer)
		if n > 0 {
			if _, writeErr := feed.Write(buffer[:n]); writeErr != nil {
				s.agent.Log.Printf("run %s: local meter: %v", s.run, writeErr)
			}
			if clean := s.scrub.push(buffer[:n]); len(clean) > 0 {
				s.send(ctx, clean)
			}
		}
		if err != nil || ctx.Err() != nil {
			break
		}
	}
	feed.CloseWithError(io.EOF)
	<-metered
}

func (s *sender) flush(ctx context.Context) {
	if rest := s.scrub.flush(); len(rest) > 0 {
		s.send(ctx, rest)
	}
}

func (s *sender) exit(ctx context.Context, e Exit) {
	s.mu.Lock()
	gone := s.gone
	s.mu.Unlock()
	if gone {
		return
	}
	e.Session = s.session
	e.Diagnostics = s.scrub.text(e.Diagnostics)
	deadline := time.Now().Add(s.agent.Timings.GiveUp)
	for {
		_, err := s.agent.post(context.WithoutCancel(ctx), routeRuns+s.run+"/"+partExit, e, nil)
		if err == nil || statusIs(err, http.StatusNotFound) || time.Now().After(deadline) {
			if err != nil {
				s.agent.Log.Printf("run %s: exit not delivered: %v", s.run, err)
			}
			return
		}
		time.Sleep(s.agent.Timings.Beat / 4)
	}
}
