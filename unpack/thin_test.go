package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

type fatSlice struct {
	cpu, sub uint32
	body     string
}

const (
	cpuTypeX8664 = cpuX86 | cpuArch64Flag
	cpuTypeARM64 = cpuARM | cpuArch64Flag
)

func thinImage(marker string) string {
	return "\xcf\xfa\xed\xfe" + marker + strings.Repeat("\x00", 64)
}

func universal(wide bool, slices ...fatSlice) []byte {
	entry, magic := fatArch32Bytes, uint32(fatMagic32)
	if wide {
		entry, magic = fatArch64Bytes, uint32(fatMagic64)
	}
	offset := fatHeaderBytes + len(slices)*entry
	header := make([]byte, offset)
	binary.BigEndian.PutUint32(header, magic)
	binary.BigEndian.PutUint32(header[4:], uint32(len(slices)))
	var bodies []byte
	for i, slice := range slices {
		at := header[fatHeaderBytes+i*entry:]
		binary.BigEndian.PutUint32(at, slice.cpu)
		binary.BigEndian.PutUint32(at[4:], slice.sub)
		if wide {
			binary.BigEndian.PutUint64(at[8:], uint64(offset+len(bodies)))
			binary.BigEndian.PutUint64(at[16:], uint64(len(slice.body)))
		} else {
			binary.BigEndian.PutUint32(at[8:], uint32(offset+len(bodies)))
			binary.BigEndian.PutUint32(at[12:], uint32(len(slice.body)))
		}
		bodies = append(bodies, slice.body...)
	}
	return append(header, bodies...)
}

func thin(t *testing.T, data []byte, limits Limits) (Thinned, string, error) {
	t.Helper()
	dir := t.TempDir()
	source := filepath.Join(dir, "input")
	if err := os.WriteFile(source, data, 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "prepared")
	result, err := Thin(source, out, limits)
	return result, out, err
}

func TestThinKeepsASingleArchitectureFileAsItIs(t *testing.T) {
	image := thinImage("only")
	result, out, err := thin(t, []byte(image), DefaultLimits())
	if err != nil || result.Universal || result.Finding != nil || result.Path != filepath.Join(out, "sample") {
		t.Fatalf("%+v %v", result, err)
	}
	if got, err := os.ReadFile(result.Path); err != nil || string(got) != image {
		t.Fatalf("%q %v", got, err)
	}
}

func TestThinPicksOneSliceAndSaysSo(t *testing.T) {
	arm, intel, old := thinImage("arm64 code"), thinImage("x86_64 code"), thinImage("i386 code")
	cases := map[string]struct {
		data []byte
		want string
		body string
	}{
		"arm64 preferred over x86_64":     {universal(false, fatSlice{cpuTypeX8664, 3, intel}, fatSlice{cpuTypeARM64, 0, arm}), "arm64", arm},
		"x86_64 when there is no arm64":   {universal(false, fatSlice{cpuX86, 3, old}, fatSlice{cpuTypeX8664, 3, intel}), "x86_64", intel},
		"64-bit table":                    {universal(true, fatSlice{cpuTypeX8664, 3, intel}, fatSlice{cpuTypeARM64, 0, arm}), "arm64", arm},
		"first slice when none is known":  {universal(false, fatSlice{cpuPowerPC, 0, old}, fatSlice{cpuPowerPC | cpuArch64Flag, 0, intel}), "ppc", old},
		"arm64 preferred over arm64e too": {universal(false, fatSlice{cpuTypeARM64, 2, intel}, fatSlice{cpuTypeARM64, 0, arm}), "arm64", arm},
	}
	for name, tc := range cases {
		result, _, err := thin(t, tc.data, DefaultLimits())
		if err != nil || !result.Universal || result.Chosen.Architecture != tc.want || len(result.Slices) != 2 {
			t.Errorf("%s: %+v %v", name, result, err)
			continue
		}
		if got, err := os.ReadFile(result.Path); err != nil || string(got) != tc.body {
			t.Errorf("%s: wrote %q %v", name, got, err)
		}
		found := result.Finding
		if found == nil || found.Category != "identity" || found.Confidence != "observed" || !strings.Contains(found.Label, tc.want) || !strings.Contains(found.Summary, "只分析了 "+tc.want) {
			t.Errorf("%s: finding %+v", name, found)
			continue
		}
		if utf8.RuneCountInString(found.Label) > 120 || utf8.RuneCountInString(found.Summary) > summaryRunes || len(found.Evidence) != 2 {
			t.Errorf("%s: finding out of bounds %+v", name, found)
		}
	}
}

