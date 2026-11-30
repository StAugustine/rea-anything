package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"rea-anything/server/internal/appid"
	"rea-anything/server/internal/endpoint"
	"rea-anything/server/internal/filekind"
	"rea-anything/server/internal/keys"
	"rea-anything/server/internal/origin"
	"rea-anything/server/internal/queue"
	"rea-anything/server/internal/store"
	"rea-anything/server/internal/upload"
)

type fixture struct {
	api     *API
	server  *httptest.Server
	dir     string
	headers map[string]string
	logs    *strings.Builder
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	root := t.TempDir()
	db, err := store.Open(context.Background(), filepath.Join(root, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "uploads")
	logs := &strings.Builder{}
	sealer, err := keys.NewSealer(strings.Repeat("ab", keys.SecretBytes))
	if err != nil {
		t.Fatal(err)
	}
	api := &API{
		Limiter: &queue.Limiter{Store: db, Limits: queue.Limits{MaxQueued: 50, OwnerActive: 50, OwnerDaily: 50, IPHourly: 500, IPPlatformDaily: 500}, Now: time.Now},
		Sealer:  sealer,
		Store:   db,
		Uploads: &upload.Service{Store: db, Dir: dir, MaxBytes: 64 << 10, Accept: filekind.NewSet(filekind.APK), TTL: time.Hour, Now: time.Now},
		Log:     log.New(logs, "", 0),
		Now:     strictlyIncreasingClock(),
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
	return &fixture{api: api, server: server, dir: dir, logs: logs}
}

func strictlyIncreasingClock() func() time.Time {
	var mu sync.Mutex
	var last time.Time
	return func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		now := time.Now()
		if !now.After(last.Add(time.Millisecond)) {
			now = last.Add(2 * time.Millisecond)
		}
		last = now
		return now
	}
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
	RetryAfter string
	cookies    []*http.Cookie
}

func (r reply) Cookies() []*http.Cookie { return r.cookies }

func (f *fixture) do(t *testing.T, method, path, token, contentType string, body io.Reader) (reply, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, f.server.URL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range f.headers {
		req.Header.Set(name, value)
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
	return reply{StatusCode: resp.StatusCode, RetryAfter: resp.Header.Get("Retry-After"), cookies: resp.Cookies()}, data
}

func (f *fixture) post(t *testing.T, token, field, filename string, content []byte) (reply, []byte) {
	t.Helper()
	return f.postTo(t, "/api/uploads", token, field, filename, content)
}

func (f *fixture) postTo(t *testing.T, path, token, field, filename string, content []byte) (reply, []byte) {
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
	return f.do(t, http.MethodPost, path, token, form.FormDataContentType(), &body)
}

func (f *fixture) upload(t *testing.T, token string) createdView {
	t.Helper()
	resp, data := f.postTo(t, "/api/uploads?rerun=1", token, "file", "app.apk", apk(t))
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

func TestOwnerCookieIsSecureOnlyWhenTheSiteSaysItIsServedOverHTTPS(t *testing.T) {
	for _, secure := range []bool{false, true} {
		f := newFixture(t)
		f.api.SecureCookies = secure
		resp, data := f.post(t, "", "file", "app.apk", apk(t))
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%d %s", resp.StatusCode, data)
		}
		cookies := resp.Cookies()
		if len(cookies) != 1 || cookies[0].Secure != secure {
			t.Fatalf("secure-cookies=%v cookies %+v", secure, cookies)
		}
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

const userKey = "sk-user-supplied-key-0123456789"

func TestUserKeyIsSealedNeverEchoedOrLogged(t *testing.T) {
	f := newFixture(t)
	f.headers = map[string]string{modelKeyHeader: userKey}
	resp, data := f.post(t, "", "file", "app.apk", apk(t))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("%d %s", resp.StatusCode, data)
	}
	var created createdView
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	if created.KeySource != store.KeyUser {
		t.Fatalf("%+v", created)
	}
	if strings.Contains(string(data), userKey) || strings.Contains(f.logs.String(), userKey) {
		t.Fatal("user key echoed or logged")
	}
	sealed, err := f.api.Store.TakeJobKey(context.Background(), created.JobID)
	if err != nil || bytes.Contains(sealed, []byte(userKey)) {
		t.Fatalf("stored key is not sealed: %v", err)
	}
	opened, err := f.api.Sealer.Open(sealed, created.JobID)
	if err != nil || opened != userKey {
		t.Fatalf("%q %v", opened, err)
	}
	_, jobData := f.do(t, http.MethodGet, "/api/jobs/"+created.JobID, created.OwnerToken, "", nil)
	if strings.Contains(string(jobData), userKey) {
		t.Fatal("job view contains the user key")
	}
}

func TestInvalidOrUnsupportedUserKeyIsRejected(t *testing.T) {
	f := newFixture(t)
	f.headers = map[string]string{modelKeyHeader: "short"}
	if resp, _ := f.post(t, "", "file", "app.apk", apk(t)); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("short key: %d", resp.StatusCode)
	}
	f.headers = map[string]string{modelKeyHeader: userKey}
	f.api.Sealer = nil
	if resp, _ := f.post(t, "", "file", "app.apk", apk(t)); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("sealer disabled: %d", resp.StatusCode)
	}
	if n := f.stored(t); n != 0 {
		t.Errorf("%d files stored for rejected keys", n)
	}
}

func TestPlatformKeyUploadsAreRateLimited(t *testing.T) {
	f := newFixture(t)
	f.api.Limiter.Limits = queue.Limits{MaxQueued: 50, OwnerActive: 1, OwnerDaily: 50, IPHourly: 500, IPPlatformDaily: 500}
	first := f.upload(t, "")
	resp, data := f.post(t, first.OwnerToken, "file", "app.apk", apk(t))
	if resp.StatusCode != http.StatusTooManyRequests || resp.RetryAfter == "" {
		t.Fatalf("%d %q %s", resp.StatusCode, resp.RetryAfter, data)
	}
	if n := f.stored(t); n != 1 {
		t.Fatalf("limited upload was stored: %d files", n)
	}
	f.headers = map[string]string{modelKeyHeader: userKey}
	if resp, data := f.post(t, first.OwnerToken, "file", "app.apk", apk(t)); resp.StatusCode != http.StatusCreated {
		t.Fatalf("own-key upload limited: %d %s", resp.StatusCode, data)
	}
}

func TestFreshOwnerTokensShareTheAddressDailyQuota(t *testing.T) {
	f := newFixture(t)
	f.api.Limiter.Limits = queue.Limits{MaxQueued: 50, OwnerActive: 50, OwnerDaily: 50, IPHourly: 500, IPPlatformDaily: 2}
	f.upload(t, "")
	f.upload(t, "")
	resp, data := f.post(t, "", "file", "app.apk", apk(t))
	if resp.StatusCode != http.StatusTooManyRequests || resp.RetryAfter == "" {
		t.Fatalf("third free analysis from one address with a fresh owner: %d %q %s", resp.StatusCode, resp.RetryAfter, data)
	}
	if strings.Contains(string(data), "network") || strings.Contains(string(data), "already") {
		t.Fatalf("reason would be shown as a different limit in the web app: %s", data)
	}
	f.headers = map[string]string{modelKeyHeader: userKey}
	if resp, data := f.post(t, "", "file", "app.apk", apk(t)); resp.StatusCode != http.StatusCreated {
		t.Fatalf("own-key upload limited by the free quota: %d %s", resp.StatusCode, data)
	}
}

func TestAddressLimitAndFullQueue(t *testing.T) {
	f := newFixture(t)
	f.api.Limiter.Limits = queue.Limits{MaxQueued: 50, OwnerActive: 50, OwnerDaily: 50, IPHourly: 2, IPPlatformDaily: 500}
	f.upload(t, "")
	f.upload(t, "")
	if resp, _ := f.post(t, "", "file", "app.apk", apk(t)); resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("third upload from one address: %d", resp.StatusCode)
	}
	f.api.TrustedIPHeader = "CF-Connecting-IP"
	f.api.TrustedProxies = proxies(t, "127.0.0.1")
	f.headers = map[string]string{"CF-Connecting-IP": "203.0.113.77"}
	if resp, data := f.post(t, "", "file", "app.apk", apk(t)); resp.StatusCode != http.StatusCreated {
		t.Fatalf("other address blocked: %d %s", resp.StatusCode, data)
	}
	f.headers = map[string]string{"CF-Connecting-IP": "not-an-address"}
	if resp, _ := f.post(t, "", "file", "app.apk", apk(t)); resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("malformed forwarded address bypassed the limit: %d", resp.StatusCode)
	}

	full := newFixture(t)
	full.api.Limiter.Limits = queue.Limits{MaxQueued: 1, OwnerActive: 50, OwnerDaily: 50, IPHourly: 500, IPPlatformDaily: 500}
	full.upload(t, "")
	if resp, _ := full.post(t, "", "file", "app.apk", apk(t)); resp.StatusCode != http.StatusServiceUnavailable || resp.RetryAfter == "" {
		t.Fatalf("full queue: %d", resp.StatusCode)
	}
}

