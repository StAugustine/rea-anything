package httpapi

import (
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"rea-anything/server/internal/appid"
	"rea-anything/server/internal/store"
)

const (
	maxAppVersions = 50
	maxSiblings    = 20
)

type appView struct {
	ID         string    `json:"id"`
	Platform   string    `json:"platform"`
	Identifier string    `json:"identifier"`
	Verified   bool      `json:"verified"`
	Signer     string    `json:"signer,omitempty"`
	Team       string    `json:"team,omitempty"`
	Versions   int       `json:"versions"`
	LatestAt   time.Time `json:"latest_at"`
}

type appVersionView struct {
	listingView
	Version string `json:"version,omitempty"`
	Build   string `json:"build,omitempty"`
}

type appCardView struct {
	appView
	Latest *appVersionView `json:"latest,omitempty"`
}

type appsView struct {
	Apps []appCardView `json:"apps"`
}

type appDetailView struct {
	appView
	Releases []appVersionView `json:"releases"`
	Others   []appView        `json:"others"`
}

type jobAppView struct {
	ID         string `json:"id"`
	Platform   string `json:"platform"`
	Identifier string `json:"identifier"`
	Version    string `json:"version,omitempty"`
	Build      string `json:"build,omitempty"`
	Verified   bool   `json:"verified"`
	Signer     string `json:"signer,omitempty"`
	Team       string `json:"team,omitempty"`
}

func toApp(item store.AppSummary) appView {
	return appView{
		ID: item.App.ID, Platform: item.App.Platform, Identifier: item.App.Identifier, Verified: item.App.Verified,
		Signer: item.App.Signer, Team: item.App.Team, Versions: item.Versions, LatestAt: item.Latest,
	}
}

func toAppVersion(item store.AppVersion) appVersionView {
	return appVersionView{listingView: toListing(item.Listing, false), Version: item.Version, Build: item.Build}
}

func toJobApp(app appid.App) *jobAppView {
	return &jobAppView{
		ID: app.ID, Platform: app.Platform, Identifier: app.Identifier, Version: app.Version, Build: app.Build,
		Verified: app.Verified, Signer: app.Signer, Team: app.Team,
	}
}

func appFilter(r *http.Request) (store.AppFilter, bool) {
	values := r.URL.Query()
	filter := store.AppFilter{Query: strings.TrimSpace(values.Get("q")), Platform: values.Get("platform")}
	if utf8.RuneCountInString(filter.Query) > maxQueryRunes || strings.ContainsFunc(filter.Query, unicode.IsControl) {
		return store.AppFilter{}, false
	}
	if filter.Platform != "" && filter.Platform != appid.Android && filter.Platform != appid.IOS {
		return store.AppFilter{}, false
	}
	return filter, true
}

func (a *API) listApps(w http.ResponseWriter, r *http.Request) {
	filter, ok := appFilter(r)
	if !ok {
		a.fail(w, http.StatusBadRequest, "the search is not valid: q is at most 64 characters, platform is android or ios")
		return
	}
	found, err := a.Store.PublicApps(r.Context(), filter, listLimit(r))
	if err != nil {
		a.Log.Printf("list apps: %v", err)
		a.fail(w, http.StatusInternalServerError, "apps could not be listed")
		return
	}
	cards := make([]appCardView, 0, len(found))
	for _, item := range found {
		card := appCardView{appView: toApp(item)}
		latest, err := a.Store.PublicAppVersions(r.Context(), item.App.ID, 1)
		if err != nil {
			a.Log.Printf("list apps: %v", err)
			a.fail(w, http.StatusInternalServerError, "apps could not be listed")
			return
		}
		if len(latest) > 0 {
			view := toAppVersion(latest[0])
			card.Latest = &view
		}
		cards = append(cards, card)
	}
	a.respond(w, http.StatusOK, appsView{Apps: cards})
}

func (a *API) getApp(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !jobIDPattern.MatchString(id) {
		a.fail(w, http.StatusNotFound, "app not found")
		return
	}
	summary, found, err := a.Store.PublicApp(r.Context(), id)
	if err == nil && !found {
		a.fail(w, http.StatusNotFound, "app not found")
		return
	}
	var releases []store.AppVersion
	var others []store.AppSummary
	if err == nil {
		releases, err = a.Store.PublicAppVersions(r.Context(), id, maxAppVersions)
	}
	if err == nil {
		others, err = a.Store.PublicAppsNamed(r.Context(), summary.App.Platform, summary.App.Identifier, id, maxSiblings)
	}
	if err != nil {
		a.Log.Printf("get app: %v", err)
		a.fail(w, http.StatusInternalServerError, "app could not be loaded")
		return
	}
	detail := appDetailView{appView: toApp(summary), Releases: make([]appVersionView, 0, len(releases)), Others: make([]appView, 0, len(others))}
	for _, release := range releases {
		detail.Releases = append(detail.Releases, toAppVersion(release))
	}
	for _, other := range others {
		detail.Others = append(detail.Others, toApp(other))
	}
	a.respond(w, http.StatusOK, detail)
}
