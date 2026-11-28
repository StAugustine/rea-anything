package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"rea-anything/server/internal/queue"
	"rea-anything/server/internal/store"
)

const (
	defaultListLimit = 24
	maxListLimit     = 60
	maxRequestBody   = 8 << 10
	maxReasonRunes   = 1000
	minReasonRunes   = 5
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
}

type listView struct {
	Jobs []listingView `json:"jobs"`
}

func toListing(item store.Listing) listingView {
	var overview struct {
		AppName  string `json:"app_name"`
		Headline string `json:"headline"`
	}
	if item.Job.Overview != "" {
		if err := json.Unmarshal([]byte(item.Job.Overview), &overview); err != nil {
			overview.AppName, overview.Headline = "", ""
		}
	}
	categories := item.Categories
	if categories == nil {
		categories = []string{}
	}
	return listingView{
		ID: item.Job.ID, Status: item.Job.Status, Visibility: item.Job.Visibility,
		AppName: overview.AppName, Headline: overview.Headline, Kind: item.Kind, Size: item.Size,
		Categories: categories, CreatedAt: item.Job.CreatedAt, FinishedAt: item.Job.FinishedAt,
	}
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
		views = append(views, toListing(item))
	}
	a.respond(w, http.StatusOK, listView{Jobs: views})
}

func (a *API) listPublic(w http.ResponseWriter, r *http.Request) {
	items, err := a.Store.ListPublic(r.Context(), listLimit(r))
	a.respondList(w, items, err)
}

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
		Visibility string `json:"visibility"`
	}
	if err := decodeBody(w, r, &body); err != nil || (body.Visibility != store.VisibilityPrivate && body.Visibility != store.VisibilityPublic) {
		a.fail(w, http.StatusBadRequest, `expected {"visibility": "private" | "public"}`)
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
	if err := a.Store.SetVisibility(r.Context(), job.ID, owner, body.Visibility); err != nil {
		a.Log.Printf("set visibility: %v", err)
		a.fail(w, http.StatusInternalServerError, "visibility could not be changed")
		return
	}
	a.getJob(w, r)
}

func cleanReason(reason string) (string, bool) {
	if !utf8.ValidString(reason) {
		return "", false
	}
	cleaned := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' {
			return -1
		}
		return r
	}, reason))
	count := utf8.RuneCountInString(cleaned)
	return cleaned, count >= minReasonRunes && count <= maxReasonRunes
}

func (a *API) reportJob(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	if err := decodeBody(w, r, &body); err != nil {
		a.fail(w, http.StatusBadRequest, `expected {"reason": "..."}`)
		return
	}
	reason, ok := cleanReason(body.Reason)
	if !ok {
		a.fail(w, http.StatusBadRequest, "please describe the problem in 5 to 1000 characters")
		return
	}
	clientIP := a.clientIP(r)
	var limited *queue.LimitedError
	if err := a.Limiter.CheckReport(r.Context(), clientIP); errors.As(err, &limited) {
		w.Header().Set("Retry-After", strconv.Itoa(int(limited.RetryAfter.Seconds())))
		a.fail(w, http.StatusTooManyRequests, limited.Reason)
		return
	} else if err != nil {
		a.Log.Printf("report rate check: %v", err)
		a.fail(w, http.StatusInternalServerError, "the report could not be recorded")
		return
	}
	err := a.Store.AddReport(r.Context(), r.PathValue("id"), reason, a.Now())
	if errors.Is(err, store.ErrNotFound) {
		a.fail(w, http.StatusNotFound, "job not found")
		return
	}
	if err != nil {
		a.Log.Printf("add report: %v", err)
		a.fail(w, http.StatusInternalServerError, "the report could not be recorded")
		return
	}
	if err := a.Limiter.RecordReport(r.Context(), clientIP); err != nil {
		a.Log.Printf("record rate event: %v", err)
	}
	a.respond(w, http.StatusAccepted, map[string]string{"status": "received"})
}

func (a *API) queueDepth(w http.ResponseWriter, r *http.Request) {
	queued, err := a.Store.QueuedJobs(r.Context())
	if err != nil {
		a.Log.Printf("queue depth: %v", err)
		a.fail(w, http.StatusInternalServerError, "queue could not be read")
		return
	}
	a.respond(w, http.StatusOK, map[string]int{"queued": queued})
}
