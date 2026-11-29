package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"rea-anything/server/internal/origin"
	"rea-anything/server/internal/store"
)

type shown struct {
	category   string
	confidence string
	origins    []string
}

func (f *fixture) publishWith(t *testing.T, name string, finished time.Time, findings ...shown) {
	t.Helper()
	ctx := context.Background()
	created := f.upload(t, "")
	if _, err := f.api.Store.ClaimNextJob(ctx, finished.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Store.SetOverview(ctx, created.JobID, fmt.Sprintf(`{"app_name":%q,"headline":"A headline."}`, name)); err != nil {
		t.Fatal(err)
	}
	for _, item := range findings {
		evidence := []store.Evidence{}
		for _, key := range item.origins {
			evidence = append(evidence, store.Evidence{Source: key, Origin: &origin.Origin{Kind: "class", Key: key}})
		}
		if len(evidence) == 0 {
			evidence = append(evidence, store.Evidence{Source: "free text"})
		}
		finding := store.Finding{Category: item.category, Label: "l", Summary: "s", Confidence: item.confidence, Evidence: evidence, CreatedAt: finished}
		if _, err := f.api.Store.AddFinding(ctx, created.JobID, finding); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.api.Store.FinishJob(ctx, created.JobID, store.Result{Status: store.StatusCompleted, Report: "r"}, finished); err != nil {
		t.Fatal(err)
	}
	if resp, data := f.postJSON(t, "/api/jobs/"+created.JobID+"/visibility", created.OwnerToken, `{"visibility":"public"}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", resp.StatusCode, data)
	}
}

func (f *fixture) facets(t *testing.T, query string) facetsView {
	t.Helper()
	resp, data := f.do(t, http.MethodGet, "/api/public/facets?"+query, "", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", resp.StatusCode, data)
	}
	var view facetsView
	if err := json.Unmarshal(data, &view); err != nil {
		t.Fatal(err)
	}
	return view
}

func TestPublicMapsCanBeNarrowedByWhatTheyHoldAndSearchedByCodeLocation(t *testing.T) {
	f := newFixture(t)
	at := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	f.publishWith(t, "Offline", at,
		shown{"identity", "observed", []string{"org.example.Main"}},
		shown{"permission", "observed", []string{"AndroidManifest.xml"}})
	f.publishWith(t, "Online", at.Add(time.Hour),
		shown{"network", "observed", []string{"org.example.net.Client", "org.example.Main"}},
		shown{"third_party", "inferred", []string{"okhttp3.OkHttpClient"}},
		shown{"risk", "observed", nil})
	f.publishWith(t, "Empty", at.Add(2*time.Hour))

	names := func(query string) []string {
		resp, found, _ := f.search(t, query)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d", query, resp.StatusCode)
		}
		slices.Sort(found)
		return found
	}
	for query, want := range map[string][]string{
		"has=network":                    {"Online"},
		"has=permission":                 {"Offline"},
		"has=inferred":                   {"Online"},
		"has=observed":                   {"Offline"},
		"has=notable,network":            {"Online"},
		"has=network,permission":         {},
		"origin=example.Main":            {"Offline", "Online"},
		"origin=okhttp3":                 {"Online"},
		"origin=100%25":                  {},
		"origin=Manifest&has=permission": {"Offline"},
	} {
		if got := names(query); !slices.Equal(got, want) {
			t.Fatalf("%s: %v, want %v", query, got, want)
		}
	}

	all := f.facets(t, "")
	if all.Total != 3 || all.Kinds["apk"] != 3 || all.Has["network"] != 1 || all.Has["permission"] != 1 || all.Has["inferred"] != 1 || all.Has["observed"] != 1 || all.Has["notable"] != 1 || all.Has["third_party"] != 1 {
		t.Fatalf("a map with no findings is neither inferred nor all observed: %+v", all)
	}
	narrowed := f.facets(t, "has=network")
	if narrowed.Total != 1 || narrowed.Has["permission"] != 0 || narrowed.Has["network"] != 1 || narrowed.Has["inferred"] != 1 || narrowed.Has["observed"] != 0 || narrowed.Kinds["apk"] != 1 {
		t.Fatalf("each condition's count is what choosing it as well would leave, and a chosen one shows the current total: %+v", narrowed)
	}
	byOrigin := f.facets(t, "origin=example.Main")
	if byOrigin.Total != 2 || byOrigin.Has["network"] != 1 || byOrigin.Has["permission"] != 1 {
		t.Fatalf("%+v", byOrigin)
	}
	for _, bad := range []string{"has=everything", "has=network,network,network,network,network,network,network", "origin=%01", "origin=" + strings.Repeat("a", 65)} {
		if resp, _ := f.do(t, http.MethodGet, "/api/public/facets?"+bad, "", "", nil); resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%q: %d", bad, resp.StatusCode)
		}
	}

	resp, data := f.do(t, http.MethodGet, "/api/public", "", "", nil)
	var listed struct {
		Jobs []struct {
			AppName  string `json:"app_name"`
			Origins  int    `json:"origins"`
			Inferred int    `json:"inferred"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(data, &listed); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatal(err)
	}
	for _, job := range listed.Jobs {
		want := map[string][2]int{"Offline": {2, 0}, "Online": {3, 1}, "Empty": {0, 0}}[job.AppName]
		if job.Origins != want[0] || job.Inferred != want[1] {
			t.Fatalf("%s: %d distinct code locations, %d inferred", job.AppName, job.Origins, job.Inferred)
		}
	}
}
