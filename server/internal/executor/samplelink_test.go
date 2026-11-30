package executor

import (
	"strings"
	"testing"
	"time"
)

func TestSampleLinksAreBoundToUploadTokenAndTime(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	link := SampleLink("https://rea.example", testToken, "u1", now.Add(SampleLinkLife))
	parts := strings.Split(strings.TrimPrefix(link, "https://rea.example"+SampleLinkPath), "/")
	if len(parts) != 3 || parts[0] != "u1" {
		t.Fatalf("%q", link)
	}
	if !SampleLinkValid(testToken, "u1", parts[1], parts[2], now) {
		t.Fatal("a fresh link must be valid")
	}
	cases := map[string]bool{
		"other upload":  SampleLinkValid(testToken, "u2", parts[1], parts[2], now),
		"other token":   SampleLinkValid(testToken+"x", "u1", parts[1], parts[2], now),
		"expired":       SampleLinkValid(testToken, "u1", parts[1], parts[2], now.Add(SampleLinkLife+time.Second)),
		"too far ahead": SampleLinkValid(testToken, "u1", parts[1], parts[2], now.Add(-time.Minute)),
		"bad signature": SampleLinkValid(testToken, "u1", parts[1], strings.Repeat("0", 64), now),
		"short token":   SampleLinkValid("short", "u1", parts[1], parts[2], now),
	}
	for name, valid := range cases {
		if valid {
			t.Errorf("%s: accepted", name)
		}
	}
}
