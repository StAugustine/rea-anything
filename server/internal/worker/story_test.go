package worker

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"rea-anything/server/internal/finding"
	"rea-anything/server/internal/store"
)

func findingInput(label, confidence string) string {
	return fmt.Sprintf(`{"category":"network","label":%q,"summary":"s","confidence":%q,"evidence":[{"source":"search_strings"}]}`, label, confidence)
}

const storyOverview = `{"app_name":"Tool","headline":"h","structure":{"title":"a","body":"b"},"connections":{"title":"c","body":"d"},"permissions":{"title":"e","body":"f"},"lessons":{"title":"g","body":"h"},"story":{"headline":"它会联系 ops@example.com","features":[{"title":"扫码登录","body":"显示二维码。","cites":["QR login"]},{"title":"凭空的功能","body":"没有出处。","cites":["no such finding"]}],"secrets":[{"title":"登记电脑","body":"可能登记。","cites":["Device register","qr  LOGIN"]}],"steps":[{"title":"装好","body":"先核对。","undisclosed":true,"cites":["QR login"]}],"knows":[{"subject":"你的电脑","data":"设备信息","holder":"字节跳动","cites":["Device register"]},{"subject":"你","data":"一切","holder":"某处","cites":["missing"]}]}}`

func TestStoryCitesBecomeFindingsWithTheWeakestConfidence(t *testing.T) {
	box := &fakeSandbox{lines: []string{
		call("f1", findingInput("QR login", "observed")), result("f1", "completed"),
		call("f2", findingInput("Device register", "inferred")), result("f2", "completed"),
		overviewCall("o", storyOverview), result("o", "completed"),
		stepEvent, finalEvent,
	}}
	h := newHarness(t, box)
	job := h.runOne(t, "j1")
	if job.Status != store.StatusCompleted {
		t.Fatalf("%+v", job)
	}
	var stored finding.Overview
	if err := json.Unmarshal([]byte(job.Overview), &stored); err != nil {
		t.Fatal(err)
	}
	story := stored.Story
	if story == nil {
		t.Fatalf("story missing: %s", job.Overview)
	}
	if strings.Contains(job.Overview, "ops@example.com") || strings.Contains(job.Overview, `"cites"`) {
		t.Fatalf("story text must be redacted and cites replaced: %s", job.Overview)
	}
	if len(story.Features) != 1 || story.Features[0].Title != "扫码登录" || fmt.Sprint(story.Features[0].Findings) != "[1]" || story.Features[0].Confidence != "observed" {
		t.Fatalf("features %+v", story.Features)
	}
	if len(story.Secrets) != 1 || fmt.Sprint(story.Secrets[0].Findings) != "[1 2]" || story.Secrets[0].Confidence != "inferred" {
		t.Fatalf("a secret citing an inferred finding must be inferred: %+v", story.Secrets)
	}
	if len(story.Steps) != 1 || !story.Steps[0].Undisclosed {
		t.Fatalf("steps %+v", story.Steps)
	}
	if len(story.Knows) != 1 || story.Knows[0].Holder != "字节跳动" || story.Knows[0].Confidence != "inferred" {
		t.Fatalf("knows %+v", story.Knows)
	}
}

func TestStoryWithNothingCitedIsDropped(t *testing.T) {
	index := newFindingIndex()
	story := &finding.Story{Headline: "h", Features: []finding.StoryItem{{Title: "t", Body: "b", Cites: []string{"x"}}}}
	if got := resolveStory(story, index, func(s string) string { return s }); got != nil {
		t.Fatalf("%+v", got)
	}
	if got := resolveStory(nil, index, func(s string) string { return s }); got != nil {
		t.Fatalf("%+v", got)
	}
}

func TestStoryIgnoresUnknownConfidences(t *testing.T) {
	index := newFindingIndex()
	index.add("a", 1, "observed")
	index.add("A", 2, "speculative")
	index.add("b", 3, "weird")
	seqs, confidence := index.resolve([]string{"a", "b", "a"})
	if fmt.Sprint(seqs) != "[1 2 3]" || confidence != "speculative" {
		t.Fatalf("%v %q", seqs, confidence)
	}
	if seqs, confidence := index.resolve([]string{"b"}); seqs != nil || confidence != "" {
		t.Fatalf("a finding without a known confidence cannot vouch for an item: %v %q", seqs, confidence)
	}
}
