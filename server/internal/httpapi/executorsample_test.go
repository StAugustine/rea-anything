package httpapi

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"rea-anything/server/internal/executor"
)

var sampleTestToken = strings.Repeat("t", 40)

func TestExecutorsFetchSamplesOnlyWithTheSampleKeyAndASignedLink(t *testing.T) {
	f := newFixture(t)
	created := f.upload(t, "")
	job, err := f.api.Store.GetJob(context.Background(), created.JobID)
	if err != nil {
		t.Fatal(err)
	}
	key := executor.SampleKey(sampleTestToken)
	link := strings.TrimPrefix(executor.SampleLink(f.server.URL, key, job.UploadID, time.Now().Add(5*time.Minute)), f.server.URL)
	if resp, _ := f.do(t, http.MethodGet, link, key, "", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("the route must stay closed without a configured key: %d", resp.StatusCode)
	}
	f.api.ExecutorSampleKey = key
	resp, data := f.do(t, http.MethodGet, link, key, "", nil)
	if resp.StatusCode != http.StatusOK || string(data) != string(apk(t)) {
		t.Fatalf("%d, %d bytes", resp.StatusCode, len(data))
	}
	if resp, _ := f.do(t, http.MethodGet, link, "", "", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("no key: %d", resp.StatusCode)
	}
	if resp, _ := f.do(t, http.MethodGet, link, sampleTestToken, "", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("the gateway token is not the sample key: %d", resp.StatusCode)
	}
	if resp, _ := f.do(t, http.MethodGet, link, created.OwnerToken, "", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("an owner token is not the sample key: %d", resp.StatusCode)
	}
	forged := link[:len(link)-4] + "0000"
	if resp, _ := f.do(t, http.MethodGet, forged, key, "", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("forged signature: %d", resp.StatusCode)
	}
	expired := strings.TrimPrefix(executor.SampleLink(f.server.URL, key, job.UploadID, time.Now().Add(-time.Second)), f.server.URL)
	if resp, _ := f.do(t, http.MethodGet, expired, key, "", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expired link: %d", resp.StatusCode)
	}
}

func TestAnExecutorCanResumeASampleDownload(t *testing.T) {
	f := newFixture(t)
	created := f.upload(t, "")
	job, err := f.api.Store.GetJob(context.Background(), created.JobID)
	if err != nil {
		t.Fatal(err)
	}
	key := executor.SampleKey(sampleTestToken)
	f.api.ExecutorSampleKey = key
	whole := apk(t)
	req, err := http.NewRequest(http.MethodGet, executor.SampleLink(f.server.URL, key, job.UploadID, time.Now().Add(5*time.Minute)), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Range", "bytes=10-")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	rest, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	want := "bytes 10-" + strconv.Itoa(len(whole)-1) + "/" + strconv.Itoa(len(whole))
	if resp.StatusCode != http.StatusPartialContent || resp.Header.Get("Content-Range") != want || string(rest) != string(whole[10:]) {
		t.Fatalf("%d %q, %d bytes", resp.StatusCode, resp.Header.Get("Content-Range"), len(rest))
	}
}
