package finding

import (
	"encoding/json"
	"strings"
	"testing"
)

const valid = `{"category":"network","label":"No networking","summary":"No INTERNET permission.","confidence":"observed","evidence":[{"source":"AndroidManifest.xml"}]}`

func TestParseAcceptsValidFinding(t *testing.T) {
	got, err := Parse(json.RawMessage(valid))
	if err != nil {
		t.Fatal(err)
	}
	if got.Category != "network" || got.Label != "No networking" || len(got.Evidence) != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestParseRejectsInvalidFindings(t *testing.T) {
	cases := map[string]string{
		"category":      strings.Replace(valid, `"network"`, `"backdoor"`, 1),
		"confidence":    strings.Replace(valid, `"observed"`, `"sure"`, 1),
		"blank label":   strings.Replace(valid, `"No networking"`, `" "`, 1),
		"long label":    strings.Replace(valid, "No networking", strings.Repeat("x", maxLabelRunes+1), 1),
		"no evidence":   strings.Replace(valid, `[{"source":"AndroidManifest.xml"}]`, `[]`, 1),
		"unknown field": strings.Replace(valid, `{"category"`, `{"extra":1,"category"`, 1),
		"control chars": strings.Replace(valid, "No networking", `No\u0007networking`, 1),
		"trailing":      valid + `{}`,
		"empty":         ``,
	}
	for name, input := range cases {
		if _, err := Parse(json.RawMessage(input)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

const validOverview = `{"app_name":"Level","headline":"Offline bubble level.","structure":{"title":"a","body":"b"},"connections":{"title":"c","body":"d"},"permissions":{"title":"e","body":"f"},"lessons":{"title":"g","body":"h"}}`

func TestParseOverview(t *testing.T) {
	got, err := ParseOverview(json.RawMessage(validOverview))
	if err != nil || got.AppName != "Level" || got.Lessons.Body != "h" {
		t.Fatalf("%+v %v", got, err)
	}
	invalid := map[string]string{
		"missing lens":  strings.Replace(validOverview, `,"lessons":{"title":"g","body":"h"}`, ``, 1),
		"long headline": strings.Replace(validOverview, "Offline bubble level.", strings.Repeat("x", maxHeadlineRunes+1), 1),
		"unknown field": strings.Replace(validOverview, `{"app_name"`, `{"x":1,"app_name"`, 1),
		"empty":         ``,
	}
	for name, input := range invalid {
		if _, err := ParseOverview(json.RawMessage(input)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
