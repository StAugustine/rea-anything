package profile

import (
	"sort"
	"time"

	"rea-anything/server/internal/filekind"
)

const (
	BasePatch = "/etc/runner/dsh.patch.yml"
	imageRoot = "/etc/runner/profiles/"
	toolPatch = "tools.patch.yml"
)

const (
	nativeSample   = "/in/sample"
	nativeFamilies = "direct,enhanced,native,artifact,session"
	megabyte       = 1 << 20
	gigabyte       = 1 << 30
)

var nativeTiers = []Tier{
	{UpToBytes: 8 * megabyte, Timeout: 25 * time.Minute, MemoryBytes: 4 * gigabyte},
	{UpToBytes: 40 * megabyte, Timeout: 45 * time.Minute, MemoryBytes: 6 * gigabyte},
	{UpToBytes: 1 << 62, Timeout: 60 * time.Minute, MemoryBytes: 6 * gigabyte},
}

const (
	sampleRoot   = "/in"
	preparedRoot = "/tmp/prepared"
	prepared     = preparedRoot + "/sample"
)

var machOTools = []string{
	"open_binary", "binary_overview", "search_strings", "search_procedures", "procedure_pseudo_code",
	"analyze_function", "procedure_callers", "procedure_callees", "trace_feature",
	"inspect_binary_hardening", "inspect_byte_entropy",
	"inspect_go_binary", "inspect_rust_binary",
}

var nativeTools = []string{
	"open_binary", "binary_overview", "search_strings", "search_procedures", "procedure_pseudo_code",
	"analyze_function", "procedure_callers", "procedure_callees", "trace_feature",
	"inspect_binary_hardening", "inspect_byte_entropy", "inspect_native_exports",
	"inspect_go_binary", "inspect_rust_binary",
}

type Profile struct {
	Kind         filekind.Kind
	SampleTarget string
	Task         string
	Tools        []string
	ToolFamilies string
	PathRoot     string
	Prepare      []string
	MaxSteps     int
	Timeout      time.Duration
	MemoryBytes  int64
	Tiers        []Tier
}

type Tier struct {
	UpToBytes   int64
	Timeout     time.Duration
	MemoryBytes int64
}

func (p Profile) Budget(sampleBytes int64) (timeout time.Duration, memoryBytes int64) {
	timeout, memoryBytes = p.Timeout, p.MemoryBytes
	for _, tier := range p.Tiers {
		timeout, memoryBytes = tier.Timeout, tier.MemoryBytes
		if sampleBytes <= tier.UpToBytes {
			break
		}
	}
	return timeout, memoryBytes
}

func (p Profile) Directory() string {
	return imageRoot + string(p.Kind)
}

func (p Profile) ToolPatch() string {
	return p.Directory() + "/" + toolPatch
}

func (p Profile) Command() []string {
	analysis := []string{"dsh", "--profile", "headless", "--patch", BasePatch, "--patch", p.ToolPatch(), "--json", p.Task}
	if len(p.Prepare) == 0 {
		return analysis
	}
	return append(append(append([]string{}, p.Prepare...), "--"), analysis...)
}

var profiles = map[filekind.Kind]Profile{
	filekind.APK: {
		Kind:         filekind.APK,
		SampleTarget: "/in/sample.apk",
		Task:         "Analyze the Android APK at /in/sample.apk.",
		Tools: []string{
			"inspect_android_package", "search_android_classes", "inspect_android_class",
			"inspect_android_method", "trace_android_references", "inspect_android_jni_bindings",
		},
		ToolFamilies: "android",
		PathRoot:     sampleRoot,
	},
	filekind.ELF: {
		Kind:         filekind.ELF,
		SampleTarget: nativeSample,
		Task:         "Analyze the Linux ELF program at " + nativeSample + ".",
		Tools: append([]string{
			"inspect_native_initializers", "inspect_elf_dependencies", "inspect_elf_notes",
		}, nativeTools...),
		ToolFamilies: nativeFamilies,
		PathRoot:     sampleRoot,
		Tiers:        nativeTiers,
	},
	filekind.MachO: {
		Kind:         filekind.MachO,
		SampleTarget: nativeSample,
		Task:         "Analyze the Mach-O program at " + prepared + ".",
		Tools: append([]string{
			"inspect_native_initializers", "trace_dylib_resolution", "get_objc_classes",
		}, machOTools...),
		ToolFamilies: nativeFamilies,
		PathRoot:     preparedRoot,
		Prepare:      []string{"unpack", "-thin", "-in", nativeSample, "-out", preparedRoot},
		Tiers:        nativeTiers,
	},
	filekind.PE: {
		Kind:         filekind.PE,
		SampleTarget: nativeSample,
		Task:         "Analyze the Windows PE program at " + nativeSample + ".",
		Tools: append([]string{
			"inspect_pe_imports", "inspect_pe_resources", "inspect_pe_certificates", "inspect_pe_load_config",
		}, nativeTools...),
		ToolFamilies: nativeFamilies,
		PathRoot:     sampleRoot,
		Tiers:        nativeTiers,
	},
}

func For(kind string) (Profile, bool) {
	found, ok := profiles[filekind.Kind(kind)]
	return found, ok
}

func Kinds() []string {
	kinds := make([]string, 0, len(profiles))
	for kind := range profiles {
		kinds = append(kinds, string(kind))
	}
	sort.Strings(kinds)
	return kinds
}

func Covers(accepted filekind.Set) (missing []string) {
	for _, kind := range accepted.Names() {
		if _, ok := profiles[filekind.Kind(kind)]; !ok {
			missing = append(missing, kind)
		}
	}
	return missing
}
