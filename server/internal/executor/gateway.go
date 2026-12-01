package executor

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	minTokenBytes  = 32
	maxJSONBytes   = 64 << 10
	maxBatchBody   = 2*maxBatch + maxJSONBytes
	diagnosticsCap = 4 << 10
	maxRunOutput   = 512 << 20
)

var executorName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

type Timings struct {
	PollWait    time.Duration
	SessionIdle time.Duration
	RunSilence  time.Duration
	TakeWait    time.Duration
	ExitWait    time.Duration
	Tick        time.Duration
}

func DefaultTimings() Timings {
	return Timings{
		PollWait: 25 * time.Second, SessionIdle: 60 * time.Second, RunSilence: 30 * time.Second,
		TakeWait: 30 * time.Second, ExitWait: 20 * time.Second, Tick: time.Second,
	}
}

type Config struct {
	Token         string
	PublicBase    string
	RunnerDigest  string
	ProfileDigest string
	Minimum       Resources
	Timings       Timings
	Now           func() time.Time
	Log           *log.Logger
}

type Gateway struct {
	token         [sha256.Size]byte
	sampleKey     string
	publicBase    string
	runnerDigest  string
	profileDigest string
	minimum       Resources
	timings       Timings
	now           func() time.Time
	log           *log.Logger

	mu       sync.Mutex
	changed  chan struct{}
	sessions map[string]*session
	byName   map[string]*session
	runs     map[string]*run
}

type session struct {
	id       string
	name     string
	lanes    int
	assigned int
	queue    chan *run
	lastSeen time.Time
	dead     bool
}

func NewGateway(c Config) (*Gateway, error) {
	switch {
	case len(c.Token) < minTokenBytes:
		return nil, fmt.Errorf("the executor token must be at least %d bytes", minTokenBytes)
	case c.RunnerDigest == "" || c.ProfileDigest == "":
		return nil, errors.New("the executor gateway needs the runner and profile digests it accepts")
	case c.Now == nil || c.Log == nil:
		return nil, errors.New("the executor gateway needs a clock and a log")
	}
	if c.Timings == (Timings{}) {
		c.Timings = DefaultTimings()
	}
	return &Gateway{
		token: sha256.Sum256([]byte(c.Token)), sampleKey: SampleKey(c.Token), publicBase: strings.TrimRight(c.PublicBase, "/"), runnerDigest: c.RunnerDigest, profileDigest: c.ProfileDigest,
		minimum: c.Minimum, timings: c.Timings, now: c.Now, log: c.Log,
		changed: make(chan struct{}), sessions: map[string]*session{}, byName: map[string]*session{}, runs: map[string]*run{},
	}, nil
}

func randomID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

func (g *Gateway) authorized(r *http.Request) bool {
	presented, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return false
	}
	sum := sha256.Sum256([]byte(presented))
	return subtle.ConstantTimeCompare(sum[:], g.token[:]) == 1
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !g.authorized(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == routeHello:
		g.hello(w, r)
	case r.Method == http.MethodPost && r.URL.Path == routeNext:
		g.next(w, r)
	case strings.HasPrefix(r.URL.Path, routeRuns):
		g.runRoute(w, r)
	default:
		http.Error(w, "not found", http.StatusNotFound)
	}
}

func decode(w http.ResponseWriter, r *http.Request, limit int64, into any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return false
	}
	return true
}

func reply(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		return
	}
}

func (g *Gateway) refusal(h Hello) string {
	switch {
	case h.Protocol != Protocol:
		return "protocol"
	case !executorName.MatchString(h.Executor):
		return "executor name"
	case h.RunnerDigest != g.runnerDigest:
		return "runner digest"
	case h.ProfileDigest != g.profileDigest:
		return "profile digest"
	case h.Lanes < 1 || h.Lanes > maxLanes:
		return "lanes"
	case !h.Ceiling.covers(g.minimum):
		return "resource ceiling"
	}
	return ""
}

func (g *Gateway) hello(w http.ResponseWriter, r *http.Request) {
	var h Hello
	if !decode(w, r, maxJSONBytes, &h) {
		return
	}
	if reason := g.refusal(h); reason != "" {
		g.log.Printf("executor %q refused: %s does not match", h.Executor, reason)
		http.Error(w, "refused", http.StatusConflict)
		return
	}
	id, err := randomID()
	if err != nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	g.mu.Lock()
	if old, ok := g.byName[h.Executor]; ok {
		g.retireLocked(old)
	}
	s := &session{id: id, name: h.Executor, lanes: h.Lanes, queue: make(chan *run, h.Lanes), lastSeen: g.now()}
	g.sessions[id] = s
	g.byName[h.Executor] = s
	g.broadcastLocked()
	g.mu.Unlock()
	g.log.Printf("executor %s joined (%s, %d lanes)", h.Executor, h.Arch, h.Lanes)
	reply(w, Welcome{Session: id})
}