func (f *fixture) finish(t *testing.T, jobID string) {
	t.Helper()
	ctx := context.Background()
	if _, err := f.api.Store.ClaimNextJob(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Store.SetOverview(ctx, jobID, `{"app_name":"Level","headline":"Offline level."}`); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Store.FinishJob(ctx, jobID, store.Result{Status: store.StatusCompleted, Report: "r"}, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) postJSON(t *testing.T, path, token, body string) (reply, []byte) {
	t.Helper()
	return f.do(t, http.MethodPost, path, token, "application/json", strings.NewReader(body))
}

func TestOwnerPublishesAndPublicViewHidesOwnerDetails(t *testing.T) {
	f := newFixture(t)
	created := f.upload(t, "")
	path := "/api/jobs/" + created.JobID
	if resp, _ := f.postJSON(t, path+"/visibility", created.OwnerToken, `{"visibility":"public"}`); resp.StatusCode != http.StatusConflict {
		t.Fatalf("published unfinished job: %d", resp.StatusCode)
	}
	f.finish(t, created.JobID)
	stranger := strings.Repeat("ab", ownerTokenBytes)
	for name, token := range map[string]string{"anonymous": "", "stranger": stranger} {
		if resp, _ := f.postJSON(t, path+"/visibility", token, `{"visibility":"public"}`); resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s changed visibility: %d", name, resp.StatusCode)
		}
	}
	for _, bad := range []string{`{"visibility":"world"}`, `{}`, `not json`, `{"visibility":"public","extra":1}`} {
		if resp, _ := f.postJSON(t, path+"/visibility", created.OwnerToken, bad); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, resp.StatusCode)
		}
	}
	resp, data := f.postJSON(t, path+"/visibility", created.OwnerToken, `{"visibility":"public"}`)
	var mine jobView
	if err := json.Unmarshal(data, &mine); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %s %v", resp.StatusCode, data, err)
	}
	if mine.Visibility != store.VisibilityPublic || !mine.Mine || mine.Upload.Filename != "app.apk" || mine.KeySource != store.KeyPlatform {
		t.Fatalf("%+v", mine)
	}
	if mine.Upload.ExpiresAt == nil || mine.Upload.ExpiresAt.After(time.Now()) {
		t.Fatalf("the owner is told the original file went when the analysis completed: %+v", mine.Upload)
	}
	_, data = f.do(t, http.MethodGet, path, "", "", nil)
	var public jobView
	if err := json.Unmarshal(data, &public); err != nil {
		t.Fatal(err)
	}
	if public.Mine || public.Upload.Filename != "" || public.Upload.ExpiresAt != nil || public.KeySource != "" || public.Upload.SHA256 == "" || public.Upload.Size == 0 {
		t.Fatalf("public view %+v", public)
	}
	if resp, _ := f.postJSON(t, path+"/visibility", created.OwnerToken, `{"visibility":"private"}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("unpublish: %d", resp.StatusCode)
	}
	if resp, _ := f.do(t, http.MethodGet, path, "", "", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unpublished job still visible: %d", resp.StatusCode)
	}
}

func decodeList(t *testing.T, data []byte) []listingView {
	t.Helper()
	var list listView
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatalf("%s: %v", data, err)
	}
	return list.Jobs
}

func TestPublicAndOwnListings(t *testing.T) {
	f := newFixture(t)
	shared := f.upload(t, "")
	f.finish(t, shared.JobID)
	if resp, _ := f.postJSON(t, "/api/jobs/"+shared.JobID+"/visibility", shared.OwnerToken, `{"visibility":"public"}`); resp.StatusCode != http.StatusOK {
		t.Fatal(resp.StatusCode)
	}
	hidden := f.upload(t, shared.OwnerToken)
	other := f.upload(t, "")

	_, data := f.do(t, http.MethodGet, "/api/public", "", "", nil)
	public := decodeList(t, data)
	if len(public) != 1 || public[0].ID != shared.JobID || public[0].AppName != "Level" || public[0].Headline != "Offline level." || public[0].Categories == nil {
		t.Fatalf("%+v", public)
	}
	if strings.Contains(string(data), "app.apk") || strings.Contains(string(data), hidden.JobID) {
		t.Fatalf("public list leaks private data: %s", data)
	}
	_, data = f.do(t, http.MethodGet, "/api/mine", shared.OwnerToken, "", nil)
	if mine := decodeList(t, data); len(mine) != 2 || mine[0].ID != hidden.JobID {
		t.Fatalf("%+v", mine)
	}
	_, data = f.do(t, http.MethodGet, "/api/mine", other.OwnerToken, "", nil)
	if mine := decodeList(t, data); len(mine) != 1 || mine[0].ID != other.JobID {
		t.Fatalf("%+v", mine)
	}
	_, data = f.do(t, http.MethodGet, "/api/mine", "", "", nil)
	if mine := decodeList(t, data); len(mine) != 0 {
		t.Fatalf("anonymous list %+v", mine)
	}
}

func TestTakedownHidesAndBlocksRepublishing(t *testing.T) {
	f := newFixture(t)
	created := f.upload(t, "")
	path := "/api/jobs/" + created.JobID
	f.finish(t, created.JobID)
	if resp, _ := f.postJSON(t, path+"/visibility", created.OwnerToken, `{"visibility":"public"}`); resp.StatusCode != http.StatusOK {
		t.Fatal(resp.StatusCode)
	}
	if resp, _ := f.postJSON(t, path+"/reports", "", `{"reason":"on-site reports moved to GitHub"}`); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("on-site report endpoint still answers: %d", resp.StatusCode)
	}
	if _, err := f.api.Store.Takedown(context.Background(), created.JobID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if resp, _ := f.do(t, http.MethodGet, path, "", "", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("taken-down job still public: %d", resp.StatusCode)
	}
	if resp, _ := f.postJSON(t, path+"/visibility", created.OwnerToken, `{"visibility":"public"}`); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("republished after takedown: %d", resp.StatusCode)
	}
	_, data := f.do(t, http.MethodGet, path, created.OwnerToken, "", nil)
	var mine jobView
	if err := json.Unmarshal(data, &mine); err != nil || !mine.TakenDown {
		t.Fatalf("%s %v", data, err)
	}
}

func TestQueueDepth(t *testing.T) {
	f := newFixture(t)
	f.upload(t, "")
	f.upload(t, "")
	resp, data := f.do(t, http.MethodGet, "/api/queue", "", "", nil)
	if resp.StatusCode != http.StatusOK || strings.TrimSpace(string(data)) != `{"queued":2,"running":0,"wait_seconds":270,"own_key_wait_seconds":270,"accepted":["apk"],"max_upload_bytes":65536,"links":false}` {
		t.Fatalf("%d %s", resp.StatusCode, data)
	}
}

func TestOwnerDeletesJobAndItsFile(t *testing.T) {
	f := newFixture(t)
	created := f.upload(t, "")
	other := f.upload(t, "")
	path := "/api/jobs/" + created.JobID
	if resp, _ := f.do(t, http.MethodDelete, path, "", "", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("anonymous delete: %d", resp.StatusCode)
	}
	if resp, _ := f.do(t, http.MethodDelete, path, other.OwnerToken, "", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("another owner's delete: %d", resp.StatusCode)
	}
	if _, err := f.api.Store.ClaimNextJob(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if resp, _ := f.do(t, http.MethodDelete, path, created.OwnerToken, "", nil); resp.StatusCode != http.StatusConflict {
		t.Fatalf("delete while running: %d", resp.StatusCode)
	}
	if err := f.api.Store.FinishJob(context.Background(), created.JobID, store.Result{Status: store.StatusCompleted, Report: "r"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := f.stored(t); n != 2 {
		t.Fatalf("stored before delete: %d", n)
	}
	if resp, data := f.do(t, http.MethodDelete, path, created.OwnerToken, "", nil); resp.StatusCode != http.StatusNoContent || len(data) != 0 {
		t.Fatalf("delete: %d %s", resp.StatusCode, data)
	}
	if n := f.stored(t); n != 1 {
		t.Fatalf("stored after delete: %d", n)
	}
	for _, target := range []string{path, path + "/events"} {
		if resp, _ := f.do(t, http.MethodGet, target, created.OwnerToken, "", nil); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%s after delete: %d", target, resp.StatusCode)
		}
	}
	if resp, _ := f.do(t, http.MethodDelete, path, created.OwnerToken, "", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("second delete: %d", resp.StatusCode)
	}
	if resp, data := f.do(t, http.MethodGet, "/api/mine", created.OwnerToken, "", nil); resp.StatusCode != http.StatusOK || strings.Contains(string(data), created.JobID) {
		t.Fatalf("mine after delete: %d %s", resp.StatusCode, data)
	}
	if resp, _ := f.do(t, http.MethodDelete, "/api/jobs/"+other.JobID, other.OwnerToken, "", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete a queued job: %d", resp.StatusCode)
	}
	if n := f.stored(t); n != 0 {
		t.Fatalf("stored at the end: %d", n)
	}
}

func installerWith(overlay string) []byte {
	data := make([]byte, 512)
	copy(data, "MZ")
	data[0x3c] = 128
	copy(data[128:], "PE\x00\x00")
	data[128+6] = 1
	section := data[128+24:]
	copy(section, ".text")
	binary.LittleEndian.PutUint32(section[16:], 64)
	binary.LittleEndian.PutUint32(section[20:], 512)
	return append(append(data, make([]byte, 64)...), overlay...)
}

func TestUnsupportedUploadNamesWhatWasSeenAndWhatIsAccepted(t *testing.T) {
	f := newFixture(t)
	exe := make([]byte, 256)
	copy(exe, "MZ")
	exe[0x3c] = 128
	copy(exe[128:], "PE\x00\x00")
	cases := map[string]struct {
		data []byte
		kind string
	}{
		"windows program": {exe, "pe"},
		"7z archive":      {append([]byte("7z\xbc\xaf\x27\x1c"), make([]byte, 64)...), "7z"},
		"disk image":      {append(make([]byte, 1024), append([]byte("koly"), make([]byte, 508)...)...), "dmg"},
		"msi installer":   {append([]byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1"), make([]byte, 504)...), "msi"},
		"nsis installer":  {installerWith("\x00\x00\x00\x00\xef\xbe\xad\xdeNullsoftInst" + strings.Repeat("d", 32)), "nsis"},
		"inno installer":  {installerWith("zlb\x1a" + strings.Repeat("d", 32)), "inno"},
		"plain text":      {[]byte("plain text"), ""},
	}
	for name, tc := range cases {
		resp, data := f.post(t, "", "file", "setup.apk", tc.data)
		var body errorView
		if err := json.Unmarshal(data, &body); err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusUnsupportedMediaType || body.Kind != tc.kind || len(body.Supported) != 1 || body.Supported[0] != "apk" || !strings.Contains(body.Error, "apk") {
			t.Errorf("%s: %d %+v", name, resp.StatusCode, body)
		}
	}
	if n := f.stored(t); n != 0 {
		t.Fatalf("rejected uploads were kept: %d", n)
	}
	levels := f.formats(t)
	if len(levels) != len(filekind.All()) || levels["apk"] != "full" {
		t.Fatalf("%v", levels)
	}
	for name, tc := range cases {
		if tc.kind != "" && levels[tc.kind] != "unsupported" {
			t.Errorf("%s: the upload was declined but the format table says %q", name, levels[tc.kind])
		}
	}
}

func (f *fixture) formats(t *testing.T) map[string]string {
	t.Helper()
	resp, data := f.do(t, http.MethodGet, "/api/formats", "", "", nil)
	var body struct {
		Formats []struct {
			Kind    string `json:"kind"`
			Support string `json:"support"`
		} `json:"formats"`
		MaxUploadBytes   int64 `json:"max_upload_bytes"`
		UploadTTLSeconds int64 `json:"upload_ttl_seconds"`
	}
	if err := json.Unmarshal(data, &body); err != nil || resp.StatusCode != http.StatusOK || body.MaxUploadBytes <= 0 || body.UploadTTLSeconds != 3600 {
		t.Fatalf("%d %s %v", resp.StatusCode, data, err)
	}
	levels := map[string]string{}
	for _, format := range body.Formats {
		if _, twice := levels[format.Kind]; twice {
			t.Fatalf("%s is listed twice", format.Kind)
		}
		levels[format.Kind] = format.Support
	}
	return levels
}

func TestUploadIsRefusedWhenTheDiskIsNearlyFull(t *testing.T) {
	f := newFixture(t)
	f.api.Uploads.MinFreeBytes = 1 << 30
	f.api.Uploads.FreeBytes = func(string) (int64, error) { return 1 << 20, nil }
	resp, data := f.post(t, "", "file", "app.apk", apk(t))
	var body errorView
	if err := json.Unmarshal(data, &body); err != nil || resp.StatusCode != http.StatusInsufficientStorage || !strings.Contains(body.Error, "storage is nearly full") || resp.RetryAfter == "" {
		t.Fatalf("%d %s %v", resp.StatusCode, data, err)
	}
	if strings.Contains(string(data), "bytes") || f.stored(t) != 0 {
		t.Fatalf("the reply must not describe the disk, and nothing may be stored: %s", data)
	}
	f.api.Uploads.FreeBytes = func(string) (int64, error) { return 1 << 40, nil }
	if resp, data := f.post(t, "", "file", "app.apk", apk(t)); resp.StatusCode != http.StatusCreated {
		t.Fatalf("with room again: %d %s", resp.StatusCode, data)
	}
}

func TestInstallersAreNotAnalyzedAsTheProgramsTheyWrap(t *testing.T) {
	f := newFixture(t)
	f.api.Uploads.Accept = filekind.NewSet(filekind.PE)
	for kind, overlay := range map[string]string{"nsis": "\x00\x00\x00\x00\xef\xbe\xad\xdeNullsoftInst", "inno": "zlb\x1a"} {
		resp, data := f.post(t, "", "file", "setup.exe", installerWith(overlay+strings.Repeat("d", 32)))
		var body errorView
		if err := json.Unmarshal(data, &body); err != nil || resp.StatusCode != http.StatusUnsupportedMediaType || body.Kind != kind {
			t.Errorf("%s: %d %+v %v", kind, resp.StatusCode, body, err)
		}
	}
	if resp, data := f.post(t, "", "file", "tool.exe", installerWith("")); resp.StatusCode != http.StatusCreated {
		t.Fatalf("an ordinary program is still accepted: %d %s", resp.StatusCode, data)
	}
	if levels := f.formats(t); levels["pe"] != "full" || levels["nsis"] != "unsupported" || levels["inno"] != "unsupported" || levels["apk"] != "unsupported" {
		t.Fatalf("the format table must follow what uploads actually get: %v", levels)
	}
}

func TestEvidenceOriginReachesOwnerAndPublicViewsAndOldRowsStayValid(t *testing.T) {
	f := newFixture(t)
	created := f.upload(t, "")
	ctx := context.Background()
	located := store.Finding{Category: "component", Label: "with origin", Summary: "s", Confidence: "observed", CreatedAt: time.Now(), Evidence: []store.Evidence{
		{Source: "a.b.Level#onCreate", Origin: &origin.Origin{Kind: origin.KindClass, Key: "a.b.Level"}},
	}}
	legacy := store.Finding{Category: "component", Label: "stored before origins", Summary: "s", Confidence: "observed", CreatedAt: time.Now(), Evidence: []store.Evidence{{Source: "a.b.Level#onPause"}}}
	for _, item := range []store.Finding{located, legacy} {
		if _, err := f.api.Store.AddFinding(ctx, created.JobID, item); err != nil {
			t.Fatal(err)
		}
	}
	f.finish(t, created.JobID)
	path := "/api/jobs/" + created.JobID
	if resp, _ := f.postJSON(t, path+"/visibility", created.OwnerToken, `{"visibility":"public"}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("publish: %d", resp.StatusCode)
	}
	for name, token := range map[string]string{"owner": created.OwnerToken, "anonymous": ""} {
		resp, data := f.do(t, http.MethodGet, path, token, "", nil)
		var view jobView
		if err := json.Unmarshal(data, &view); err != nil || resp.StatusCode != http.StatusOK || len(view.Findings) != 2 {
			t.Fatalf("%s: %d %s %v", name, resp.StatusCode, data, err)
		}
		if place := view.Findings[0].Evidence[0].Origin; place == nil || place.Kind != origin.KindClass || place.Key != "a.b.Level" {
			t.Errorf("%s: origin missing from the view: %s", name, data)
		}
		if view.Findings[1].Evidence[0].Origin != nil || strings.Count(string(data), `"origin"`) != 1 {
			t.Errorf("%s: a row stored without an origin must not gain one: %s", name, data)
		}
	}
}

