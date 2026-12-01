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

var androidTiers = []Tier{
	{UpToBytes: 4 * megabyte, Timeout: 10 * time.Minute, MemoryBytes: 6 * gigabyte},
	{UpToBytes: 40 * megabyte, Timeout: 20 * time.Minute, MemoryBytes: 6 * gigabyte},
	{UpToBytes: 1 << 62, Timeout: 30 * time.Minute, MemoryBytes: 6 * gigabyte},
}

const (
	SampleRoot   = "/in"
	PreparedRoot = "/tmp/prepared"
	prepared     = PreparedRoot + "/sample"
	PathRoots    = SampleRoot + "," + PreparedRoot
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
	Conventions  filekind.Kind
	SampleTarget string
	Subject      string
	Task         string
	Tools        []string
	ToolFamilies string
	Require      []string
	MaxPageRows  int
	Scratch      string
	MetadataOnly bool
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
	if p.Conventions != "" {
		return imageRoot + string(p.Conventions)
	}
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

var javaTools = []string{"search_android_classes", "inspect_android_class", "inspect_android_method", "trace_android_references"}

func javaArchive(kind filekind.Kind, subject string) Profile {
	return Profile{
		Kind:         kind,
		Conventions:  filekind.JAR,
		SampleTarget: nativeSample,
		Subject:      subject,
		Task:         "Analyze the " + subject + " at " + prepared + ".apk.",
		Tools:        javaTools,
		ToolFamilies: "android",
		Prepare:      []string{"unpack", "-jar", "-in", nativeSample, "-out", PreparedRoot},
	}
}

var profiles = map[filekind.Kind]Profile{
	filekind.JAR: javaArchive(filekind.JAR, "Java archive"),
	filekind.WAR: javaArchive(filekind.WAR, "Java web application archive"),
	filekind.APK: {
		Kind:         filekind.APK,
		SampleTarget: "/in/sample.apk",
		Subject:      "Android APK",
		Task:         "Analyze the Android APK at /in/sample.apk.",
		Prepare:      []string{"unpack", "-apk", "-in", "/in/sample.apk"},
		Tools: []string{
			"inspect_android_package", "search_android_classes", "inspect_android_class",
			"inspect_android_method", "trace_android_references", "inspect_android_jni_bindings",
		},
		ToolFamilies: "android",
		Tiers:        androidTiers,
	},
	filekind.ASAR: {
		Kind:         filekind.ASAR,
		SampleTarget: nativeSample,
		Subject:      "packaged JavaScript application",
		Task:         "Analyze the packaged JavaScript application in the directory " + PreparedRoot + "/app.",
		Tools:        []string{"analyze_javascript_application", "inspect_analysis_view", "trace_application_feature", "trace_javascript_semantics"},
		ToolFamilies: "electron,application,artifact,session",
		Prepare:      []string{"unpack", "-app", "-in", nativeSample, "-out", PreparedRoot},
	},
	filekind.DotNet: {
		Kind:         filekind.DotNet,
		SampleTarget: nativeSample,
		Subject:      ".NET assembly",
		Task:         "Analyze the .NET assembly at " + nativeSample + ".",
		Tools:        []string{"inspect_managed_artifact", "inspect_managed_members", "inspect_managed_native_boundaries", "inspect_analysis_view"},
		ToolFamilies: "managed,application",
		Require:      []string{"inspect_managed_artifact.detail=summary", "inspect_managed_members.detail=summary"},
		MaxPageRows:  64,
		MetadataOnly: true,
	},
	filekind.ELF: {
		Kind:         filekind.ELF,
		SampleTarget: nativeSample,
		Subject:      "Linux ELF program",
		Task:         "Analyze the Linux ELF program at " + nativeSample + ".",
		Tools: append([]string{
			"inspect_native_initializers", "inspect_elf_dependencies", "inspect_elf_notes",
		}, nativeTools...),
		ToolFamilies: nativeFamilies,
		Tiers:        nativeTiers,
	},
	filekind.MachO: {
		Kind:         filekind.MachO,
		SampleTarget: nativeSample,
		Subject:      "Mach-O program",
		Task:         "Analyze the Mach-O program at " + prepared + ".",
		Tools: append([]string{
			"inspect_native_initializers", "trace_dylib_resolution", "get_objc_classes",
		}, machOTools...),
		ToolFamilies: nativeFamilies,
		Prepare:      []string{"unpack", "-thin", "-in", nativeSample, "-out", PreparedRoot},
		Tiers:        nativeTiers,
	},
	filekind.PE: {
		Kind:         filekind.PE,
		SampleTarget: nativeSample,
		Subject:      "Windows PE program",
		Task:         "Analyze the Windows PE program at " + nativeSample + ".",
		Tools: append([]string{
			"inspect_pe_imports", "inspect_pe_resources", "inspect_pe_certificates", "inspect_pe_load_config",
		}, nativeTools...),
		ToolFamilies: nativeFamilies,
		Tiers:        nativeTiers,
	},
}

const (
	ArchiveSample   = "/in/sample"
	ScratchRoot     = "/scratch"
	UnpackedRoot    = ScratchRoot + "/unpacked"
	unpackedCeiling = "2147483648"
)

var archiveKinds = []filekind.Kind{filekind.ZIP, filekind.GZIP, filekind.TAR, filekind.XZ, filekind.DEB, filekind.RPM, filekind.AppImage, filekind.XAPK, filekind.APKS, filekind.Electron, filekind.IPA, filekind.XAR, filekind.NetBundle, filekind.DMG, filekind.MSI, filekind.SevenZip, filekind.NSIS, filekind.Inno}

var unpackableInside = []filekind.Kind{filekind.ELF, filekind.PE, filekind.MachO, filekind.APK, filekind.ASAR, filekind.JAR, filekind.DotNet}

var preparedTarget = map[filekind.Kind]string{filekind.APK: prepared + ".apk", filekind.JAR: prepared + ".apk", filekind.ASAR: PreparedRoot + "/app"}

func targetInside(kind filekind.Kind) string {
	if target, ok := preparedTarget[kind]; ok {
		return target
	}
	return prepared
}

func IsArchive(kind string) bool {
	for _, archive := range archiveKinds {
		if string(archive) == kind {
			return true
		}
	}
	return false
}

func InspectArchive() []string {
	return []string{"unpack", "-in", ArchiveSample, "-out", UnpackedRoot, "-max-total-bytes", unpackedCeiling, "-choose"}
}

func InsideArchive(kind string) (Profile, bool) {
	for _, allowed := range unpackableInside {
		if string(allowed) != kind {
			continue
		}
		inner := profiles[allowed]
		inner.SampleTarget = ArchiveSample
		inner.Task = "Analyze the " + inner.Subject + " at " + targetInside(allowed) + ". It was taken out of an archive the user uploaded."
		inner.Prepare = []string{"unpack", "-in", ArchiveSample, "-out", UnpackedRoot, "-max-total-bytes", unpackedCeiling, "-choose", "-prepare", PreparedRoot, "-expect", kind}
		inner.Scratch = ScratchRoot
		return inner, true
	}
	return Profile{}, false
}

const encryptedNote = " Its code section is encrypted and cannot be read. Do not try to decompile it and do not explain how it could be decrypted. Report only what the headers, load commands, linked libraries and readable strings show, emit a packer finding only if none says so already, and declare the encrypted limitation in the overview."

const iosNote = " It is the main executable of an iOS app the user uploaded as an IPA; what the package declares is already reported."

func (p Profile) FromIOSApp() Profile {
	p.Task += iosNote
	return p
}

const macAppNote = " It is the main executable of a macOS app bundle the user uploaded inside an archive; what the bundle declares is already reported."

func (p Profile) FromMacApp() Profile {
	p.Task += macAppNote
	return p
}

func (p Profile) WithEncryptedCode() Profile {
	p.Task += encryptedNote
	return p
}

const (
	SupportFull        = "full"
	SupportMetadata    = "metadata"
	SupportUnsupported = "unsupported"
)

func Support(kind string, accepted filekind.Set) string {
	if !accepted[filekind.Kind(kind)] {
		return SupportUnsupported
	}
	if kind == string(filekind.NetBundle) {
		return SupportMetadata
	}
	if IsArchive(kind) {
		return SupportFull
	}
	found, ok := profiles[filekind.Kind(kind)]
	switch {
	case !ok:
		return SupportUnsupported
	case found.MetadataOnly:
		return SupportMetadata
	}
	return SupportFull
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
		if _, ok := profiles[filekind.Kind(kind)]; !ok && !IsArchive(kind) {
			missing = append(missing, kind)
		}
	}
	return missing
}
