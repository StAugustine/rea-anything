package appid

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

var (
	fingerprintA = strings.Repeat("a1", 32)
	fingerprintB = strings.Repeat("b2", 32)
)

func said(t *testing.T, fields map[string]any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestSamePackageMergesOnlyUnderTheSameVerifiedKey(t *testing.T) {
	accept := func(job string, fields map[string]any) App {
		app, err := Accept(said(t, fields), job)
		if err != nil {
			t.Fatal(err)
		}
		return app
	}
	first := accept("job1", map[string]any{"platform": "android", "identifier": "org.example.app", "version": "1.2", "build": "12", "signer": fingerprintA, "verified": true})
	newer := accept("job2", map[string]any{"platform": "android", "identifier": "org.example.app", "version": "1.3", "build": "13", "signer": fingerprintA, "verified": true})
	other := accept("job3", map[string]any{"platform": "android", "identifier": "org.example.app", "signer": fingerprintB, "verified": true})
	unsigned := accept("job4", map[string]any{"platform": "android", "identifier": "org.example.app", "unverified": "no_v2_signature"})
	unsignedAgain := accept("job5", map[string]any{"platform": "android", "identifier": "org.example.app", "unverified": "mismatch"})
	if first.Key != newer.Key {
		t.Fatal("two versions under one verified key are one app")
	}
	keys := map[string]bool{first.Key: true, other.Key: true, unsigned.Key: true, unsignedAgain.Key: true}
	if len(keys) != 4 {
		t.Fatalf("the same package under another key, or unverified, never merges: %v", keys)
	}
	if unsigned.Verified || unsigned.Signer != "" || !strings.HasPrefix(unsigned.Key, "unverified:") {
		t.Fatalf("%+v", unsigned)
	}
}

func TestIOSIsAlwaysAClaim(t *testing.T) {
	app, err := Accept(said(t, map[string]any{"platform": "ios", "identifier": "app.ish.iSH", "version": "1.3.2", "build": "494", "team": "CK5SXRTBR7", "unverified": "not_checked"}), "job1")
	if err != nil || app.Verified || app.Key != "unverified:job1" || app.Team != "CK5SXRTBR7" {
		t.Fatalf("%+v %v", app, err)
	}
	again, err := Accept(said(t, map[string]any{"platform": "ios", "identifier": "app.ish.iSH", "team": "CK5SXRTBR7"}), "job2")
	if err != nil || again.Key == app.Key {
		t.Fatalf("two uploads claiming one bundle and team stay apart: %+v %v", again, err)
	}
	odd, err := Accept(said(t, map[string]any{"platform": "ios", "identifier": "app.ish.iSH", "team": "<b>team</b>"}), "job3")
	if err != nil || odd.Team != "" {
		t.Fatalf("a team that does not look like one is dropped: %+v %v", odd, err)
	}
}

func TestWhatDoesNotFitIsRejectedOrDropped(t *testing.T) {
	for name, fields := range map[string]map[string]any{
		"unknown platform":            {"platform": "windows", "identifier": "org.example.app"},
		"no platform":                 {"identifier": "org.example.app"},
		"path as package":             {"platform": "android", "identifier": "../../etc/passwd"},
		"markup as package":           {"platform": "android", "identifier": "org.<script>.app"},
		"one segment":                 {"platform": "android", "identifier": "app"},
		"verified without a signer":   {"platform": "android", "identifier": "org.example.app", "verified": true},
		"signer without verification": {"platform": "android", "identifier": "org.example.app", "signer": fingerprintA},
		"signer that is not a digest": {"platform": "android", "identifier": "org.example.app", "signer": "CN=Someone", "verified": true},
		"uppercase digest":            {"platform": "android", "identifier": "org.example.app", "signer": strings.ToUpper(fingerprintA), "verified": true},
		"ios claiming verification":   {"platform": "ios", "identifier": "app.ish.iSH", "signer": fingerprintA, "verified": true},
		"ios with a signer":           {"platform": "ios", "identifier": "app.ish.iSH", "signer": fingerprintA},
		"bundle with a slash":         {"platform": "ios", "identifier": "app/ish"},
	} {
		if app, err := Accept(said(t, fields), "job"); !errors.Is(err, ErrRejected) {
			t.Fatalf("%s: %+v %v", name, app, err)
		}
	}
	for name, raw := range map[string]json.RawMessage{"empty": nil, "not json": json.RawMessage(`{`), "an array": json.RawMessage(`[]`), "huge": json.RawMessage(`{"platform":"android","identifier":"` + strings.Repeat("a", 5000) + `"}`)} {
		if app, err := Accept(raw, "job"); !errors.Is(err, ErrRejected) {
			t.Fatalf("%s: %+v %v", name, app, err)
		}
	}
	app, err := Accept(said(t, map[string]any{"platform": "android", "identifier": "org.example.app", "version": "1.0\u202egpj", "build": strings.Repeat("9", 100)}), "job")
	if err != nil || app.Version != "" || app.Build != "" {
		t.Fatalf("a version with hidden characters or an overlong build is dropped, the identity stays: %+v %v", app, err)
	}
}
