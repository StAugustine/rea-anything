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
