package profile

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"rea-anything/server/internal/filekind"
)

var (
	allowLine    = regexp.MustCompile(`(?m)^\s*- -allow\n\s*- (\S+)$`)
	rootLine     = regexp.MustCompile(`(?m)^\s*- -path-root\n\s*- /in\n\s*- --$`)
	familiesLine = regexp.MustCompile(`(?m)^\s*REA_MCP_TOOL_FAMILIES: (\S+)$`)
	executing    = regexp.MustCompile(`capture|debug|launch|attach|observe|execute|adb|frida|gdb|lldb|cutter|jeb|install|update|setup|extract_|annotate|^export_|^import_|^set_|^unset_|^update_|^record_|decompile_all|build_computer`)
)

func runnerProfiles(t *testing.T) string {
	t.Helper()
	return filepath.Join("..", "..", "..", "runner", "profiles")
}

func TestEveryProfileMatchesTheFilesShippedInTheRunnerImage(t *testing.T) {
	for _, kind := range Kinds() {
		p, _ := For(kind)
		if !filekind.Known(kind) || p.Kind != filekind.Kind(kind) {
			t.Errorf("%s: profile kind %q", kind, p.Kind)
		}
		dir := filepath.Join(runnerProfiles(t), kind)
		patch, err := os.ReadFile(filepath.Join(dir, toolPatch))
		if err != nil {
			t.Errorf("%s: %v", kind, err)
			continue
		}
		allowed := allowLine.FindSubmatch(patch)
		if allowed == nil || string(allowed[1]) != strings.Join(p.Tools, ",") {
			t.Errorf("%s: the image allows %q, the server expects %q", kind, allowed, strings.Join(p.Tools, ","))
		}
		if !rootLine.Match(patch) {
			t.Errorf("%s: the gate does not confine path arguments to /in", kind)
		}
		families := familiesLine.FindSubmatch(patch)
		if families == nil || string(families[1]) != p.ToolFamilies {
			t.Errorf("%s: the image enables families %q, the server expects %q", kind, families, p.ToolFamilies)
		}
		conventions, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
		if err != nil || !strings.Contains(string(conventions), "Static analysis only") {
			t.Errorf("%s: conventions are missing the static-only boundary: %v", kind, err)
		}
		if !strings.Contains(p.Task, p.SampleTarget) || !strings.HasPrefix(p.SampleTarget, "/in/") {
			t.Errorf("%s: task %q does not point at %q", kind, p.Task, p.SampleTarget)
		}
	}
}

func TestProfilesOnlyAllowStaticTools(t *testing.T) {
	for _, kind := range Kinds() {
		p, _ := For(kind)
		if len(p.Tools) == 0 {
			t.Errorf("%s: no tools", kind)
		}
		for _, tool := range p.Tools {
			if executing.MatchString(tool) {
				t.Errorf("%s: %s looks like a tool that runs, modifies or reaches outside the sample", kind, tool)
			}
		}
	}
}

func TestEveryShippedProfileIsKnownToTheServer(t *testing.T) {
	entries, err := os.ReadDir(runnerProfiles(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if _, ok := For(entry.Name()); !ok {
			t.Errorf("runner/profiles/%s has no server profile", entry.Name())
		}
	}
}

func TestCommandAndCoverage(t *testing.T) {
	p, ok := For("apk")
	if !ok {
		t.Fatal("no apk profile")
	}
	want := "dsh --profile headless --patch /etc/runner/dsh.patch.yml --patch /etc/runner/profiles/apk/tools.patch.yml --json " + p.Task
	if got := strings.Join(p.Command(), " "); got != want {
		t.Fatalf("%q", got)
	}
	if p.Directory() != "/etc/runner/profiles/apk" {
		t.Fatalf("%q", p.Directory())
	}
	if _, ok := For("dmg"); ok {
		t.Fatal("dmg has a profile before it was added on purpose")
	}
	if missing := Covers(filekind.NewSet(filekind.APK)); len(missing) != 0 {
		t.Fatalf("%v", missing)
	}
	if missing := Covers(filekind.NewSet(filekind.APK, filekind.MSI, filekind.DMG)); strings.Join(missing, ",") != "dmg,msi" {
		t.Fatalf("%v", missing)
	}
}

func TestStaticToolCheckCatchesTheToolsThatMustNeverBeAllowed(t *testing.T) {
	for _, tool := range []string{
		"capture_process_scenario", "debug_with_gdb", "start_build_computer", "act_on_build_computer", "set_address_name",
		"unset_bookmark", "extract_artifact", "decompile_all", "export_evidence_bundle", "import_evidence_bundle",
		"update_analysis_settings", "execute_rizin_command", "observe_native_ui", "record_unknown", "cutter_command",
	} {
		if !executing.MatchString(tool) {
			t.Errorf("%s would pass the static-tool check", tool)
		}
	}
	for _, tool := range []string{"inspect_native_exports", "inspect_pe_imports", "search_strings", "open_binary", "analyze_function"} {
		if executing.MatchString(tool) {
			t.Errorf("%s is static but would be refused", tool)
		}
	}
}
