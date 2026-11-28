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
	nativeTimeout  = 25 * time.Minute
)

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
	MaxSteps     int
	Timeout      time.Duration
	MemoryBytes  int64
}

func (p Profile) Directory() string {
	return imageRoot + string(p.Kind)
}

func (p Profile) ToolPatch() string {
	return p.Directory() + "/" + toolPatch
}

func (p Profile) Command() []string {
	return []string{"dsh", "--profile", "headless", "--patch", BasePatch, "--patch", p.ToolPatch(), "--json", p.Task}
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
	},
	filekind.ELF: {
		Kind:         filekind.ELF,
		SampleTarget: nativeSample,
		Task:         "Analyze the Linux ELF program at " + nativeSample + ".",
		Tools: append([]string{
			"inspect_native_initializers", "inspect_elf_dependencies", "inspect_elf_notes",
		}, nativeTools...),
		ToolFamilies: nativeFamilies,
		Timeout:      nativeTimeout,
	},
	filekind.PE: {
		Kind:         filekind.PE,
		SampleTarget: nativeSample,
		Task:         "Analyze the Windows PE program at " + nativeSample + ".",
		Tools: append([]string{
			"inspect_pe_imports", "inspect_pe_resources", "inspect_pe_certificates", "inspect_pe_load_config",
		}, nativeTools...),
		ToolFamilies: nativeFamilies,
		Timeout:      nativeTimeout,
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
