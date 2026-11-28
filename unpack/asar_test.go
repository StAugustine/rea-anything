package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

type asarFile struct {
	path string
	body string
}

func asarWith(header string, data string) []byte {
	padded := (len(header) + 3) / 4 * 4
	out := make([]byte, 16+padded)
	binary.LittleEndian.PutUint32(out, 4)
	binary.LittleEndian.PutUint32(out[4:], uint32(8+padded))
	binary.LittleEndian.PutUint32(out[8:], uint32(4+padded))
	binary.LittleEndian.PutUint32(out[12:], uint32(len(header)))
	copy(out[16:], header)
	return append(out, data...)
}

func asarOf(t *testing.T, files ...asarFile) []byte {
	t.Helper()
	root := map[string]any{"files": map[string]any{}}
	var data strings.Builder
	for _, file := range files {
		node := root
		parts := strings.Split(file.path, "/")
		for _, part := range parts[:len(parts)-1] {
			children := node["files"].(map[string]any)
			if children[part] == nil {
				children[part] = map[string]any{"files": map[string]any{}}
			}
			node = children[part].(map[string]any)
		}
		node["files"].(map[string]any)[parts[len(parts)-1]] = map[string]any{"size": len(file.body), "offset": fmt.Sprint(data.Len())}
		data.WriteString(file.body)
	}
	header, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	return asarWith(string(header), data.String())
}

func roomy() Limits {
	return Limits{MaxTotalBytes: 8192, MaxFileBytes: 2048, MaxFiles: 16, MaxPathDepth: 6, MaxLayers: 2}
}

func writtenUnder(t *testing.T, root string) string {
	t.Helper()
	var relative []string
	for _, file := range filesUnder(t, root) {
		inside, err := filepath.Rel(root, file)
		if err != nil {
			t.Fatal(err)
		}
		relative = append(relative, filepath.ToSlash(inside))
	}
	return strings.Join(relative, " ")
}

func extractApp(t *testing.T, data []byte, limits Limits) (*App, string, error) {
	t.Helper()
	dir := t.TempDir()
	source := filepath.Join(dir, "app.asar")
	if err := os.WriteFile(source, data, 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "prepared")
	app, err := ExtractApp(source, out, limits)
	return app, out, err
}

func demoApp(t *testing.T) []byte {
	return asarOf(t,
		asarFile{"package.json", `{"name":"demo","version":"1.2.3","main":"src/main.js","dependencies":{"left-pad":"1","@scope/kit":"2"}}`},
		asarFile{"src/main.js", "console.log('main')"},
		asarFile{"src/preload.js", "window.x = 1"},
		asarFile{"node_modules/left-pad/index.js", "module.exports = 1"},
		asarFile{"node_modules/@scope/kit/index.js", "module.exports = 2"},
		asarFile{"node_modules/@scope/kit/lib/more.js", "module.exports = 3"},
		asarFile{"node_modules/left-pad/node_modules/deep/index.js", "module.exports = 4"},
	)
}

func TestExtractsTheAppsOwnCodeAndLeavesModulesOut(t *testing.T) {
	app, out, err := extractApp(t, demoApp(t), roomy())
	if err != nil {
		t.Fatal(err)
	}
	if got := writtenUnder(t, out); got != "app/package.json app/src/main.js app/src/preload.js" {
		t.Fatalf("written: %q", got)
	}
	if body, err := os.ReadFile(filepath.Join(out, "app", "src", "main.js")); err != nil || string(body) != "console.log('main')" {
		t.Fatalf("%q %v", body, err)
	}
	if app.Path != filepath.ToSlash(filepath.Join(out, "app")) || app.Files != 3 || app.ModuleFiles != 4 || strings.Join(app.Modules, " ") != "@scope/kit left-pad" {
		t.Fatalf("%+v", app)
	}
	if app.PackageName != "demo" || app.PackageVersion != "1.2.3" || app.EntryPoint != "src/main.js" {
		t.Fatalf("%+v", app)
	}
	if len(app.Findings) != 2 || app.Findings[0].Category != "identity" || app.Findings[1].Category != "third_party" {
		t.Fatalf("%+v", app.Findings)
	}
	if !strings.Contains(app.Findings[0].Summary, "demo 1.2.3") || !strings.Contains(app.Findings[0].Summary, "没有分析它们的代码") {
		t.Errorf("scope: %q", app.Findings[0].Summary)
	}
	if !strings.Contains(app.Findings[1].Summary, "@scope/kit、left-pad") {
		t.Errorf("modules: %q", app.Findings[1].Summary)
	}
	for _, finding := range app.Findings {
		if finding.Label == "" || utf8.RuneCountInString(finding.Label) > 16 || utf8.RuneCountInString(finding.Summary) > summaryRunes || len(finding.Evidence) != 1 || finding.Confidence != "observed" {
			t.Errorf("%+v", finding)
		}
	}
}

func TestAppWithoutModulesOrManifestStillDescribesItself(t *testing.T) {
	app, _, err := extractApp(t, asarOf(t, asarFile{"index.js", "1"}), roomy())
	if err != nil {
		t.Fatal(err)
	}
	if len(app.Findings) != 1 || app.PackageName != "" || len(app.Modules) != 0 {
		t.Fatalf("%+v", app)
	}
}

func TestFilesKeptOutsideTheArchiveAndLinksAreCountedNotFollowed(t *testing.T) {
	header := `{"files":{"main.js":{"size":1,"offset":"0"},"addon.node":{"size":999999,"unpacked":true},"alias":{"link":"main.js"}}}`
	app, out, err := extractApp(t, asarWith(header, "x"), roomy())
	if err != nil {
		t.Fatal(err)
	}
	if app.StoredOutside != 1 || app.Files != 1 {
		t.Fatalf("%+v", app)
	}
	if got := writtenUnder(t, out); got != "app/main.js" {
		t.Fatalf("written: %q", got)
	}
}

