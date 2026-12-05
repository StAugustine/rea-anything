package profile

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"rea-anything/server/internal/filekind"
)

var (
	allowLine    = regexp.MustCompile(`(?m)^\s*- -allow\n\s*- (\S+)$`)
	rootLine     = regexp.MustCompile(`(?m)^\s*- -path-root\n\s*- (\S+)\n\s*- --$`)
	requireLine  = regexp.MustCompile(`(?m)^\s*- -require\n\s*- (\S+)$`)
	pageLine     = regexp.MustCompile(`(?m)^\s*- -max-limit\n\s*- "(\d+)"$`)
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
		dir := filepath.Join(runnerProfiles(t), filepath.Base(p.Directory()))
		patch, err := os.ReadFile(filepath.Join(dir, toolPatch))
		if err != nil {
			t.Errorf("%s: %v", kind, err)
			continue
		}
		allowed := allowLine.FindSubmatch(patch)
		if allowed == nil || string(allowed[1]) != strings.Join(p.Tools, ",") {
			t.Errorf("%s: the image allows %q, the server expects %q", kind, allowed, strings.Join(p.Tools, ","))
		}
		root := rootLine.FindSubmatch(patch)
		if root == nil || string(root[1]) != PathRoots {
			t.Errorf("%s: the gate confines paths to %q, the server expects %q", kind, root, PathRoots)
		}
		if !strings.Contains(p.Task, SampleRoot+"/") && !strings.Contains(p.Task, PreparedRoot+"/") {
			t.Errorf("%s: task %q points outside the confined directories", kind, p.Task)
		}
		if strings.Contains(p.Task, PreparedRoot+"/") != slices.Contains(p.Prepare, "-out") {
			t.Errorf("%s: a profile reads the upload directly or a copy its prepare step wrote, not both", kind)
		}
		required, pages := "", "0"
		if found := requireLine.FindSubmatch(patch); found != nil {
			required = string(found[1])
		}
		if found := pageLine.FindSubmatch(patch); found != nil {
			pages = string(found[1])
		}
		if required != strings.Join(p.Require, ",") || pages != strconv.Itoa(p.MaxPageRows) {
			t.Errorf("%s: the image requires %q and caps pages at %s, the server expects %q and %d", kind, required, pages, p.Require, p.MaxPageRows)
		}
		families := familiesLine.FindSubmatch(patch)
		if families == nil || string(families[1]) != p.ToolFamilies {
			t.Errorf("%s: the image enables families %q, the server expects %q", kind, families, p.ToolFamilies)
		}
		conventions, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
		if err != nil || !strings.Contains(string(conventions), "Static analysis only") {
			t.Errorf("%s: conventions are missing the static-only boundary: %v", kind, err)
		}
		if !strings.Contains(string(conventions), "`risk` and `packer` are for things that are there") {
			t.Errorf("%s: conventions let a checked absence be filed as a risk or as packing", kind)
		}
		if !strings.Contains(string(conventions), "write each one in full and exactly as it appears") {
			t.Errorf("%s: conventions do not ask for full network addresses, so the endpoint list loses them", kind)
		}
		for _, field := range []string{"`story`", "`headline`", "`features`", "`secrets`", "`steps`", "`undisclosed`", "`knows`", "`cites`", "Never claim more than the cited findings do"} {
			if !strings.Contains(string(conventions), field) {
				t.Errorf("%s: conventions do not explain %s of the plain-language story", kind, field)
			}
		}
		if !strings.HasPrefix(p.SampleTarget, "/in/") {
			t.Errorf("%s: sample is mounted at %q", kind, p.SampleTarget)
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
	want := "unpack -apk -in /in/sample.apk -- dsh --profile headless --patch /etc/runner/dsh.patch.yml --patch /etc/runner/profiles/apk/tools.patch.yml --json " + p.Task
	if got := strings.Join(p.Command(), " "); got != want {
		t.Fatalf("%q", got)
	}
	if p.Directory() != "/etc/runner/profiles/apk" {
		t.Fatalf("%q", p.Directory())
	}
	if _, ok := For("aab"); ok {
		t.Fatal("aab has a profile before it was added on purpose")
	}
	if missing := Covers(filekind.NewSet(filekind.APK)); len(missing) != 0 {
		t.Fatalf("%v", missing)
	}
	if missing := Covers(filekind.NewSet(filekind.APK, filekind.AAB)); strings.Join(missing, ",") != "aab" {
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

func TestPreparedProfilesRunThePreparationFirst(t *testing.T) {
	p, ok := For("macho")
	if !ok {
		t.Fatal("no macho profile")
	}
	want := "unpack -thin -in /in/sample -out /tmp/prepared -- dsh --profile headless --patch /etc/runner/dsh.patch.yml --patch /etc/runner/profiles/macho/tools.patch.yml --json " + p.Task
	if got := strings.Join(p.Command(), " "); got != want {
		t.Fatalf("%q", got)
	}
	again := p.Command()
	again[0] = "changed"
	if p.Prepare[0] != "unpack" {
		t.Fatal("building a command modified the profile")
	}
}

func TestNativeProgramsGetMoreTimeAndMemoryAsTheyGrow(t *testing.T) {
	for _, kind := range []string{"elf", "pe", "macho"} {
		p, ok := For(kind)
		if !ok || len(p.Tiers) == 0 {
			t.Fatalf("%s has no size tiers", kind)
		}
		previousTimeout, previousMemory := time.Duration(0), int64(0)
		for _, size := range []int64{1, 8 << 20, 8<<20 + 1, 40 << 20, 40<<20 + 1, 500 << 20, 1 << 40} {
			timeout, memory := p.Budget(size)
			if timeout < previousTimeout || memory < previousMemory || timeout < 20*time.Minute || timeout > time.Hour || memory < 4<<30 || memory > 8<<30 {
				t.Errorf("%s at %d bytes: %s and %d bytes of memory", kind, size, timeout, memory)
			}
			previousTimeout, previousMemory = timeout, memory
		}
		if small, _ := p.Budget(8 << 20); small != 25*time.Minute {
			t.Errorf("%s: exactly at the first boundary got %s", kind, small)
		}
		if next, _ := p.Budget(8<<20 + 1); next != 45*time.Minute {
			t.Errorf("%s: one byte past the first boundary got %s", kind, next)
		}
	}
	apk, _ := For("apk")
	for size, want := range map[int64]time.Duration{1 << 20: 10 * time.Minute, 4 << 20: 10 * time.Minute, 17 << 20: 20 * time.Minute, 90 << 20: 30 * time.Minute} {
		if timeout, memory := apk.Budget(size); timeout != want || memory != 6<<30 {
			t.Errorf("apk of %d bytes: %s and %d bytes of memory", size, timeout, memory)
		}
	}
	jar, _ := For("jar")
	if timeout, memory := jar.Budget(50 << 20); timeout != 0 || memory != 0 {
		t.Fatalf("jar has no tiers and uses the worker defaults: %s %d", timeout, memory)
	}
}

func TestProgramsFoundInsideArchivesReuseTheirOwnProfile(t *testing.T) {
	for _, kind := range []string{"elf", "pe", "macho"} {
		direct, _ := For(kind)
		inner, ok := InsideArchive(kind)
		if !ok {
			t.Fatalf("%s cannot be analyzed from inside an archive", kind)
		}
		if strings.Join(inner.Tools, ",") != strings.Join(direct.Tools, ",") || inner.ToolFamilies != direct.ToolFamilies || inner.Directory() != direct.Directory() || len(inner.Tiers) != len(direct.Tiers) {
			t.Errorf("%s: the archive variant drifted from the direct profile", kind)
		}
		want := "unpack -in /in/sample -out /scratch/unpacked -max-total-bytes 2147483648 -choose -prepare /tmp/prepared -expect " + kind + " -- dsh --profile headless"
		if got := strings.Join(inner.Command(), " "); !strings.HasPrefix(got, want) || !strings.Contains(got, "/tmp/prepared/sample") {
			t.Errorf("%s: %q", kind, got)
		}
		if strings.Contains(strings.Join(direct.Command(), " "), "-choose") {
			t.Errorf("%s: building the archive variant changed the direct profile", kind)
		}
	}
	fromBundle, ok := InsideArchive("apk")
	if !ok || !strings.Contains(fromBundle.Task, "/tmp/prepared/sample.apk") || !strings.Contains(strings.Join(fromBundle.Command(), " "), "-expect apk") {
		t.Errorf("an APK taken out of a bundle must keep its extension, the Android tools require it: %+v", fromBundle)
	}
	fromApp, ok := InsideArchive("asar")
	if !ok || !strings.Contains(fromApp.Task, "/tmp/prepared/app") || !strings.Contains(strings.Join(fromApp.Command(), " "), "-prepare /tmp/prepared -expect asar") {
		t.Errorf("an asar taken out of an app bundle is analyzed as a directory of its own code: %+v", fromApp)
	}
	direct, _ := For("asar")
	if got := strings.Join(direct.Command(), " "); !strings.HasPrefix(got, "unpack -app -in /in/sample -out /tmp/prepared -- dsh ") {
		t.Errorf("a directly uploaded asar: %q", got)
	}
	fromRelease, ok := InsideArchive("jar")
	if !ok || !strings.Contains(fromRelease.Task, "/tmp/prepared/sample.apk") || !strings.Contains(strings.Join(fromRelease.Command(), " "), "-prepare /tmp/prepared -expect jar") {
		t.Errorf("a jar taken out of an archive must get the name the class tools require: %+v", fromRelease)
	}
	for _, kind := range []string{"war", "zip", "dmg", "msi", ""} {
		if _, ok := InsideArchive(kind); ok {
			t.Errorf("%s inside an archive was accepted before it was added on purpose", kind)
		}
	}
}

func TestJavaArchivesShareOneSetOfConventionsAndNeverGetTheAndroidOnlyTools(t *testing.T) {
	jar, okJar := For("jar")
	war, okWar := For("war")
	if !okJar || !okWar || jar.Directory() != "/etc/runner/profiles/jar" || war.Directory() != jar.Directory() || war.ToolPatch() != jar.ToolPatch() {
		t.Fatalf("%+v %+v", jar, war)
	}
	for _, p := range []Profile{jar, war} {
		want := "unpack -jar -in /in/sample -out /tmp/prepared -- dsh --profile headless --patch /etc/runner/dsh.patch.yml --patch /etc/runner/profiles/jar/tools.patch.yml --json Analyze the " + p.Subject + " at /tmp/prepared/sample.apk."
		if got := strings.Join(p.Command(), " "); got != want {
			t.Errorf("%s: %q", p.Kind, got)
		}
		for _, tool := range p.Tools {
			if tool == "inspect_android_package" || tool == "inspect_android_jni_bindings" {
				t.Errorf("%s: %s needs an Android manifest or native libraries a Java archive does not have", p.Kind, tool)
			}
		}
	}
}

func TestManagedAssembliesAreReadThroughSummariesAndBoundedPages(t *testing.T) {
	p, ok := For("dotnet")
	if !ok || p.MaxPageRows <= 0 || p.MaxPageRows > 128 || len(p.Prepare) != 0 {
		t.Fatalf("%+v", p)
	}
	rules := strings.Join(p.Require, ",")
	for _, tool := range p.Tools {
		if strings.HasPrefix(tool, "inspect_managed_") && tool != "inspect_managed_native_boundaries" && !strings.Contains(rules, tool+".detail=summary") {
			t.Errorf("%s returns megabytes unless it is held to a summary", tool)
		}
	}
	inner, ok := InsideArchive("dotnet")
	if !ok || !strings.Contains(inner.Task, "/tmp/prepared/sample") || strings.Join(inner.Require, ",") != rules || inner.MaxPageRows != p.MaxPageRows {
		t.Errorf("%+v", inner)
	}
}

func TestEncryptedProgramsKeepTheirToolsButAreToldNotToReadTheCode(t *testing.T) {
	plain, _ := InsideArchive("macho")
	encrypted := plain.WithEncryptedCode()
	if !strings.HasPrefix(encrypted.Task, plain.Task) || !strings.Contains(encrypted.Task, "encrypted") || !strings.Contains(encrypted.Task, "Do not try to decompile") {
		t.Fatalf("%q", encrypted.Task)
	}
	if strings.Join(encrypted.Tools, ",") != strings.Join(plain.Tools, ",") || strings.Join(encrypted.Command()[:len(plain.Prepare)], " ") != strings.Join(plain.Prepare, " ") {
		t.Fatal("only the task changes")
	}
	if again, _ := InsideArchive("macho"); strings.Contains(again.Task, "encrypted") {
		t.Fatal("the note leaked into the shared profile")
	}
}

func TestSupportLevelsOfTheDefaultDeploymentAreTheOnesWePublish(t *testing.T) {
	compose, err := os.ReadFile(filepath.Join("..", "..", "..", "compose.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defaults := regexp.MustCompile(`-accept=\$\{REA_ACCEPT:-([a-z0-9,]+)\}`).FindSubmatch(compose)
	if defaults == nil {
		t.Fatal("compose.yaml no longer states the default accepted kinds")
	}
	accepted, err := filekind.ParseSet(string(defaults[1]))
	if err != nil {
		t.Fatal(err)
	}
	if missing := Covers(accepted); len(missing) != 0 {
		t.Fatalf("accepted by default without a way to analyze them: %v", missing)
	}
	published := map[string]string{
		"apk": SupportFull, "xapk": SupportFull, "apks": SupportFull, "ipa": SupportFull, "jar": SupportFull, "war": SupportFull,
		"electron": SupportFull, "asar": SupportFull, "zip": SupportFull, "tar": SupportFull, "gzip": SupportFull, "xz": SupportFull,
		"elf": SupportFull, "appimage": SupportFull, "deb": SupportFull, "rpm": SupportFull, "pe": SupportFull, "macho": SupportFull, "pkg": SupportFull, "dmg": SupportFull, "msi": SupportFull, "7z": SupportFull, "nsis": SupportFull, "inno": SupportFull,
		"dotnet": SupportMetadata, "netbundle": SupportMetadata,
		"aab": SupportUnsupported,
	}
	for _, kind := range filekind.All() {
		want, listed := published[string(kind)]
		if !listed {
			t.Errorf("%s has no published support level; decide one and add it here and to the formats page", kind)
			continue
		}
		if got := Support(string(kind), accepted); got != want {
			t.Errorf("%s: the default deployment gives %q, we publish %q", kind, got, want)
		}
	}
	if len(published) != len(filekind.All()) {
		t.Errorf("%d levels published for %d known kinds", len(published), len(filekind.All()))
	}
	if Support("apk", filekind.NewSet(filekind.ELF)) != SupportUnsupported || Support("aab", filekind.NewSet(filekind.AAB)) != SupportUnsupported {
		t.Error("a kind that is not accepted, or accepted without a profile, is unsupported")
	}
}

func TestNativeProfilesLetTheDecompilerUseTheTimeTheToolCallAllows(t *testing.T) {
	startup := regexp.MustCompile(`(?m)^\s*REA_GHIDRA_STARTUP_TIMEOUT_MS: "(\d+)"$`)
	toolCall := regexp.MustCompile(`(?m)^\s*toolCallTimeoutMs: (\d+)$`)
	for _, kind := range []string{"elf", "pe", "macho"} {
		patch, err := os.ReadFile(filepath.Join(runnerProfiles(t), kind, toolPatch))
		if err != nil {
			t.Fatal(err)
		}
		deadline, call := startup.FindSubmatch(patch), toolCall.FindSubmatch(patch)
		if deadline == nil || call == nil {
			t.Fatalf("%s: the decompiler's startup deadline or the tool call timeout is not set", kind)
		}
		startupMS, _ := strconv.Atoi(string(deadline[1]))
		callMS, _ := strconv.Atoi(string(call[1]))
		p, _ := For(kind)
		longest, _ := p.Budget(1 << 40)
		if startupMS < 20*60*1000 || startupMS >= callMS || time.Duration(callMS)*time.Millisecond >= longest {
			t.Errorf("%s: startup %dms, tool call %dms, longest job %s: each must fit inside the next", kind, startupMS, callMS, longest)
		}
	}
}

func TestArchivesAreCoveredWithoutAProfileOfTheirOwn(t *testing.T) {
	for _, kind := range []string{"zip", "gzip", "tar", "xz", "deb", "rpm", "appimage", "xapk", "apks", "electron", "ipa", "pkg", "netbundle", "dmg", "msi", "7z", "nsis", "inno"} {
		if !IsArchive(kind) {
			t.Errorf("%s is not treated as an archive", kind)
		}
		if _, ok := For(kind); ok {
			t.Errorf("%s has a profile of its own; archives are analyzed through what they contain", kind)
		}
	}
	if IsArchive("elf") || IsArchive("aab") || IsArchive("pe") {
		t.Error("a kind is treated as an archive before unpacking it is supported")
	}
	if missing := Covers(filekind.NewSet(filekind.APK, filekind.ZIP, filekind.GZIP, filekind.TAR)); len(missing) != 0 {
		t.Fatalf("%v", missing)
	}
	if got := strings.Join(InspectArchive(), " "); got != "unpack -in /in/sample -out /scratch/unpacked -max-total-bytes 2147483648 -choose" {
		t.Fatalf("%q", got)
	}
}

func TestReadmeNamesEveryFormatWhereItsSupportPutsIt(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	analysed, declined, found := strings.Cut(string(raw), "认得出但不分析的")
	if !found {
		t.Fatal("the README no longer has its line of recognised-only formats")
	}
	declined, _, _ = strings.Cut(declined, "\n")
	words := map[string]string{"dmg": "dmg", "msi": "MSI", "7z": "7z", "nsis": "NSIS", "inno": "Inno Setup", "aab": "AAB", "pkg": "pkg", "appimage": "AppImage", "ipa": "IPA", "xapk": "XAPK"}
	accepted := filekind.NewSet(filekind.All()...)
	for kind, word := range words {
		supported := Support(kind, accepted) != SupportUnsupported
		if supported && (!strings.Contains(analysed, word) || strings.Contains(declined, word)) {
			t.Errorf("%s can be analysed but the README does not list %q among the formats it analyses", kind, word)
		}
		if !supported && !strings.Contains(declined, word) {
			t.Errorf("%s is only recognised but the README does not say so", kind)
		}
	}
}

func TestTheAndroidDecompilerHeapLeavesRoomInEveryAPKContainer(t *testing.T) {
	heapLine := regexp.MustCompile(`(?m)^\s*REA_JADX_HEAP_MIB: "(\d+)"$`)
	patch, err := os.ReadFile(filepath.Join(runnerProfiles(t), "apk", toolPatch))
	if err != nil {
		t.Fatal(err)
	}
	found := heapLine.FindSubmatch(patch)
	if found == nil {
		t.Fatal("the APK profile leaves the JADX heap to the JVM's default quarter of the container")
	}
	heapMiB, _ := strconv.Atoi(string(found[1]))
	const headroom = 2 * gigabyte
	p, _ := For("apk")
	for _, size := range []int64{1, 10 * megabyte, 1 << 40} {
		_, memory := p.Budget(size)
		if int64(heapMiB)*megabyte+headroom > memory || int64(heapMiB)*megabyte < memory/2 {
			t.Errorf("a %d byte APK runs in %d bytes with a %d MiB heap: the heap must take at least half and leave 2GB", size, memory, heapMiB)
		}
	}
}