func keyPaths(prefix string, value any, into map[string]bool) {
	switch typed := value.(type) {
	case map[string]any:
		for key, inner := range typed {
			path := prefix + "." + key
			into[path] = true
			keyPaths(path, inner, into)
		}
	case []any:
		for _, inner := range typed {
			keyPaths(prefix+"[]", inner, into)
		}
	}
}

func TestInterfaceFixtureHasTheShapeTheAPIServes(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "fixtures", "jobs", "apk-level.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixtureJob struct {
		Report   string          `json:"report"`
		Overview json.RawMessage `json:"overview"`
		Findings []store.Finding `json:"findings"`
		App      json.RawMessage `json:"app"`
	}
	var fixtureShape any
	if err := errors.Join(json.Unmarshal(data, &fixtureJob), json.Unmarshal(data, &fixtureShape)); err != nil {
		t.Fatal(err)
	}

	f := newFixture(t)
	created := f.upload(t, "")
	ctx := context.Background()
	if _, err := f.api.Store.ClaimNextJob(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, item := range fixtureJob.Findings {
		if _, err := f.api.Store.AddFinding(ctx, created.JobID, item); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.api.Store.SetOverview(ctx, created.JobID, string(fixtureJob.Overview)); err != nil {
		t.Fatal(err)
	}
	app, err := appid.Accept(fixtureJob.App, created.JobID)
	if err != nil {
		t.Fatalf("the fixture's app must pass the same validation as one from the prepare step: %v", err)
	}
	if err := f.api.Store.SetJobApp(ctx, created.JobID, app, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Store.FinishJob(ctx, created.JobID, store.Result{Status: store.StatusCompleted, Report: fixtureJob.Report, SpentUSD: 0.01, Steps: 3}, time.Now()); err != nil {
		t.Fatal(err)
	}
	resp, served := f.do(t, http.MethodGet, "/api/jobs/"+created.JobID, created.OwnerToken, "", nil)
	var servedShape any
	if err := json.Unmarshal(served, &servedShape); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %s %v", resp.StatusCode, served, err)
	}
	want, got := map[string]bool{}, map[string]bool{}
	keyPaths("job", fixtureShape, want)
	keyPaths("job", servedShape, got)
	for path := range want {
		if !got[path] {
			t.Errorf("the fixture has %s, the api does not serve it", path)
		}
	}
	for path := range got {
		if !want[path] {
			t.Errorf("the api serves %s, the fixture lacks it", path)
		}
	}
}

func TestOwnListSaysHowEachJobEndedAndThePublicListDoesNot(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	failed := f.upload(t, "")
	if _, err := f.api.Store.ClaimNextJob(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Store.FinishJob(ctx, failed.JobID, store.Result{Status: store.StatusFailed, Error: "the archive contains no program that can be analyzed"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	limited := f.upload(t, failed.OwnerToken)
	if _, err := f.api.Store.ClaimNextJob(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Store.SetOverview(ctx, limited.JobID, `{"app_name":"Packed","headline":"h","limitations":[{"kind":"packed","detail":"d"}]}`); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Store.FinishJob(ctx, limited.JobID, store.Result{Status: store.StatusCompleted, Report: "r"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if resp, _ := f.postJSON(t, "/api/jobs/"+limited.JobID+"/visibility", failed.OwnerToken, `{"visibility":"public"}`); resp.StatusCode != http.StatusOK {
		t.Fatal(resp.StatusCode)
	}

	_, data := f.do(t, http.MethodGet, "/api/mine", failed.OwnerToken, "", nil)
	var mine struct {
		Jobs []struct {
			ID        string `json:"id"`
			Error     string `json:"error"`
			Limited   bool   `json:"limited"`
			TakenDown bool   `json:"taken_down"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(data, &mine); err != nil || len(mine.Jobs) != 2 {
		t.Fatalf("%s %v", data, err)
	}
	byID := map[string]int{mine.Jobs[0].ID: 0, mine.Jobs[1].ID: 1}
	if got := mine.Jobs[byID[failed.JobID]]; got.Error != "the archive contains no program that can be analyzed" || got.Limited {
		t.Fatalf("%+v", got)
	}
	if got := mine.Jobs[byID[limited.JobID]]; got.Error != "" || !got.Limited || got.TakenDown {
		t.Fatalf("%+v", got)
	}

	_, data = f.do(t, http.MethodGet, "/api/public", "", "", nil)
	if strings.Contains(string(data), `"error"`) || strings.Contains(string(data), `"limited"`) || strings.Contains(string(data), `"taken_down"`) {
		t.Fatalf("the public list must not say how a job ended: %s", data)
	}
}

func TestUploadOfAFileWithAPublicMapOffersThatMap(t *testing.T) {
	f := newFixture(t)
	first := f.upload(t, "")
	stranger := func() (reply, createdView) {
		resp, data := f.post(t, "", "file", "same.apk", apk(t))
		var view createdView
		if err := json.Unmarshal(data, &view); err != nil {
			t.Fatalf("%s", data)
		}
		return resp, view
	}
	resp, private := stranger()
	if resp.StatusCode != http.StatusCreated || private.Reused || private.Public || private.JobID == first.JobID {
		t.Fatalf("a private job for the same file must stay invisible to others: %d %+v", resp.StatusCode, private)
	}
	ctx := context.Background()
	f.finish(t, first.JobID)
	if err := f.api.Store.SetVisibility(ctx, first.JobID, ownerID(first.OwnerToken), store.VisibilityPublic); err != nil {
		t.Fatal(err)
	}
	resp, offered := stranger()
	if resp.StatusCode != http.StatusOK || !offered.Reused || !offered.Public || offered.JobID != first.JobID {
		t.Fatalf("%d %+v", resp.StatusCode, offered)
	}
	again, data := f.postTo(t, "/api/uploads?rerun=1", "", "file", "same.apk", apk(t))
	var fresh createdView
	if err := json.Unmarshal(data, &fresh); err != nil || again.StatusCode != http.StatusCreated || fresh.Reused || fresh.JobID == first.JobID {
		t.Fatalf("asking to analyse again starts a new job: %d %s", again.StatusCode, data)
	}
	if _, err := f.api.Store.Takedown(ctx, first.JobID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if resp, hidden := stranger(); resp.StatusCode == http.StatusOK && hidden.Public {
		t.Fatalf("a map that was taken down is never offered: %+v", hidden)
	}
}

func TestKeyCanBeAddedOnlyToOnesOwnQueuedPlatformJob(t *testing.T) {
	f := newFixture(t)
	created := f.upload(t, "")
	path := "/api/jobs/" + created.JobID + "/key"
	if resp, _ := f.do(t, http.MethodPost, path, created.OwnerToken, "", nil); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("without a key: %d", resp.StatusCode)
	}
	f.headers = map[string]string{modelKeyHeader: "short"}
	if resp, _ := f.do(t, http.MethodPost, path, created.OwnerToken, "", nil); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("a malformed key: %d", resp.StatusCode)
	}
	f.headers = map[string]string{modelKeyHeader: userKey}
	stranger := strings.Repeat("ab", ownerTokenBytes)
	for name, token := range map[string]string{"anonymous": "", "stranger": stranger} {
		if resp, _ := f.do(t, http.MethodPost, path, token, "", nil); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%s: %d", name, resp.StatusCode)
		}
	}
	resp, data := f.do(t, http.MethodPost, path, created.OwnerToken, "", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(data), `"key_source":"user"`) {
		t.Fatalf("%d %s", resp.StatusCode, data)
	}
	if strings.Contains(string(data), userKey) || strings.Contains(f.logs.String(), userKey) {
		t.Fatal("user key echoed or logged")
	}
	_, view := f.do(t, http.MethodGet, "/api/jobs/"+created.JobID, created.OwnerToken, "", nil)
	if !strings.Contains(string(view), `"key_source":"user"`) || strings.Contains(string(view), userKey) {
		t.Fatalf("%s", view)
	}
	if again, _ := f.do(t, http.MethodPost, path, created.OwnerToken, "", nil); again.StatusCode != http.StatusConflict {
		t.Fatalf("a job that already has a key: %d", again.StatusCode)
	}
	sealed, err := f.api.Store.TakeJobKey(context.Background(), created.JobID)
	if err != nil || bytes.Contains(sealed, []byte(userKey)) {
		t.Fatalf("stored key is not sealed: %v", err)
	}
	if opened, err := f.api.Sealer.Open(sealed, created.JobID); err != nil || opened != userKey {
		t.Fatalf("%q %v", opened, err)
	}
	f.headers = nil
	running := f.upload(t, "")
	if _, err := f.api.Store.ClaimNextJob(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	f.headers = map[string]string{modelKeyHeader: userKey}
	claimed := created.JobID
	if job, err := f.api.Store.GetJob(context.Background(), running.JobID); err == nil && job.Status == store.StatusRunning {
		claimed = running.JobID
	}
	token := created.OwnerToken
	if claimed == running.JobID {
		token = running.OwnerToken
	}
	if late, _ := f.do(t, http.MethodPost, "/api/jobs/"+claimed+"/key", token, "", nil); late.StatusCode != http.StatusConflict {
		t.Fatalf("a job that has already started: %d", late.StatusCode)
	}
}

func TestEndpointsReachOwnerAndPublicViewsWithPrivateAddressesKept(t *testing.T) {
	f := newFixture(t)
	created := f.upload(t, "")
	ctx := context.Background()
	called := store.Finding{Category: "network", Label: "上传接口", Summary: "POST https://api.vendor.com:8443/upload", Confidence: "observed", CreatedAt: time.Now(),
		Evidence: []store.Evidence{{Source: "a.b.Client#send", Detail: "fallback http://10.20.30.40:8080/debug"}}}
	mentioned := store.Finding{Category: "network", Label: "字符串", Summary: "也出现了 api.vendor.com 与 cdn.vendor.com", Confidence: "inferred", CreatedAt: time.Now(),
		Evidence: []store.Evidence{{Source: "search_strings ://"}}}
	for _, item := range []store.Finding{called, mentioned} {
		if _, err := f.api.Store.AddFinding(ctx, created.JobID, item); err != nil {
			t.Fatal(err)
		}
	}
	f.finish(t, created.JobID)
	path := "/api/jobs/" + created.JobID
	if resp, _ := f.postJSON(t, path+"/visibility", created.OwnerToken, `{"visibility":"public"}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("publish: %d", resp.StatusCode)
	}
	for name, token := range map[string]string{"owner": created.OwnerToken, "anonymous": ""} {
		resp, data := f.do(t, http.MethodGet, path, token, "", nil)
		var view jobView
		if err := json.Unmarshal(data, &view); err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s %v", name, resp.StatusCode, data, err)
		}
		hosts := map[string]endpoint.Endpoint{}
		for _, item := range view.Endpoints {
			hosts[item.Host] = item
		}
		if api := hosts["api.vendor.com"]; api.Confidence != "observed" || len(api.Findings) != 2 || len(api.Ports) != 1 || api.Ports[0] != 8443 {
			t.Errorf("%s: api.vendor.com %+v", name, api)
		}
		if private := hosts["10.20.30.40"]; !private.Private || private.Kind != endpoint.KindIP {
			t.Errorf("%s: a private address must be listed as it is: %+v in %s", name, private, data)
		}
		if cdn := hosts["cdn.vendor.com"]; cdn.Confidence != "inferred" {
			t.Errorf("%s: cdn.vendor.com %+v", name, cdn)
		}
		if len(view.Endpoints) != 3 {
			t.Errorf("%s: %+v", name, view.Endpoints)
		}
	}
}

func TestExportedFixturesListTheEndpointsTheRulesGive(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "..", "web", "fixtures", "jobs", "*.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	for _, path := range paths {
		if strings.HasPrefix(filepath.Base(path), "synth-") {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var job struct {
			Findings  []store.Finding      `json:"findings"`
			Endpoints *[]endpoint.Endpoint `json:"endpoints"`
		}
		if err := json.Unmarshal(data, &job); err != nil {
			t.Fatal(err)
		}
		want, _ := json.Marshal(EndpointsOf(job.Findings))
		got, _ := json.Marshal(job.Endpoints)
		if job.Endpoints == nil || string(got) != string(want) {
			t.Errorf("%s: the fixture lists %s, the rules give %s; run go run ./cmd/fixtureorigins ../web/fixtures/jobs", filepath.Base(path), got, want)
		}
	}
}