func TestMalformedAndHostileAppArchivesAreRefused(t *testing.T) {
	cases := map[string]struct {
		data []byte
		want error
	}{
		"too short":            {[]byte("abc"), ErrBadASAR},
		"header past the end":  {asarWith(`{"files":{}}`, "")[:20], ErrBadASAR},
		"not a listing":        {asarWith(`{"hello":1}`, ""), ErrBadASAR},
		"not json":             {asarWith(`{"files":`, ""), ErrBadASAR},
		"link out of the app":  {asarWith(`{"files":{"main.js":{"size":1,"offset":"0"},"alias":{"link":"../../etc/passwd"}}}`, "x"), ErrUnsafeLink},
		"parent name":          {asarWith(`{"files":{"..":{"files":{"x.js":{"size":1,"offset":"0"}}}}}`, "x"), ErrUnsafePath},
		"separator in name":    {asarWith(`{"files":{"a/../../x.js":{"size":1,"offset":"0"}}}`, "x"), ErrUnsafePath},
		"data past the end":    {asarWith(`{"files":{"x.js":{"size":50,"offset":"0"}}}`, "x"), ErrBadASAR},
		"negative offset":      {asarWith(`{"files":{"x.js":{"size":1,"offset":"-4"}}}`, "x"), ErrBadASAR},
		"offset not a number":  {asarWith(`{"files":{"x.js":{"size":1,"offset":"zero"}}}`, "x"), ErrBadASAR},
		"no size":              {asarWith(`{"files":{"x.js":{"offset":"0"}}}`, "x"), ErrBadASAR},
		"null entry":           {asarWith(`{"files":{"x.js":null}}`, "x"), ErrUnsafePath},
		"only third-party":     {asarOf(t, asarFile{"node_modules/a/index.js", "1"}), ErrNoProgram},
		"file over the limit":  {asarOf(t, asarFile{"big.js", strings.Repeat("a", 3000)}), ErrFileTooLarge},
		"total over the limit": {asarOf(t, asarFile{"a.js", strings.Repeat("a", 2000)}, asarFile{"b.js", strings.Repeat("b", 2000)}, asarFile{"c.js", strings.Repeat("c", 2000)}, asarFile{"d.js", strings.Repeat("d", 2000)}, asarFile{"e.js", strings.Repeat("e", 2000)}), ErrTotalTooBig},
		"too deep":             {asarOf(t, asarFile{"a/b/c/d/e/f/g/h.js", "1"}), ErrTooDeep},
	}
	for name, c := range cases {
		_, out, err := extractApp(t, c.data, roomy())
		if !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
		if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
			t.Errorf("%s: output was left behind", name)
		}
	}
}

func TestAnAppInsideABundleIsPreparedAsADirectory(t *testing.T) {
	dir := t.TempDir()
	archive := writeArchive(t, dir, "Demo-mac.zip",
		entry{name: "Demo.app/Contents/MacOS/Demo", body: machoBytes(4096)},
		entry{name: "Demo.app/Contents/Resources/app.asar", body: string(demoApp(t))})
	var stdout, stderr bytes.Buffer
	prepared := filepath.Join(dir, "prepared")
	if err := run([]string{"-in", archive, "-out", filepath.Join(dir, "unpacked"), "-choose", "-prepare", prepared, "-expect", KindASAR}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	var printed summary
	if err := json.Unmarshal(stdout.Bytes(), &printed); err != nil {
		t.Fatal(err)
	}
	if printed.Choice.Primary.Kind != KindASAR || printed.Prepared != nil || printed.App == nil || printed.App.Files != 3 {
		t.Fatalf("%+v %+v", printed.Choice.Primary, printed.App)
	}
	if got := writtenUnder(t, prepared); got != "app/package.json app/src/main.js app/src/preload.js" {
		t.Fatalf("prepared: %q", got)
	}
}

func TestAppCommandAnnouncesItsFindingsThenRunsTheAnalysis(t *testing.T) {
	dir := t.TempDir()
	binary := built(t, dir)
	source := filepath.Join(dir, "app.asar")
	if err := os.WriteFile(source, demoApp(t), 0o600); err != nil {
		t.Fatal(err)
	}
	printed, err := exec.Command(binary, "-app", "-in", source, "-out", filepath.Join(dir, "p1"), "--", "echo", "analysis", "starts").Output()
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(printed)), "\n")
	if len(lines) != 5 || lines[4] != "analysis starts" {
		t.Fatalf("%q", printed)
	}
	seen := map[string]bool{}
	for _, line := range []string{lines[0], lines[2]} {
		var call toolEvent
		if err := json.Unmarshal([]byte(line), &call); err != nil || call.Type != "tool_call" || call.Tool != findingTool || call.Input == nil || seen[call.CallID] {
			t.Fatalf("%q %v", line, err)
		}
		seen[call.CallID] = true
	}
	broken := filepath.Join(dir, "broken.asar")
	if err := os.WriteFile(broken, []byte("not an asar at all, just text"), 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(binary, "-app", "-in", broken, "-out", filepath.Join(dir, "p2"), "--", "echo", "must not run").Output()
	var failed failure
	if err == nil || strings.Contains(string(output), "must not run") || json.Unmarshal(output, &failed) != nil || failed.Code != "unsafe" {
		t.Fatalf("%q %v", output, err)
	}
	if err := run([]string{"-app", "-thin", "-in", source, "-out", filepath.Join(dir, "p3")}, &bytes.Buffer{}, &bytes.Buffer{}); !errors.Is(err, errUsage) {
		t.Fatalf("two single-file modes at once: %v", err)
	}
}
