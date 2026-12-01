package executor

import (
	"strings"
	"testing"
	"time"
)

func TestSampleLinksAreBoundToUploadKeyAndTime(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	key := SampleKey(testToken)
	if !ValidSampleKey(key) || strings.Contains(key, testToken) {
		t.Fatalf("the sample key must be a derived 64-hex value: %q", key)
	}
	link := SampleLink("https://rea.example", key, "u1", now.Add(SampleLinkLife))
	parts := strings.Split(strings.TrimPrefix(link, "https://rea.example"+SampleLinkPath), "/")
	if len(parts) != 3 || parts[0] != "u1" {
		t.Fatalf("%q", link)
	}
	if !SampleLinkValid(key, "u1", parts[1], parts[2], now) {
		t.Fatal("a fresh link must be valid")
	}
	cases := map[string]bool{
		"other upload":  SampleLinkValid(key, "u2", parts[1], parts[2], now),
		"other key":     SampleLinkValid(SampleKey(testToken+"x"), "u1", parts[1], parts[2], now),
		"expired":       SampleLinkValid(key, "u1", parts[1], parts[2], now.Add(SampleLinkLife+time.Second)),
		"too far ahead": SampleLinkValid(key, "u1", parts[1], parts[2], now.Add(-time.Minute)),
		"bad signature": SampleLinkValid(key, "u1", parts[1], strings.Repeat("0", 64), now),
		"the token":     SampleLinkValid(testToken, "u1", parts[1], parts[2], now),
	}
	for name, valid := range cases {
		if valid {
			t.Errorf("%s: accepted", name)
		}
	}
}