func (g *Gateway) retireLocked(s *session) {
	if s.dead {
		return
	}
	s.dead = true
	delete(g.sessions, s.id)
	if g.byName[s.name] == s {
		delete(g.byName, s.name)
	}
	g.broadcastLocked()
}

func (g *Gateway) broadcastLocked() {
	close(g.changed)
	g.changed = make(chan struct{})
}

func (g *Gateway) live(id string) (*session, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.sessions[id]
	if !ok || s.dead {
		return nil, false
	}
	s.lastSeen = g.now()
	return s, true
}

func (g *Gateway) heardFrom(s *session) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !s.dead {
		s.lastSeen = g.now()
	}
}

func (g *Gateway) next(w http.ResponseWriter, r *http.Request) {
	var p Poll
	if !decode(w, r, maxJSONBytes, &p) {
		return
	}
	s, ok := g.live(p.Session)
	if !ok {
		http.Error(w, "unknown session", http.StatusConflict)
		return
	}
	timer := time.NewTimer(g.timings.PollWait)
	defer timer.Stop()
	select {
	case work := <-s.queue:
		work.markTaken(g.now())
		reply(w, work.request)
	case <-timer.C:
		w.WriteHeader(http.StatusNoContent)
	case <-r.Context().Done():
	}
}

func (g *Gateway) expireIdleLocked() {
	cutoff := g.now().Add(-g.timings.SessionIdle)
	for _, s := range g.sessions {
		if s.lastSeen.Before(cutoff) {
			g.log.Printf("executor %s went quiet; its lanes are closed", s.name)
			g.retireLocked(s)
		}
	}
}

func (g *Gateway) lookup(id string) (*run, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	found, ok := g.runs[id]
	return found, ok
}

func (g *Gateway) runRoute(w http.ResponseWriter, r *http.Request) {
	id, part, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, routeRuns), "/")
	if !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	found, known := g.lookup(id)
	if !known {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	switch {
	case r.Method == http.MethodGet && part == partSample:
		g.sample(w, r, found)
	case r.Method == http.MethodPost && part == partOutput:
		g.output(w, r, found)
	case r.Method == http.MethodPost && part == partExit:
		g.exit(w, r, found)
	default:
		http.Error(w, "not found", http.StatusNotFound)
	}
}

func (g *Gateway) sample(w http.ResponseWriter, r *http.Request, found *run) {
	if !found.claimSample(r.Header.Get(sampleToken), g.now()) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	file, err := os.Open(found.samplePath)
	if err != nil {
		g.log.Printf("run %s: sample unavailable: %v", found.request.Run, err)
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	defer func() {
		if err := file.Close(); err != nil {
			g.log.Printf("run %s: close sample: %v", found.request.Run, err)
		}
	}()
	info, err := file.Stat()
	if err != nil {
		g.log.Printf("run %s: sample unavailable: %v", found.request.Run, err)
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, "", info.ModTime(), file)
}

func (g *Gateway) output(w http.ResponseWriter, r *http.Request, found *run) {
	var b Batch
	if !decode(w, r, maxBatchBody, &b) {
		return
	}
	if b.Session != found.session.id || len(b.Data) > maxBatch {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	outcome := found.accept(b, g.now())
	if outcome != batchClosed {
		g.heardFrom(found.session)
	}
	switch outcome {
	case batchGap:
		http.Error(w, "sequence gap", http.StatusConflict)
		return
	case batchClosed:
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	reply(w, BatchReply{Cancel: found.cancelled.Load()})
}

func (g *Gateway) exit(w http.ResponseWriter, r *http.Request, found *run) {
	var e Exit
	if !decode(w, r, maxJSONBytes, &e) {
		return
	}
	if e.Session != found.session.id {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if len(e.Diagnostics) > diagnosticsCap {
		e.Diagnostics = e.Diagnostics[len(e.Diagnostics)-diagnosticsCap:]
	}
	g.heardFrom(found.session)
	found.finish(e)
	w.WriteHeader(http.StatusNoContent)
}
