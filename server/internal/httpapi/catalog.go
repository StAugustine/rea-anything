package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"rea-anything/server/internal/estimate"
	"rea-anything/server/internal/filekind"
	"rea-anything/server/internal/profile"
	"rea-anything/server/internal/store"
)

const (
	defaultListLimit = 24
	maxListLimit     = 60
	maxRequestBody   = 8 << 10
)

type listingView struct {
	ID         string     `json:"id"`
	Status     string     `json:"status"`
	Visibility string     `json:"visibility"`
	AppName    string     `json:"app_name,omitempty"`
	Headline   string     `json:"headline,omitempty"`
	Kind       string     `json:"kind"`
	Size       int64      `json:"size"`
	Categories []string   `json:"categories"`
	CreatedAt  time.Time  `json:"created_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Error      string     `json:"error,omitempty"`
	TakenDown  bool       `json:"taken_down,omitempty"`
	Limited    bool       `json:"limited,omitempty"`
	Origins    int        `json:"origins"`
	Inferred   int        `json:"inferred"`
	AppID      string     `json:"app_id,omitempty"`
	Version    string     `json:"version,omitempty"`
}

type facetsView struct {
	Total int            `json:"total"`
	Kinds map[string]int `json:"kinds"`
	Has   map[string]int `json:"has"`
}

const invalidSearch = "the search is not valid: q and origin are at most 64 characters, kind lists known file kinds, has lists known conditions, after is a cursor from an earlier page"

type listView struct {
	Jobs []listingView `json:"jobs"`
	Next string        `json:"next,omitempty"`
}

func toListing(item store.Listing, mine bool) listingView {
	var overview struct {
		AppName     string            `json:"app_name"`
		Headline    string            `json:"headline"`
		Limitations []json.RawMessage `json:"limitations"`
	}
	if item.Job.Overview != "" {
		if err := json.Unmarshal([]byte(item.Job.Overview), &overview); err != nil {
			overview.AppName, overview.Headline, overview.Limitations = "", "", nil
		}
	}
	categories := item.Categories
	if categories == nil {
		categories = []string{}
	}
	view := listingView{
		ID: item.Job.ID, Status: item.Job.Status, Visibility: item.Job.Visibility,
		AppName: overview.AppName, Headline: overview.Headline, Kind: item.Kind, Size: item.Size,
		Categories: categories, CreatedAt: item.Job.CreatedAt, FinishedAt: item.Job.FinishedAt,
		Origins: item.Origins, Inferred: item.Inferred, AppID: item.AppID, Version: item.Version,
	}
	if mine {
		view.Error, view.TakenDown, view.Limited = item.Job.Error, item.Job.TakenDown, len(overview.Limitations) > 0
	}
	return view
}

func listLimit(r *http.Request) int {
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || limit <= 0 {
		return defaultListLimit
	}
	return min(limit, maxListLimit)
}

func (a *API) respondList(w http.ResponseWriter, items []store.Listing, err error) {
	if err != nil {
		a.Log.Printf("list jobs: %v", err)
		a.fail(w, http.StatusInternalServerError, "jobs could not be listed")
		return
	}
	views := make([]listingView, 0, len(items))
	for _, item := range items {
		views = append(views, toListing(item, true))
	}
	a.respond(w, http.StatusOK, listView{Jobs: views})
}

const (
	maxQueryRunes = 64
	maxKindFilter = 16
	cursorParts   = 2
)

func publicFilter(r *http.Request) (store.PublicFilter, bool) {
	values := r.URL.Query()
	filter := store.PublicFilter{Query: strings.TrimSpace(values.Get("q")), Origin: strings.TrimSpace(values.Get("origin"))}
	for _, text := range []string{filter.Query, filter.Origin} {
		if utf8.RuneCountInString(text) > maxQueryRunes || strings.ContainsFunc(text, unicode.IsControl) {
			return store.PublicFilter{}, false
		}
	}
	if has := values.Get("has"); has != "" {
		filter.Has = strings.Split(has, ",")
		if len(filter.Has) > len(store.HasNames) {
			return store.PublicFilter{}, false
		}
		for _, name := range filter.Has {
			if !store.KnownHas(name) {
				return store.PublicFilter{}, false
			}
		}
	}
	if kinds := values.Get("kind"); kinds != "" {
		filter.Kinds = strings.Split(kinds, ",")
		if len(filter.Kinds) > maxKindFilter {
			return store.PublicFilter{}, false
		}
		for _, kind := range filter.Kinds {
			if !filekind.Known(kind) {
				return store.PublicFilter{}, false
			}
		}
	}
	if cursor := values.Get("after"); cursor != "" {
		parts := strings.SplitN(cursor, ".", cursorParts)
		finished, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil || finished <= 0 || len(parts) != cursorParts || !jobIDPattern.MatchString(parts[1]) {
			return store.PublicFilter{}, false
		}
		filter.BeforeFinished, filter.AfterID = time.UnixMilli(finished).UTC(), parts[1]
	}
	return filter, true
}

func (a *API) listPublic(w http.ResponseWriter, r *http.Request) {
	filter, ok := publicFilter(r)
	if !ok {
		a.fail(w, http.StatusBadRequest, invalidSearch)
		return
	}
	limit := listLimit(r)
	items, err := a.Store.ListPublic(r.Context(), filter, limit+1)
	if err != nil {
		a.respondList(w, nil, err)
		return
	}
	next := ""
	if len(items) > limit {
		items = items[:limit]
		last := items[len(items)-1].Job
		if last.FinishedAt != nil {
			next = strconv.FormatInt(last.FinishedAt.UnixMilli(), 10) + "." + last.ID
		}
	}
	views := make([]listingView, 0, len(items))
	for _, item := range items {
		views = append(views, toListing(item, false))
	}
	a.respond(w, http.StatusOK, listView{Jobs: views, Next: next})
}

func (a *API) publicFacets(w http.ResponseWriter, r *http.Request) {
	filter, ok := publicFilter(r)
	if !ok {
		a.fail(w, http.StatusBadRequest, invalidSearch)
		return
	}
	facets, err := a.Store.PublicFacets(r.Context(), filter)
	if err != nil {
		a.Log.Printf("public facets: %v", err)
		a.fail(w, http.StatusInternalServerError, "jobs could not be counted")
		return
	}
	a.respond(w, http.StatusOK, facetsView{Total: facets.Total, Kinds: facets.Kinds, Has: facets.Has})
}

var jobIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (a *API) listMine(w http.ResponseWriter, r *http.Request) {
	owner, known := knownOwner(r)
	if !known {
		a.respond(w, http.StatusOK, listView{Jobs: []listingView{}})
		return
	}
	items, err := a.Store.ListByOwner(r.Context(), owner, listLimit(r))
	a.respondList(w, items, err)
}

func decodeBody(w http.ResponseWriter, r *http.Request, into any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("unexpected data after JSON body")
	}
	return nil
}

func (a *API) setVisibility(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Visibility string  `json:"visibility"`
		Evidence   *string `json:"evidence"`
	}
	if err := decodeBody(w, r, &body); err != nil || !validPublication(body.Visibility, body.Evidence) {
		a.fail(w, http.StatusBadRequest, `expected {"visibility": "private" | "public", "evidence"?: "full" | "sources"}`)
		return
	}
	owner, known := knownOwner(r)
	job, err := a.Store.GetJob(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) || (err == nil && (!known || job.Owner != owner)) {
		a.fail(w, http.StatusNotFound, "job not found")
		return
	}
	if err != nil {
		a.Log.Printf("set visibility: %v", err)
		a.fail(w, http.StatusInternalServerError, "visibility could not be changed")
		return
	}
	if body.Visibility == store.VisibilityPublic {
		switch {
		case job.TakenDown:
			a.fail(w, http.StatusForbidden, "this report was taken down and cannot be published again")
			return
		case job.Status != store.StatusCompleted:
			a.fail(w, http.StatusConflict, "only a completed analysis can be published")
			return
		}
	}
	if body.Evidence != nil {
		if err := a.Store.SetEvidence(r.Context(), job.ID, owner, *body.Evidence); err != nil {
			a.Log.Printf("set evidence: %v", err)
			a.fail(w, http.StatusInternalServerError, "visibility could not be changed")
			return
		}
	}
	if err := a.Store.SetVisibility(r.Context(), job.ID, owner, body.Visibility); err != nil {
		a.Log.Printf("set visibility: %v", err)
		a.fail(w, http.StatusInternalServerError, "visibility could not be changed")
		return
	}
	a.getJob(w, r)
}

func validPublication(visibility string, evidence *string) bool {
	if visibility != store.VisibilityPrivate && visibility != store.VisibilityPublic {
		return false
	}
	return evidence == nil || *evidence == store.EvidenceFull || *evidence == store.EvidenceSources
}

type intakeView struct {
	Queued            int      `json:"queued"`
	Running           int      `json:"running"`
	WaitSeconds       int      `json:"wait_seconds"`
	OwnKeyWaitSeconds int      `json:"own_key_wait_seconds"`
	Accepted          []string `json:"accepted"`
	MaxUploadBytes    int64    `json:"max_upload_bytes"`
	Links             bool     `json:"links"`
}

func (a *API) queueDepth(w http.ResponseWriter, r *http.Request) {
	queued, err := a.Store.QueuedJobs(r.Context())
	if err != nil {
		a.Log.Printf("queue depth: %v", err)
		a.fail(w, http.StatusInternalServerError, "queue could not be read")
		return
	}
	now, err := a.Store.QueueNow(r.Context())
	if err != nil {
		a.Log.Printf("queue now: %v", err)
		a.fail(w, http.StatusInternalServerError, "queue could not be read")
		return
	}
	waiting := queuedTasks(now, a.Now())
	running := 0
	for _, item := range now {
		if item.Running {
			running++
		}
	}
	lookup := a.rangeLookup(r.Context())
	a.respond(w, http.StatusOK, intakeView{
		Queued:            queued,
		Running:           running,
		WaitSeconds:       estimate.ForLane(waiting, false, a.WorkerLanes, lookup).Wait,
		OwnKeyWaitSeconds: estimate.ForLane(waiting, true, a.WorkerLanes, lookup).Wait,
		Accepted:          a.Uploads.Accept.Names(),
		MaxUploadBytes:    a.Uploads.MaxBytes,
		Links:             a.Links != nil,
	})
}

type formatView struct {
	Kind    string `json:"kind"`
	Support string `json:"support"`
}

func (a *API) listFormats(w http.ResponseWriter, _ *http.Request) {
	known := filekind.All()
	formats := make([]formatView, 0, len(known))
	for _, kind := range known {
		formats = append(formats, formatView{Kind: string(kind), Support: profile.Support(string(kind), a.Uploads.Accept)})
	}
	a.respond(w, http.StatusOK, map[string]any{"formats": formats, "max_upload_bytes": a.Uploads.MaxBytes, "upload_ttl_seconds": int64(a.Uploads.TTL.Seconds())})
}
