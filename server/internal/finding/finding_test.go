package finding

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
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

func sourceList(t *testing.T, relative, pattern string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", relative))
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile(pattern).FindSubmatch(data)
	if block == nil {
		t.Fatalf("%s: category list not found", relative)
	}
	var names []string
	for _, quoted := range regexp.MustCompile(`"([a-z_]+)"`).FindAllSubmatch(block[1], -1) {
		names = append(names, string(quoted[1]))
	}
	return names
}

func TestCategoriesAreTheSameEverywhere(t *testing.T) {
	want := strings.Join(categories, ",")
	lists := map[string][]string{
		"mcp-findings/finding.go": sourceList(t, "mcp-findings/finding.go", `categories\s*=\s*\[\]string\{([^}]*)\}`),
		"web/src/lib/types.ts":    sourceList(t, "web/src/lib/types.ts", `export const categories = \[([^\]]*)\]`),
	}
	for file, names := range lists {
		if got := strings.Join(names, ","); got != want {
			t.Errorf("%s lists %s, the server validates %s", file, got, want)
		}
	}
	for file, pattern := range map[string]string{
		"web/src/lib/clusters.ts": `(?s)const trioOfCategory: Record<Category, Trio> = \{(.*?)\};`,
		"web/src/lib/format.ts":   `(?s)const categoryNames: Record<Category, string> = \{(.*?)\};`,
	} {
		data, err := os.ReadFile(filepath.Join("..", "..", "..", file))
		if err != nil {
			t.Fatal(err)
		}
		block := regexp.MustCompile(pattern).FindSubmatch(data)
		if block == nil {
			t.Fatalf("%s: table not found", file)
		}
		for _, category := range categories {
			if !regexp.MustCompile(`(?m)^\s*` + category + `:`).Match(block[1]) {
				t.Errorf("%s has no entry for %s", file, category)
			}
		}
	}
	profiles, err := filepath.Glob(filepath.Join("..", "..", "..", "runner", "profiles", "*", "AGENTS.md"))
	if err != nil || len(profiles) == 0 {
		t.Fatalf("%v %v", profiles, err)
	}
	for _, path := range profiles {
		conventions, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, category := range categories {
			if !strings.Contains(string(conventions), "`"+category+"`") {
				t.Errorf("%s does not tell the model about %s", path, category)
			}
		}
	}
}

func TestNewCategoriesAreAccepted(t *testing.T) {
	for _, category := range []string{"system_api", "signature", "persistence", "install_script", "packer"} {
		raw := `{"category":"` + category + `","label":"l","summary":"s","evidence":[{"source":"x"}],"confidence":"observed"}`
		if _, err := Parse(json.RawMessage(raw)); err != nil {
			t.Errorf("%s: %v", category, err)
		}
	}
}

func withLimitations(list string) json.RawMessage {
	return json.RawMessage(strings.TrimSuffix(strings.TrimSpace(validOverview), "}") + `,"limitations":` + list + `}`)
}

func TestOverviewLimitations(t *testing.T) {
	plain, err := ParseOverview(json.RawMessage(validOverview))
	if err != nil || plain.Limitations != nil {
		t.Fatalf("an overview without limitations: %+v %v", plain, err)
	}
	encoded, err := json.Marshal(plain)
	if err != nil || strings.Contains(string(encoded), "limitations") {
		t.Fatalf("empty limitations were stored: %s %v", encoded, err)
	}
	got, err := ParseOverview(withLimitations(`[{"kind":"packed","detail":"  classes.dex only holds a loader stub  "},{"kind":"obfuscated","detail":"names are single letters"}]`))
	if err != nil || len(got.Limitations) != 2 || got.Limitations[0].Kind != "packed" || got.Limitations[0].Detail != "classes.dex only holds a loader stub" {
		t.Fatalf("%+v %v", got, err)
	}
	for name, list := range map[string]string{
		"unknown kind":   `[{"kind":"cracked","detail":"x"}]`,
		"missing detail": `[{"kind":"packed"}]`,
		"blank detail":   `[{"kind":"packed","detail":"   "}]`,
		"long detail":    `[{"kind":"packed","detail":"` + strings.Repeat("x", 301) + `"}]`,
		"extra field":    `[{"kind":"packed","detail":"x","severity":"high"}]`,
		"too many":       `[{"kind":"packed","detail":"a"},{"kind":"packed","detail":"b"},{"kind":"packed","detail":"c"},{"kind":"packed","detail":"d"},{"kind":"packed","detail":"e"}]`,
		"not a list":     `"packed"`,
	} {
		if _, err := ParseOverview(withLimitations(list)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
