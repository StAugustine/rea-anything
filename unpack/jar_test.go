package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

const classBody = "\xca\xfe\xba\xbe\x00\x00\x00\x34compiled"

func jarWith(t *testing.T, manifest string, names ...string) []byte {
	t.Helper()
	entries := []entry{{name: jarManifestPath, body: manifest}}
	for _, name := range names {
		entries = append(entries, entry{name: name, body: classBody})
	}
	return zipOf(t, entries...)
}

func prepareJar(t *testing.T, data []byte, limits Limits) (*Jar, string, error) {
	t.Helper()
	dir := t.TempDir()
	source := filepath.Join(dir, "input")
	if err := os.WriteFile(source, data, 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "prepared")
	jar, err := PrepareJar(source, out, limits)
	return jar, out, err
}

func checkJarFindings(t *testing.T, findings []Finding) {
	t.Helper()
	for _, finding := range findings {
		if utf8.RuneCountInString(finding.Label) > labelRunes || utf8.RuneCountInString(finding.Summary) > summaryRunes || len(finding.Evidence) == 0 || finding.Confidence != "observed" {
			t.Errorf("finding outside the limits the server enforces: %+v", finding)
		}
	}
}

func TestJarIsDescribedFromItsManifestAndClassListAndCopiedUnderTheNameTheToolsNeed(t *testing.T) {
	manifest := "Manifest-Version: 1.0\r\nMain-Class: org.example.tool.Ma\r\n in\r\nImplementation-Title: Example Tool\r\nImplementation-Version: 2.5\r\n\r\nName: org/example/\r\nMain-Class: not.the.Main\r\n"
	data := jarWith(t, manifest,
		"org/example/tool/Main.class", "org/example/tool/Main$1.class", "org/example/tool/cli/Args.class",
		"org/other/Util.class", "Top.class", "module-info.class", "META-INF/versions/11/org/example/tool/Main.class")
	jar, out, err := prepareJar(t, data, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if jar.Web || jar.Classes != 5 || len(jar.Libraries) != 0 || jar.Manifest["Main-Class"] != "org.example.tool.Main" || jar.Manifest["Implementation-Title"] != "Example Tool" {
		t.Fatalf("%+v", jar)
	}
	if len(jar.Packages) != 4 || jar.Packages[0] != (PackageCount{Name: "org.example.tool", Classes: 2}) || jar.Packages[1].Name != "(default package)" || jar.Packages[2].Name != "org.example.tool.cli" || jar.Packages[3].Name != "org.other" {
		t.Fatalf("%+v", jar.Packages)
	}
	copied, err := os.ReadFile(filepath.Join(out, "sample.apk"))
	if err != nil || !bytes.Equal(copied, data) || jar.Path != filepath.Join(out, "sample.apk") {
		t.Fatalf("the archive must be copied unchanged: %v", err)
	}
	if len(jar.Findings) != 1 || jar.Findings[0].Category != "identity" || jar.Findings[0].Label != "Java 归档" {
		t.Fatalf("%+v", jar.Findings)
	}
	for _, expected := range []string{"5 个编译好的类", "Example Tool 2.5", "org.example.tool.Main", "org.example.tool（2）"} {
		if !strings.Contains(jar.Findings[0].Summary, expected) {
			t.Errorf("summary lacks %q: %s", expected, jar.Findings[0].Summary)
		}
	}
	checkJarFindings(t, jar.Findings)
}

func TestWebArchiveCountsItsOwnClassesAndListsBundledLibrariesWithoutReadingThem(t *testing.T) {
	entries := []entry{
		{name: jarManifestPath, body: "Manifest-Version: 1.0\n"},
		{name: "WEB-INF/web.xml", body: "<web-app/>"},
		{name: "WEB-INF/classes/shop/web/Cart.class", body: classBody},
		{name: "WEB-INF/classes/shop/web/Checkout.class", body: classBody},
		{name: "index.jsp", body: "<html/>"},
	}
	for i := 0; i < jarMaxNamed+3; i++ {
		entries = append(entries, entry{name: "WEB-INF/lib/dep-" + string(rune('a'+i)) + ".jar", body: "PK"})
	}
	jar, _, err := prepareJar(t, zipOf(t, entries...), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if !jar.Web || jar.Classes != 2 || len(jar.Libraries) != jarMaxNamed+3 || jar.Packages[0].Name != "shop.web" {
		t.Fatalf("%+v", jar)
	}
	if len(jar.Findings) != 2 || jar.Findings[0].Label != "Java Web 应用" || jar.Findings[1].Category != "third_party" {
		t.Fatalf("%+v", jar.Findings)
	}
	if !strings.Contains(jar.Findings[0].Summary, "没有声明入口类") || !strings.Contains(jar.Findings[1].Summary, "dep-a.jar") || !strings.Contains(jar.Findings[1].Summary, "没有分析这些库的代码") || !strings.Contains(jar.Findings[1].Summary, " 等") {
		t.Fatalf("%+v", jar.Findings)
	}
	checkJarFindings(t, jar.Findings)
}

func TestHostileNamesAndManifestValuesNeverReachAFinding(t *testing.T) {
	manifest := "Main-Class: evil\x1b[31m.Main\nImplementation-Title: " + strings.Repeat("长", 5000) + "\nImplementation-Vendor: \xff\xfe\n"
	jar, _, err := prepareJar(t, jarWith(t, manifest, "ok/Fine.class", "bad\x07name/Odd.class", "lib/odd\x00.jar"), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if _, kept := jar.Manifest["Main-Class"]; kept {
		t.Fatal("a value with control characters was kept")
	}
	if _, kept := jar.Manifest["Implementation-Vendor"]; kept {
		t.Fatal("a value that is not UTF-8 was kept")
	}
	if utf8.RuneCountInString(jar.Manifest["Implementation-Title"]) != jarValueRunes || len(jar.Libraries) != 0 || jar.Classes != 2 {
		t.Fatalf("%+v", jar)
	}
	encoded, err := json.Marshal(jar.Findings)
	if err != nil || strings.Contains(string(encoded), `\u0007`) || strings.Contains(string(encoded), `\u001b`) {
		t.Fatalf("%s %v", encoded, err)
	}
	checkJarFindings(t, jar.Findings)
}

func TestArchivesThatCannotBeAnalyzedAreRefusedAndLeaveNothingBehind(t *testing.T) {
	tight := DefaultLimits()
	tight.MaxFiles = 2
	small := DefaultLimits()
	small.MaxFileBytes = 64
	cases := []struct {
		name   string
		data   []byte
		limits Limits
		want   error
	}{
		{"not a zip", []byte("just some text, long enough to not be mistaken for anything"), DefaultLimits(), ErrBadJar},
		{"no classes", zipOf(t, entry{name: jarManifestPath, body: "Manifest-Version: 1.0\n"}, entry{name: "readme.txt", body: "hi"}), DefaultLimits(), ErrNoProgram},
		{"only bundled libraries", zipOf(t, entry{name: "WEB-INF/lib/a.jar", body: "PK"}), DefaultLimits(), ErrNoProgram},
		{"too many entries", jarWith(t, "", "a/A.class", "a/B.class"), tight, ErrTooManyFiles},
		{"larger than one file may be", jarWith(t, "", "a/A.class"), small, ErrFileTooLarge},
	}
	for _, c := range cases {
		jar, out, err := prepareJar(t, c.data, c.limits)
		if !errors.Is(err, c.want) || jar != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if left := filesUnder(t, out); len(left) != 0 {
			t.Errorf("%s: left %v behind", c.name, left)
		}
	}
}

func TestJarCommandAnnouncesItsFindingsThenRunsTheAnalysis(t *testing.T) {
	dir := t.TempDir()
	binary := built(t, dir)
	source := filepath.Join(dir, "tool.jar")
	if err := os.WriteFile(source, jarWith(t, "Main-Class: a.Main\n", "a/Main.class", "lib/dep.jar"), 0o600); err != nil {
		t.Fatal(err)
	}
	printed, err := exec.Command(binary, "-jar", "-in", source, "-out", filepath.Join(dir, "p1"), "--", "echo", "analysis", "starts").Output()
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
	output, err := exec.Command(binary, "-jar", "-in", binary, "-out", filepath.Join(dir, "p2"), "--", "echo", "must not run").Output()
	var failed failure
	if err == nil || strings.Contains(string(output), "must not run") || json.Unmarshal(output, &failed) != nil || failed.Code != "unsafe" {
		t.Fatalf("%q %v", output, err)
	}
	for _, clash := range [][]string{{"-jar", "-thin"}, {"-jar", "-app"}, {"-jar", "-choose"}} {
		if err := run(append(clash, "-in", source, "-out", filepath.Join(dir, "p3")), &bytes.Buffer{}, &bytes.Buffer{}); !errors.Is(err, errUsage) {
			t.Fatalf("%v: %v", clash, err)
		}
	}
}

func TestAJarInsideAnArchiveIsPreparedTheSameWay(t *testing.T) {
	dir := t.TempDir()
	inner := jarWith(t, "Main-Class: a.Main\n", "a/Main.class", "a/Other.class")
	archive := writeArchive(t, dir, "release.zip", entry{name: "tool-1.0/tool.jar", body: string(inner)}, entry{name: "tool-1.0/README", body: "read me"})
	var stdout, stderr bytes.Buffer
	prepared := filepath.Join(dir, "prepared")
	if err := run([]string{"-in", archive, "-out", filepath.Join(dir, "unpacked"), "-choose", "-prepare", prepared, "-expect", KindJAR}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	var printed summary
	if err := json.Unmarshal(stdout.Bytes(), &printed); err != nil {
		t.Fatal(err)
	}
	if printed.Choice.Primary.Kind != KindJAR || printed.Prepared != nil || printed.Jar == nil || printed.Jar.Classes != 2 {
		t.Fatalf("%+v %+v", printed.Choice.Primary, printed.Jar)
	}
	if got := writtenUnder(t, prepared); got != "sample.apk" {
		t.Fatalf("prepared: %q", got)
	}
}
