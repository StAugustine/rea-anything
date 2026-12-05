package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"rea-anything/server/internal/estimate"
)

type publicQueue struct {
	Queued            int `json:"queued"`
	Running           int `json:"running"`
	WaitSeconds       int `json:"wait_seconds"`
	OwnKeyWaitSeconds int `json:"own_key_wait_seconds"`
}

func readPublicQueue(t *testing.T, f *fixture) (publicQueue, string) {
	t.Helper()
	resp, data := f.do(t, http.MethodGet, "/api/queue", "", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", resp.StatusCode, data)
	}
	var queue publicQueue
	if err := json.Unmarshal(data, &queue); err != nil {
		t.Fatalf("%s %v", data, err)
	}
	return queue, string(data)
}

func TestPublicQueueEstimatesTheWaitForANewUploadInEachLane(t *testing.T) {
	f := newFixture(t)
	f.api.WorkerLanes = estimate.Lanes{Platform: 1, User: 1}
	if idle, _ := readPublicQueue(t, f); idle != (publicQueue{}) {
		t.Fatalf("an empty queue means no wait anywhere: %+v", idle)
	}
	f.upload(t, "")
	if _, err := f.api.Store.ClaimNextJob(context.Background(), f.api.Now()); err != nil {
		t.Fatal(err)
	}
	f.upload(t, "")
	busy, raw := readPublicQueue(t, f)
	if busy.Running != 1 || busy.Queued != 1 {
		t.Fatalf("one running and one queued: %+v", busy)
	}
	if busy.WaitSeconds != 270 {
		t.Fatalf("a new platform upload waits for the running job and the queued one: %+v", busy)
	}
	if busy.OwnKeyWaitSeconds != 0 {
		t.Fatalf("the idle own-key lane starts a new upload at once: %+v", busy)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	if got := strings.Join(keys, ","); got != "accepted,links,max_upload_bytes,own_key_wait_seconds,platform,queued,running,wait_seconds" {
		t.Fatalf("the public queue must stay aggregate, with nothing about single jobs: %s", got)
	}
	f.api.WorkerLanes = estimate.Lanes{Platform: 1}
	if shared, _ := readPublicQueue(t, f); shared.OwnKeyWaitSeconds != shared.WaitSeconds {
		t.Fatalf("without its own lane an own-key upload waits like a platform one: %+v", shared)
	}
}
