package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"rea-anything/server/internal/store"
	"rea-anything/server/internal/upload"
)

type fixture struct {
	api    *API
	server *httptest.Server
	dir    string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	root := t.TempDir()
	db, err := store.Open(context.Background(), filepath.Join(root, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "uploads")
	api := &API{
		Store:   db,
		Uploads: &upload.Service{Store: db, Dir: dir, MaxBytes: 64 << 10, TTL: time.Hour, Now: time.Now},
		Log:     log.New(io.Discard, "", 0),
		Now:     time.Now,
		Events:  EventSettings{Poll: 10 * time.Millisecond, Heartbeat: 50 * time.Millisecond, MaxStream: 10 * time.Second},
	}
	mux := http.NewServeMux()
	api.Routes(mux)
	server := httptest.NewServer(mux)
	t.Cleanup(func() {
		server.Close()
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return &fixture{api: api, server: server, dir: dir}
}

func apk(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, name := range []string{"AndroidManifest.xml", "classes.dex"} {
		if _, err := writer.Create(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

type reply struct {
	StatusCode int
	cookies    []*http.Cookie
}

func (r reply) Cookies() []*http.Cookie { return r.cookies }

func (f *fixture) do(t *testing.T, method, path, token, contentType string, body io.Reader) (reply, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, f.server.URL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data, readErr := io.ReadAll(resp.Body)
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if readErr != nil {
		t.Fatal(readErr)
	}
	return reply{StatusCode: resp.StatusCode, cookies: resp.Cookies()}, data
}

func (f *fixture) post(t *testing.T, token, field, filename string, content []byte) (reply, []byte) {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("note", "ignored"); err != nil {
		t.Fatal(err)
	}
	part, err := form.CreateFormFile(field, filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	return f.do(t, http.MethodPost, "/api/uploads", token, form.FormDataContentType(), &body)
}

func (f *fixture) upload(t *testing.T, token string) createdView {
	t.Helper()
	resp, data := f.post(t, token, "file", "app.apk", apk(t))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("%d %s", resp.StatusCode, data)
	}
	var created createdView
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	return created
}

func (f *fixture) stored(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir(f.dir)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func TestUploadIssuesOwnerAndQueuesJob(t *testing.T) {
	f := newFixture(t)
	resp, data := f.post(t, "", "file", "app.apk", apk(t))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("%d %s", resp.StatusCode, data)
	}
	var created createdView
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	if !validToken(created.OwnerToken) || created.JobID == "" || created.Upload.Kind != "apk" || len(created.Upload.SHA256) != 64 {
		t.Fatalf("%+v", created)
	}
	cookies := resp.Cookies()
	if len(cookies) != 1 || cookies[0].Value != created.OwnerToken || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookies %+v", cookies)
	}
	if strings.Contains(string(data), f.dir) {
		t.Fatalf("response leaks storage path: %s", data)
	}

	resp, data = f.do(t, http.MethodGet, "/api/jobs/"+created.JobID, created.OwnerToken, "", nil)
	var job jobView
	if err := json.Unmarshal(data, &job); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %s %v", resp.StatusCode, data, err)
	}
	if job.Status != store.StatusQueued || job.Visibility != store.VisibilityPrivate || job.QueuePosition != 1 || job.Findings == nil {
		t.Fatalf("%+v", job)
	}
}

func TestSecondUploadReusesOwnerAndQueuesBehind(t *testing.T) {
	f := newFixture(t)
	first := f.upload(t, "")
	second := f.upload(t, first.OwnerToken)
	if second.OwnerToken != "" {
		t.Fatalf("token reissued: %+v", second)
	}
	_, data := f.do(t, http.MethodGet, "/api/jobs/"+second.JobID, first.OwnerToken, "", nil)
	var job jobView
	if err := json.Unmarshal(data, &job); err != nil || job.QueuePosition != 2 {
		t.Fatalf("%s %v", data, err)
	}
}

func TestPrivateJobIsHiddenFromOthers(t *testing.T) {
	f := newFixture(t)
	created := f.upload(t, "")
	stranger := strings.Repeat("ab", ownerTokenBytes)
	for name, token := range map[string]string{"anonymous": "", "stranger": stranger, "malformed": "not-a-token"} {
		resp, _ := f.do(t, http.MethodGet, "/api/jobs/"+created.JobID, token, "", nil)
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s: status %d", name, resp.StatusCode)
		}
	}
	resp, _ := f.do(t, http.MethodGet, "/api/jobs/unknown", created.OwnerToken, "", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown job: %d", resp.StatusCode)
	}
}

func TestPublicJobIsReadableByAnyone(t *testing.T) {
	f := newFixture(t)
	created := f.upload(t, "")
	ctx := context.Background()
	if _, err := f.api.Store.ClaimNextJob(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Store.FinishJob(ctx, created.JobID, store.Result{Status: store.StatusCompleted, Report: "done"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Store.SetVisibility(ctx, created.JobID, ownerID(created.OwnerToken), store.VisibilityPublic); err != nil {
		t.Fatal(err)
	}
	resp, data := f.do(t, http.MethodGet, "/api/jobs/"+created.JobID, "", "", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(data), `"report":"done"`) {
		t.Fatalf("%d %s", resp.StatusCode, data)
	}
}

func TestRejectedUploads(t *testing.T) {
	f := newFixture(t)
	cases := map[string]struct {
		field   string
		content []byte
		status  int
	}{
		"not an apk":  {"file", []byte("plain text"), http.StatusUnsupportedMediaType},
		"empty":       {"file", nil, http.StatusBadRequest},
		"wrong field": {"document", apk(t), http.StatusBadRequest},
		"too large":   {"file", bytes.Repeat([]byte("a"), 3<<20), http.StatusRequestEntityTooLarge},
		"just over":   {"file", bytes.Repeat([]byte("a"), (64<<10)+1), http.StatusRequestEntityTooLarge},
	}
	for name, tc := range cases {
		resp, data := f.post(t, "", tc.field, "x.apk", tc.content)
		if resp.StatusCode != tc.status {
			t.Errorf("%s: status %d %s", name, resp.StatusCode, data)
		}
	}
	resp, _ := f.do(t, http.MethodPost, "/api/uploads", "", "application/json", strings.NewReader(`{}`))
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("non-multipart: %d", resp.StatusCode)
	}
	if n := f.stored(t); n != 0 {
		t.Errorf("%d files left after rejected uploads", n)
	}
}