func TestThinRejectsWhatIsNotAWellFormedMachO(t *testing.T) {
	good := universal(false, fatSlice{cpuTypeARM64, 0, thinImage("a")})
	outside := bytes.Clone(good)
	binary.BigEndian.PutUint32(outside[fatHeaderBytes+12:], 1<<30)
	inHeader := bytes.Clone(good)
	binary.BigEndian.PutUint32(inHeader[fatHeaderBytes+8:], 4)
	javaClass := make([]byte, 64)
	binary.BigEndian.PutUint32(javaClass, fatMagic32)
	binary.BigEndian.PutUint32(javaClass[4:], 61)
	cases := map[string]struct {
		data []byte
		want error
	}{
		"text":                     {[]byte("#!/bin/sh"), ErrNotMachO},
		"empty":                    {nil, ErrNotMachO},
		"elf":                      {[]byte("\x7fELF\x02\x01\x01\x00rest of file"), ErrNotMachO},
		"java class":               {javaClass, ErrNotMachO},
		"no slices":                {universal(false), ErrNotMachO},
		"truncated table":          {good[:fatHeaderBytes+6], ErrBadUniversal},
		"slice beyond the file":    {outside, ErrBadUniversal},
		"slice inside the header":  {inHeader, ErrBadUniversal},
		"slice is not a Mach-O":    {universal(false, fatSlice{cpuTypeARM64, 0, "not an image at all"}), ErrBadUniversal},
		"64-bit slice beyond file": {append(universal(true, fatSlice{cpuTypeARM64, 0, thinImage("a")})[:fatHeaderBytes+fatArch64Bytes], 1, 2), ErrBadUniversal},
	}
	for name, tc := range cases {
		_, out, err := thin(t, tc.data, DefaultLimits())
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", name, err, tc.want)
		}
		if left := filesUnder(t, out); len(left) != 0 {
			t.Errorf("%s: left %v", name, left)
		}
	}
}

func TestThinHonoursTheFileSizeLimit(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxFileBytes = 16
	_, out, err := thin(t, universal(false, fatSlice{cpuTypeARM64, 0, thinImage("too big for the limit")}), limits)
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("%v", err)
	}
	if left := filesUnder(t, out); len(left) != 0 {
		t.Fatalf("left %v", left)
	}
}

func TestThinCommandAnnouncesTheChoiceThenRunsTheNextProgram(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "unpack")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("%s %v", output, err)
	}
	source := filepath.Join(dir, "fat")
	if err := os.WriteFile(source, universal(false, fatSlice{cpuTypeX8664, 3, thinImage("x")}, fatSlice{cpuTypeARM64, 0, thinImage("a")}), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "prepared")
	printed, err := exec.Command(binary, "-thin", "-in", source, "-out", out, "--", "echo", "analysis", "starts").Output()
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(printed)), "\n")
	if len(lines) != 3 || lines[2] != "analysis starts" {
		t.Fatalf("%q", printed)
	}
	var call, result toolEvent
	if err := json.Unmarshal([]byte(lines[0]), &call); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(lines[1]), &result); err != nil {
		t.Fatal(err)
	}
	if call.Type != "tool_call" || call.Tool != findingTool || call.Input == nil || call.Input.Category != "identity" || call.CallID == "" {
		t.Fatalf("%+v", call)
	}
	if result.Type != "tool_result" || result.CallID != call.CallID || result.Status != "completed" {
		t.Fatalf("%+v", result)
	}
	single := filepath.Join(dir, "thin")
	if err := os.WriteFile(single, []byte(thinImage("one")), 0o600); err != nil {
		t.Fatal(err)
	}
	quiet, err := exec.Command(binary, "-thin", "-in", single, "-out", filepath.Join(dir, "p2"), "--", "echo", "go").Output()
	if err != nil || string(quiet) != "go\n" {
		t.Fatalf("a single-architecture file announces nothing: %q %v", quiet, err)
	}
	failed := exec.Command(binary, "-thin", "-in", filepath.Join(dir, "missing"), "-out", filepath.Join(dir, "p3"), "--", "echo", "must not run")
	if output, err := failed.Output(); err == nil || strings.Contains(string(output), "must not run") {
		t.Fatalf("the next program ran after a failed preparation: %q %v", output, err)
	}
}
