package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"rea-anything/server/internal/appid"
	"rea-anything/server/internal/store"
)

type release struct {
	identity map[string]any
	name     string
	finished time.Time
	private  bool
}

func (f *fixture) release(t *testing.T, item release) createdView {
	t.Helper()
	ctx := context.Background()
	created := f.upload(t, "")
	if _, err := f.api.Store.ClaimNextJob(ctx, item.finished.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if item.identity != nil {
		raw, err := json.Marshal(item.identity)
		if err != nil {
			t.Fatal(err)
		}
		app, err := appid.Accept(raw, created.JobID)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.api.Store.SetJobApp(ctx, created.JobID, app, item.finished); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.api.Store.SetOverview(ctx, created.JobID, fmt.Sprintf(`{"app_name":%q,"headline":"A headline."}`, item.name)); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Store.FinishJob(ctx, created.JobID, store.Result{Status: store.StatusCompleted, Report: "r"}, item.finished); err != nil {
		t.Fatal(err)
	}
	if item.private {
		return created
	}
	if resp, data := f.postJSON(t, "/api/jobs/"+created.JobID+"/visibility", created.OwnerToken, `{"visibility":"public"}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", resp.StatusCode, data)
	}
	return created
}

func android(pkg, version, signer string) map[string]any {
	identity := map[string]any{"platform": "android", "identifier": pkg, "version": version}
	if signer != "" {
		identity["signer"], identity["verified"] = signer, true
	}
	return identity
}

func (f *fixture) apps(t *testing.T, query string) []appCardView {
	t.Helper()
	resp, data := f.do(t, http.MethodGet, "/api/apps"+query, "", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", resp.StatusCode, data)
	}
	var listed appsView
	if err := json.Unmarshal(data, &listed); err != nil {
		t.Fatal(err)
	}
	if listed.Apps == nil {
		t.Fatalf("apps must be a list, never null: %s", data)
	}
	return listed.Apps
}

func (f *fixture) app(t *testing.T, id string) (int, appDetailView) {
	t.Helper()
	resp, data := f.do(t, http.MethodGet, "/api/apps/"+id, "", "", nil)
	var detail appDetailView
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(data, &detail); err != nil {
			t.Fatal(err)
		}
	}
	return resp.StatusCode, detail
}

func TestPublicAppsGroupOnlyWhatSharesAVerifiedKey(t *testing.T) {
	f := newFixture(t)
	at := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	keyOne, keyTwo := strings.Repeat("a1", 32), strings.Repeat("b2", 32)
	older := f.release(t, release{identity: android("org.example.app", "1.2", keyOne), name: "Example", finished: at})
	newer := f.release(t, release{identity: android("org.example.app", "1.3", keyOne), name: "Example", finished: at.Add(time.Hour)})
	f.release(t, release{identity: android("org.example.app", "9.9", keyTwo), name: "Example by someone else", finished: at.Add(2 * time.Hour)})
	f.release(t, release{identity: android("org.example.app", "0.1", ""), name: "Example unsigned", finished: at.Add(3 * time.Hour)})
	f.release(t, release{identity: android("org.example.app", "0.2", ""), name: "Example unsigned again", finished: at.Add(4 * time.Hour)})
	f.release(t, release{identity: android("org.example.app", "2.0", keyOne), name: "Example private", finished: at.Add(5 * time.Hour), private: true})
	f.release(t, release{identity: android("org.hidden.app", "1.0", keyOne), name: "Hidden", finished: at.Add(6 * time.Hour), private: true})
	f.release(t, release{identity: map[string]any{"platform": "ios", "identifier": "app.ish.iSH", "version": "1.3.2", "team": "CK5SXRTBR7"}, name: "iSH", finished: at.Add(7 * time.Hour)})
	f.release(t, release{name: "No identity", finished: at.Add(8 * time.Hour)})

	listed := f.apps(t, "")
	if len(listed) != 5 {
		t.Fatalf("one app per verified key, one per unverified upload, nothing for private or unidentified jobs: %d", len(listed))
	}
	var main appCardView
	verified := 0
	for _, item := range listed {
		if item.Identifier == "org.hidden.app" {
			t.Fatal("an app with only private jobs is not listed")
		}
		if item.Verified {
			verified++
		}
		if item.Signer == keyOne {
			main = item
		}
	}
	if verified != 2 || main.Versions != 2 || main.Latest == nil || main.Latest.ID != newer.JobID || main.Latest.Version != "1.3" {
		t.Fatalf("the private 2.0 is not counted and the newest public release leads: %+v", main)
	}
	if listed[0].Platform != "ios" || listed[0].Verified || listed[0].Signer != "" || listed[0].Team != "CK5SXRTBR7" {
		t.Fatalf("newest first; an iOS app is a claim with a team and no signer: %+v", listed[0])
	}

	status, detail := f.app(t, main.ID)
	if status != http.StatusOK || len(detail.Releases) != 2 || detail.Releases[0].ID != newer.JobID || detail.Releases[1].ID != older.JobID || detail.Releases[1].Version != "1.2" {
		t.Fatalf("%d %+v", status, detail)
	}
	if len(detail.Others) != 3 {
		t.Fatalf("the same identifier under another key or unverified is listed apart, each on its own: %+v", detail.Others)
	}
	separate := map[string]bool{}
	for _, other := range detail.Others {
		separate[other.ID] = true
		if other.ID == main.ID || other.Identifier != "org.example.app" || other.Versions != 1 {
			t.Fatalf("%+v", other)
		}
	}
	if len(separate) != 3 {
		t.Fatalf("%v", separate)
	}

	if got := f.apps(t, "?platform=ios"); len(got) != 1 || got[0].Identifier != "app.ish.iSH" {
		t.Fatalf("%+v", got)
	}
	if got := f.apps(t, "?q=example"); len(got) != 4 {
		t.Fatalf("%d", len(got))
	}
	if got := f.apps(t, "?q=100%25"); len(got) != 0 {
		t.Fatalf("a percent sign is searched for literally: %d", len(got))
	}
	for _, bad := range []string{"?platform=windows", "?q=" + strings.Repeat("a", 65)} {
		if resp, _ := f.do(t, http.MethodGet, "/api/apps"+bad, "", "", nil); resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: %d", bad, resp.StatusCode)
		}
	}
	for _, missing := range []string{strings.Repeat("0", 32), "not-an-id", appid.IDOf("android:org.hidden.app:" + keyOne)} {
		if status, _ := f.app(t, missing); status != http.StatusNotFound {
			t.Fatalf("%s: %d", missing, status)
		}
	}

	resp, data := f.do(t, http.MethodGet, "/api/jobs/"+newer.JobID, "", "", nil)
	var seen struct {
		App *jobAppView `json:"app"`
	}
	if err := json.Unmarshal(data, &seen); err != nil || resp.StatusCode != http.StatusOK || seen.App == nil || seen.App.ID != main.ID || seen.App.Version != "1.3" {
		t.Fatalf("a public job names its app: %d %s", resp.StatusCode, data)
	}

	if _, err := f.api.Store.Takedown(context.Background(), newer.JobID, at.Add(9*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := f.apps(t, ""); len(got) != 0 {
		t.Fatalf("every fixture upload is the same file, so taking one down takes all of them out of the list: %d", len(got))
	}
	if status, _ := f.app(t, main.ID); status != http.StatusNotFound {
		t.Fatalf("an app whose public releases are all taken down is gone: %d", status)
	}
}
