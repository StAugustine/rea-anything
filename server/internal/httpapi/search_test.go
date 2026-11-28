package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"rea-anything/server/internal/store"
)

func (f *fixture) publish(t *testing.T, name, identity string, finished time.Time) {
	t.Helper()
	ctx := context.Background()
	created := f.upload(t, "")
	if _, err := f.api.Store.ClaimNextJob(ctx, finished.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Store.SetOverview(ctx, created.JobID, fmt.Sprintf(`{"app_name":%q,"headline":"A headline."}`, name)); err != nil {
		t.Fatal(err)
	}
	finding := store.Finding{Category: "identity", Label: name, Summary: identity, Confidence: "observed", Evidence: []store.Evidence{{Source: "manifest"}}, CreatedAt: finished}
	if _, err := f.api.Store.AddFinding(ctx, created.JobID, finding); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Store.FinishJob(ctx, created.JobID, store.Result{Status: store.StatusCompleted, Report: "r"}, finished); err != nil {
		t.Fatal(err)
	}
	if resp, data := f.postJSON(t, "/api/jobs/"+created.JobID+"/visibility", created.OwnerToken, `{"visibility":"public"}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", resp.StatusCode, data)
	}
}

func (f *fixture) search(t *testing.T, query string) (reply, []string, string) {
	t.Helper()
	resp, data := f.do(t, http.MethodGet, "/api/public?"+query, "", "", nil)
	var body struct {
		Jobs []struct {
			ID      string `json:"id"`
			AppName string `json:"app_name"`
		} `json:"jobs"`
		Next string `json:"next"`
	}
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(data, &body); err != nil {
			t.Fatalf("%s: %v", data, err)
		}
	}
	names := []string{}
	for _, job := range body.Jobs {
		names = append(names, job.AppName)
	}
	return resp, names, body.Next
}

func TestPublicMapsCanBeSearchedByNameAndPackageAndPagedThrough(t *testing.T) {
	f := newFixture(t)
	base := time.Now().Add(-time.Hour)
	f.publish(t, "Level", "Package org.example.level, version 3.5.", base.Add(1*time.Minute))
	f.publish(t, "Notes 100%", "Package com.acme.notes.", base.Add(2*time.Minute))
	f.publish(t, "计算器", "包名 org.example.calc。", base.Add(3*time.Minute))
	f.publish(t, "Level Pro", "Package org.other.levelpro.", base.Add(3*time.Minute))
	private := f.upload(t, "")
	f.finish(t, private.JobID)

	for query, want := range map[string]string{
		"":                             "Level Pro,计算器,Notes 100%,Level|计算器,Level Pro,Notes 100%,Level",
		"q=level":                      "Level Pro,Level",
		"q=LEVEL":                      "Level Pro,Level",
		"q=org.example":                "计算器,Level",
		"q=" + url.QueryEscape("计算"):   "计算器",
		"q=" + url.QueryEscape("100%"): "Notes 100%",
		"q=" + url.QueryEscape("%"):    "Notes 100%",
		"q=" + url.QueryEscape("_"):    "",
		"q=nothing-like-this":          "",
		"kind=apk":                     "Level Pro,计算器,Notes 100%,Level|计算器,Level Pro,Notes 100%,Level",
		"kind=elf,pe":                  "",
		"kind=apk&q=acme":              "Notes 100%",
	} {
		resp, names, _ := f.search(t, query)
		got := strings.Join(names, ",")
		if resp.StatusCode != http.StatusOK || !strings.Contains("|"+want+"|", "|"+got+"|") {
			t.Errorf("%q: %d, got %q, want one of %q", query, resp.StatusCode, got, want)
		}
	}
	for _, bad := range []string{"q=" + strings.Repeat("x", 65), "q=" + url.QueryEscape("a\x00b"), "kind=exe", "kind=apk,../etc", "after=abc", "after=12", "after=12.notanid", "after=-5." + strings.Repeat("a", 32)} {
		if resp, _, _ := f.search(t, bad); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%q: %d", bad, resp.StatusCode)
		}
	}

	seen := []string{}
	cursor := ""
	for page := 0; page < 5; page++ {
		query := "limit=2"
		if cursor != "" {
			query += "&after=" + url.QueryEscape(cursor)
		}
		resp, names, next := f.search(t, query)
		if resp.StatusCode != http.StatusOK || len(names) > 2 {
			t.Fatalf("page %d: %d %v", page, resp.StatusCode, names)
		}
		seen = append(seen, names...)
		if cursor = next; cursor == "" {
			break
		}
	}
	if len(seen) != 4 || seen[2] != "Notes 100%" || seen[3] != "Level" {
		t.Fatalf("pages must cover every public map once, newest first: %v", seen)
	}
	distinct := map[string]bool{}
	for _, name := range seen {
		distinct[name] = true
	}
	if len(distinct) != 4 {
		t.Fatalf("a map appeared on two pages: %v", seen)
	}
	if _, names, next := f.search(t, "limit=2&q=level"); len(names) != 2 || next != "" {
		t.Fatalf("an exact fit has no next page: %v %q", names, next)
	}
}
