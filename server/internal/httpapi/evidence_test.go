package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"rea-anything/server/internal/origin"
	"rea-anything/server/internal/store"
)

const quotedCode = "const-string v0, \"https://api.example.org/v1/track\""

func publishWithEvidence(t *testing.T, f *fixture) createdView {
	t.Helper()
	created := f.upload(t, "")
	item := store.Finding{Category: "network", Label: "tracking endpoint", Summary: "posts events", Confidence: "observed", CreatedAt: time.Now(), Evidence: []store.Evidence{
		{Source: "a.b.Tracker#send", Detail: quotedCode, Origin: &origin.Origin{Kind: origin.KindClass, Key: "a.b.Tracker"}},
	}}
	if _, err := f.api.Store.AddFinding(context.Background(), created.JobID, item); err != nil {
		t.Fatal(err)
	}
	f.finish(t, created.JobID)
	return created
}

func jobAs(t *testing.T, f *fixture, jobID, token string) (jobView, string) {
	t.Helper()
	resp, data := f.do(t, http.MethodGet, "/api/jobs/"+jobID, token, "", nil)
	var view jobView
	if err := json.Unmarshal(data, &view); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %s %v", resp.StatusCode, data, err)
	}
	return view, string(data)
}

func TestPublishingWithSourcesOnlyHidesEvidenceTextFromEveryoneButTheOwner(t *testing.T) {
	f := newFixture(t)
	created := publishWithEvidence(t, f)
	path := "/api/jobs/" + created.JobID + "/visibility"
	for _, bad := range []string{`{"visibility":"public","evidence":"none"}`, `{"visibility":"public","evidence":""}`, `{"evidence":"sources"}`} {
		if resp, _ := f.postJSON(t, path, created.OwnerToken, bad); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, resp.StatusCode)
		}
	}
	if view, _ := jobAs(t, f, created.JobID, created.OwnerToken); view.Visibility != store.VisibilityPrivate || view.Evidence != store.EvidenceFull {
		t.Fatalf("a rejected request changed the job: %+v", view)
	}
	resp, data := f.postJSON(t, path, created.OwnerToken, `{"visibility":"public","evidence":"sources"}`)
	var published jobView
	if err := json.Unmarshal(data, &published); err != nil || resp.StatusCode != http.StatusOK || published.Evidence != store.EvidenceSources || published.Visibility != store.VisibilityPublic {
		t.Fatalf("%d %s %v", resp.StatusCode, data, err)
	}
	if !strings.Contains(string(data), quotedCode[:12]) {
		t.Fatalf("the owner must keep the evidence text: %s", data)
	}

	public, raw := jobAs(t, f, created.JobID, "")
	if strings.Contains(raw, `"detail"`) || public.Evidence != store.EvidenceSources {
		t.Fatalf("anonymous view carries evidence text: %s", raw)
	}
	if got := public.Findings[0]; got.Label != "tracking endpoint" || got.Summary != "posts events" || got.Evidence[0].Source != "a.b.Tracker#send" || got.Evidence[0].Origin == nil {
		t.Fatalf("anonymous view lost what stays public: %+v", got)
	}
	if public.Report != "" || published.Report != "r" {
		t.Fatalf("the raw report can quote code too, so only the owner keeps it: public %q, owner %q", public.Report, published.Report)
	}
	if len(public.Endpoints) != 1 || public.Endpoints[0].Host != "api.example.org" {
		t.Fatalf("endpoints are still read from the full text: %+v", public.Endpoints)
	}
	stranger := strings.Repeat("ab", ownerTokenBytes)
	if _, raw := jobAs(t, f, created.JobID, stranger); strings.Contains(raw, `"detail"`) {
		t.Fatalf("another owner sees evidence text: %s", raw)
	}
	withStream(t, f, created.JobID, "", "", func(events <-chan sse, code int) {
		if code != http.StatusOK {
			t.Fatalf("stream %d", code)
		}
		if got := next(t, events, "finding"); strings.Contains(got.data, `"detail"`) || !strings.Contains(got.data, "a.b.Tracker#send") {
			t.Fatalf("anonymous stream carries evidence text: %s", got.data)
		}
	})
	withStream(t, f, created.JobID, created.OwnerToken, "", func(events <-chan sse, _ int) {
		if got := next(t, events, "finding"); !strings.Contains(got.data, `"detail"`) {
			t.Fatalf("owner stream lost evidence text: %s", got.data)
		}
	})

	if resp, _ := f.postJSON(t, path, created.OwnerToken, `{"visibility":"public"}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("republish: %d", resp.StatusCode)
	}
	if _, raw := jobAs(t, f, created.JobID, ""); strings.Contains(raw, `"detail"`) {
		t.Fatalf("leaving evidence out of the request must keep the setting: %s", raw)
	}
	if resp, _ := f.postJSON(t, path, created.OwnerToken, `{"visibility":"public","evidence":"full"}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("publish in full: %d", resp.StatusCode)
	}
	if public, _ := jobAs(t, f, created.JobID, ""); public.Findings[0].Evidence[0].Detail != quotedCode || public.Evidence != store.EvidenceFull || public.Report != "r" {
		t.Fatalf("full publication must show the evidence text: %+v", public)
	}
}

func TestEvidenceSettingIsRefusedWhereVisibilityIs(t *testing.T) {
	f := newFixture(t)
	created := f.upload(t, "")
	path := "/api/jobs/" + created.JobID + "/visibility"
	if resp, _ := f.postJSON(t, path, created.OwnerToken, `{"visibility":"public","evidence":"sources"}`); resp.StatusCode != http.StatusConflict {
		t.Fatalf("published unfinished job: %d", resp.StatusCode)
	}
	if view, _ := jobAs(t, f, created.JobID, created.OwnerToken); view.Evidence != store.EvidenceFull {
		t.Fatalf("a refused publication changed the evidence setting: %+v", view)
	}
	if resp, _ := f.postJSON(t, path, "", `{"visibility":"private","evidence":"sources"}`); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("anonymous changed the evidence setting: %d", resp.StatusCode)
	}
	if resp, _ := f.postJSON(t, path, created.OwnerToken, `{"visibility":"private","evidence":"sources"}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("an owner may choose before publishing: %d", resp.StatusCode)
	}
	if view, _ := jobAs(t, f, created.JobID, created.OwnerToken); view.Evidence != store.EvidenceSources {
		t.Fatalf("%+v", view)
	}
}
