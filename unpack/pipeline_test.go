package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeArchive(t *testing.T, dir, name string, entries ...entry) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, zipOf(t, entries...), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func built(t *testing.T, dir string) string {
	t.Helper()
	binary := filepath.Join(dir, "unpack")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("%s %v", output, err)
	}
	return binary
}

func TestPrepareCopiesTheMainProgramToAFixedPlace(t *testing.T) {
	dir := t.TempDir()
	program := elfBytes(300)
	archive := writeArchive(t, dir, "a.zip", entry{name: "tool-1.0/bin/tool", body: program}, entry{name: "tool-1.0/README", body: "hi"})
	var stdout, stderr bytes.Buffer
	prepared := filepath.Join(dir, "prepared")
	if err := run([]string{"-in", archive, "-out", filepath.Join(dir, "unpacked"), "-choose", "-prepare", prepared, "-expect", KindELF}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	var printed summary
	if err := json.Unmarshal(stdout.Bytes(), &printed); err != nil {
		t.Fatal(err)
	}
	if printed.Choice.Primary.Kind != KindELF || printed.FileCount != 2 || printed.Prepared == nil || printed.Prepared.Path != filepath.Join(prepared, "sample") || printed.Prepared.Universal {
		t.Fatalf("%+v", printed)
	}
	if strings.Contains(stdout.String(), "README") && strings.Contains(stdout.String(), `"files"`) {
		t.Fatalf("the summary lists every file: %s", stdout.String())
	}
	got, err := os.ReadFile(filepath.Join(prepared, "sample"))
	if err != nil || string(got) != program {
		t.Fatalf("%v", err)
	}
	info, err := os.Stat(filepath.Join(prepared, "sample"))
	if err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("%v %v", info, err)
	}
}

func TestPrepareThinsAUniversalProgramFoundInAnArchive(t *testing.T) {
	dir := t.TempDir()
	arm := thinImage("arm64 code")
	fat := string(universal(false, fatSlice{cpuTypeX8664, 3, thinImage("x86_64 code")}, fatSlice{cpuTypeARM64, 0, arm}))
	archive := writeArchive(t, dir, "a.zip", entry{name: "Tool.app/Contents/MacOS/Tool", body: fat})
	var stdout, stderr bytes.Buffer
	prepared := filepath.Join(dir, "prepared")
	if err := run([]string{"-in", archive, "-out", filepath.Join(dir, "unpacked"), "-choose", "-prepare", prepared}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	var printed summary
	if err := json.Unmarshal(stdout.Bytes(), &printed); err != nil {
		t.Fatal(err)
	}
	if printed.Prepared == nil || !printed.Prepared.Universal || printed.Prepared.Chosen.Architecture != "arm64" || printed.Prepared.Finding == nil {
		t.Fatalf("%+v", printed.Prepared)
	}
	if got, err := os.ReadFile(filepath.Join(prepared, "sample")); err != nil || string(got) != arm {
		t.Fatalf("%q %v", got, err)
	}
}

func TestExpectationAndUsageAreEnforced(t *testing.T) {
	dir := t.TempDir()
	archive := writeArchive(t, dir, "a.zip", entry{name: "tool", body: elfBytes(50)})
	var stdout, stderr bytes.Buffer
	unpacked := filepath.Join(dir, "u1")
	err := run([]string{"-in", archive, "-out", unpacked, "-choose", "-prepare", filepath.Join(dir, "p1"), "-expect", KindPE}, &stdout, &stderr)
	if !errors.Is(err, ErrUnexpectedKind) {
		t.Fatalf("%v", err)
	}
	for _, left := range []string{unpacked, filepath.Join(dir, "p1")} {
		if _, err := os.Stat(left); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s was left behind: %v", left, err)
		}
	}
	for name, args := range map[string][]string{
		"prepare without choose":       {"-in", archive, "-out", filepath.Join(dir, "u2"), "-prepare", filepath.Join(dir, "p2")},
		"expect without choose":        {"-in", archive, "-out", filepath.Join(dir, "u3"), "-expect", KindELF},
		"command without choose":       {"-in", archive, "-out", filepath.Join(dir, "u4"), "--", "echo", "x"},
		"thin together with choose":    {"-in", archive, "-out", filepath.Join(dir, "u5"), "-thin", "-choose"},
		"missing input":                {"-out", filepath.Join(dir, "u6"), "-choose"},
		"prepared directory not empty": {"-in", archive, "-out", filepath.Join(dir, "u7"), "-choose", "-prepare", dir},
	} {
		if err := run(args, &stdout, &stderr); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestPipelineAnnouncesItsFindingsThenRunsTheAnalysis(t *testing.T) {
	dir := t.TempDir()
	binary := built(t, dir)
	fat := string(universal(false, fatSlice{cpuTypeX8664, 3, thinImage("x")}, fatSlice{cpuTypeARM64, 0, thinImage("a")}))
	archive := writeArchive(t, dir, "a.zip", entry{name: "Tool.app/Contents/MacOS/Tool", body: fat}, entry{name: "Tool.app/Contents/Info.plist", body: "<plist/>"})
	prepared := filepath.Join(dir, "prepared")
	printed, err := exec.Command(binary, "-in", archive, "-out", filepath.Join(dir, "unpacked"), "-choose", "-prepare", prepared, "-expect", KindMachO, "--", "cat", filepath.Join(prepared, "sample")).Output()
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitN(string(printed), "\n", 5)
	if len(lines) != 5 || lines[4] != thinImage("a") {
		t.Fatalf("%q", printed)
	}
	var calls []toolEvent
	for _, line := range lines[:4] {
		var event toolEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatalf("%q %v", line, err)
		}
		calls = append(calls, event)
	}
	if calls[0].CallID != selectionID || calls[0].Input == nil || calls[0].Input.Label != "主程序的选择" || calls[1].CallID != selectionID || calls[1].Status != "completed" {
		t.Fatalf("%+v", calls[:2])
	}
	if calls[2].CallID != architectureID || calls[2].Input == nil || !strings.Contains(calls[2].Input.Label, "arm64") || calls[3].Status != "completed" {
		t.Fatalf("%+v", calls[2:])
	}
	empty := writeArchive(t, dir, "empty.zip", entry{name: "notes.txt", body: "nothing"})
	failed := exec.Command(binary, "-in", empty, "-out", filepath.Join(dir, "u2"), "-choose", "-prepare", filepath.Join(dir, "p2"), "--", "echo", "must not run")
	output, err := failed.Output()
	if err == nil || strings.Contains(string(output), "must not run") || !strings.Contains(string(output), "no program") {
		t.Fatalf("%q %v", output, err)
	}
}

func TestFailuresCarryACodeTheWorkerCanActOn(t *testing.T) {
	cases := map[string]error{
		"no_program":      ErrNoProgram,
		"unexpected_kind": ErrUnexpectedKind,
		"too_large":       ErrTotalTooBig,
		"unsupported":     ErrUnsupported,
		"unsafe":          ErrUnsafePath,
		"failed":          errors.New("disk full"),
	}
	for want, err := range cases {
		if got := failureCode(errors.Join(errors.New("context"), err)); got != want {
			t.Errorf("%v: code %q, want %q", err, got, want)
		}
	}
	dir := t.TempDir()
	binary := built(t, dir)
	empty := writeArchive(t, dir, "empty.zip", entry{name: "notes.txt", body: "nothing"})
	output, err := exec.Command(binary, "-in", empty, "-out", filepath.Join(dir, "u"), "-choose").Output()
	var printed failure
	if err == nil || json.Unmarshal(output, &printed) != nil || printed.Code != "no_program" || printed.Error == "" {
		t.Fatalf("%q %v", output, err)
	}
}

func TestAnAPKFoundInAnArchiveKeepsItsExtension(t *testing.T) {
	dir := t.TempDir()
	apk := apkBytes(t)
	archive := writeArchive(t, dir, "bundle.xapk", entry{name: "manifest.json", body: "{}"}, entry{name: "base.apk", body: apk}, entry{name: "config.arm64_v8a.apk", body: apkBytes(t)})
	var stdout, stderr bytes.Buffer
	prepared := filepath.Join(dir, "prepared")
	if err := run([]string{"-in", archive, "-out", filepath.Join(dir, "unpacked"), "-choose", "-prepare", prepared, "-expect", KindAPK}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	var printed summary
	if err := json.Unmarshal(stdout.Bytes(), &printed); err != nil {
		t.Fatal(err)
	}
	if printed.Choice.Primary.Path != "base.apk" || printed.Prepared == nil || printed.Prepared.Path != filepath.Join(prepared, "sample.apk") {
		t.Fatalf("%+v %+v", printed.Choice.Primary, printed.Prepared)
	}
	if got, err := os.ReadFile(filepath.Join(prepared, "sample.apk")); err != nil || string(got) != apk {
		t.Fatalf("%v", err)
	}
}
