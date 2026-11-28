package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

const demoEntitlements = `<plist><dict><key>application-identifier</key><string>T.org.example.demo</string><key>get-task-allow</key><true/><key> padded </key><true/></dict></plist>`

func signatureBlob(entitlements string) []byte {
	inner := binary.BigEndian.AppendUint32(nil, signatureEntitlement)
	inner = binary.BigEndian.AppendUint32(inner, uint32(8+len(entitlements)))
	inner = append(inner, entitlements...)
	blob := binary.BigEndian.AppendUint32(nil, signatureSuperBlob)
	blob = binary.BigEndian.AppendUint32(blob, uint32(20+len(inner)))
	blob = binary.BigEndian.AppendUint32(blob, 1)
	blob = binary.BigEndian.AppendUint32(blob, entitlementSlot)
	blob = binary.BigEndian.AppendUint32(blob, 20)
	return append(blob, inner...)
}

func iosProgram(cryptID uint32, signature []byte) string {
	var commands []byte
	count := uint32(1)
	commands = binary.LittleEndian.AppendUint32(commands, loadEncryptionInfo64)
	commands = binary.LittleEndian.AppendUint32(commands, 24)
	commands = binary.LittleEndian.AppendUint32(commands, 4096)
	commands = binary.LittleEndian.AppendUint32(commands, 4096)
	commands = binary.LittleEndian.AppendUint32(commands, cryptID)
	commands = binary.LittleEndian.AppendUint32(commands, 0)
	const headerBytes = 32
	if signature != nil {
		count++
		commands = binary.LittleEndian.AppendUint32(commands, loadCodeSignature)
		commands = binary.LittleEndian.AppendUint32(commands, 16)
		commands = binary.LittleEndian.AppendUint32(commands, uint32(headerBytes+len(commands)+8))
		commands = binary.LittleEndian.AppendUint32(commands, uint32(len(signature)))
	}
	header := []byte("\xcf\xfa\xed\xfe")
	for _, field := range []uint32{cpuTypeARM64, 0, 2, count, uint32(len(commands)), 0, 0} {
		header = binary.LittleEndian.AppendUint32(header, field)
	}
	return string(header) + string(commands) + string(signature)
}

func demoBundle(program string, extra ...entry) []entry {
	return append([]entry{
		{name: "Payload/Demo.app/Info.plist", body: string(demoInfo())},
		{name: "Payload/Demo.app/Demo", body: program},
		{name: "Payload/Demo.app/Assets.car", body: "assets"},
	}, extra...)
}

func extractBundle(t *testing.T, entries ...entry) (Manifest, string, error) {
	t.Helper()
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	manifest, err := Extract(writeArchive(t, dir, "demo.ipa", entries...), out, DefaultLimits())
	return manifest, out, err
}

func findingBy(t *testing.T, findings []Finding, category string) Finding {
	t.Helper()
	for _, finding := range findings {
		if finding.Category == category {
			return finding
		}
	}
	t.Fatalf("no %s finding in %+v", category, findings)
	return Finding{}
}

func TestAppBundleIsDescribedFromItsInfoSignatureAndLayout(t *testing.T) {
	manifest, _, err := extractBundle(t, demoBundle(iosProgram(0, signatureBlob(demoEntitlements)),
		entry{name: "Payload/Demo.app/embedded.mobileprovision", body: "profile"},
		entry{name: "Payload/Demo.app/Frameworks/Alamofire.framework/Alamofire", body: machoBytes(64)},
		entry{name: "Payload/Demo.app/Frameworks/libswiftCore.dylib", body: machoBytes(64)},
		entry{name: "Payload/Demo.app/PlugIns/Share.appex/Share", body: machoBytes(64)})...)
	if err != nil {
		t.Fatal(err)
	}
	pkg := manifest.Package
	if pkg == nil || pkg.Format != FormatIPA || pkg.Name != "org.example.demo" || pkg.Version != "2.1" || pkg.Encrypted || pkg.MainProgram != "Payload/Demo.app/Demo" {
		t.Fatalf("%+v", pkg)
	}
	bundle := pkg.Bundle
	if bundle.Name != "演示" || bundle.MinimumOS != "15.0" || !bundle.Signed || !bundle.Debuggable || !bundle.Provisioned || !bundle.ArbitraryHTTP ||
		strings.Join(bundle.Entitlements, ",") != "application-identifier,get-task-allow" ||
		strings.Join(bundle.Frameworks, ",") != "Alamofire.framework,libswiftCore.dylib" || strings.Join(bundle.Extensions, ",") != "Share.appex" ||
		strings.Join(bundle.Schemes, ",") != "demo,demo-auth" || strings.Join(bundle.Usage, ",") != "NSCameraUsageDescription,NSMadeUpUsageDescription" {
		t.Fatalf("%+v", bundle)
	}
	if len(pkg.Findings) != 5 {
		t.Fatalf("%+v", pkg.Findings)
	}
	checks := map[string][]string{
		"identity":   {"org.example.demo", "2.1", "iOS 15.0"},
		"permission": {"相机（NSCameraUsageDescription）", "NSMadeUpUsageDescription"},
		"signature":  {"get-task-allow", "开发构建", "embedded.mobileprovision", "没有验证"},
		"component":  {"Alamofire.framework", "Share.appex", "只分析主程序"},
		"behavior":   {"demo-auth", "audio", "NSAllowsArbitraryLoads"},
	}
	for category, expected := range checks {
		finding := findingBy(t, pkg.Findings, category)
		for _, want := range expected {
			if !strings.Contains(finding.Summary, want) {
				t.Errorf("%s lacks %q: %s", category, want, finding.Summary)
			}
		}
		if utf8.RuneCountInString(finding.Label) > labelRunes || utf8.RuneCountInString(finding.Summary) > summaryRunes || len(finding.Evidence) == 0 {
			t.Errorf("%s is outside the limits the server enforces: %+v", category, finding)
		}
	}
	encoded, err := json.Marshal(pkg.Findings)
	if err != nil || bytes.Contains(encoded, []byte("padded")) {
		t.Fatalf("a key that is not a clean identifier reached a finding: %s", encoded)
	}
}

func TestEncryptedProgramIsFlaggedAndUnsignedOneSaysSo(t *testing.T) {
	manifest, _, err := extractBundle(t, demoBundle(iosProgram(1, signatureBlob(demoEntitlements)))...)
	if err != nil {
		t.Fatal(err)
	}
	if !manifest.Package.Encrypted || !strings.Contains(findingBy(t, manifest.Package.Findings, "packer").Summary, "加密") {
		t.Fatalf("%+v", manifest.Package)
	}
	manifest, _, err = extractBundle(t, demoBundle(iosProgram(0, nil))...)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Package.Encrypted || manifest.Package.Bundle.Signed || findingBy(t, manifest.Package.Findings, "signature").Label != "没有代码签名" {
		t.Fatalf("%+v", manifest.Package.Bundle)
	}
	for _, finding := range manifest.Package.Findings {
		if finding.Category == "packer" || finding.Category == "component" {
			t.Errorf("unexpected finding: %+v", finding)
		}
	}
	manifest, _, err = extractBundle(t, demoBundle(iosProgram(0, signatureBlob("<plist><dict/></plist>")))...)
	if err != nil || !manifest.Package.Bundle.Signed || !strings.Contains(findingBy(t, manifest.Package.Findings, "signature").Summary, "没有读到权限声明") {
		t.Fatalf("a signature without entitlements: %+v %v", manifest.Package, err)
	}
	damaged := signatureBlob(demoEntitlements)
	binary.BigEndian.PutUint32(damaged[8:], 9000)
	manifest, _, err = extractBundle(t, demoBundle(iosProgram(0, damaged))...)
	if err != nil || !manifest.Package.Bundle.Signed || len(manifest.Package.Bundle.Entitlements) != 0 {
		t.Fatalf("a damaged signature is reported as present but unreadable: %+v %v", manifest.Package, err)
	}
}

func TestZipsThatAreNotOneAppBundleAreLeftAlone(t *testing.T) {
	for name, entries := range map[string][]entry{
		"plain zip":         {{name: "tool", body: machoBytes(64)}},
		"plist too deep":    {{name: "Payload/Demo.app/Sub/Info.plist", body: string(demoInfo())}, {name: "x", body: machoBytes(64)}},
		"two app bundles":   append(demoBundle(iosProgram(0, nil)), entry{name: "Payload/Other.app/Info.plist", body: string(demoInfo())}),
		"not under payload": {{name: "Demo.app/Info.plist", body: string(demoInfo())}, {name: "Demo.app/Demo", body: machoBytes(64)}},
	} {
		manifest, _, err := extractBundle(t, entries...)
		if err != nil || manifest.Package != nil {
			t.Errorf("%s: %+v %v", name, manifest.Package, err)
		}
	}
}

func TestBrokenAppBundlesAreRefusedAndLeaveNothingBehind(t *testing.T) {
	noExecutable := &plistWriter{}
	noExecutableTop := noExecutable.dictionary(noExecutable.text("CFBundleIdentifier"), noExecutable.text("org.example.demo"))
	escaping := &plistWriter{}
	escapingTop := escaping.dictionary(escaping.text("CFBundleIdentifier"), escaping.text("org.example.demo"), escaping.text("CFBundleExecutable"), escaping.text("../Other"))
	cases := map[string][]entry{
		"info is not a plist":       {{name: "Payload/Demo.app/Info.plist", body: "hello"}, {name: "Payload/Demo.app/Demo", body: iosProgram(0, nil)}},
		"no executable named":       {{name: "Payload/Demo.app/Info.plist", body: string(noExecutable.bytes(noExecutableTop))}, {name: "Payload/Demo.app/Demo", body: iosProgram(0, nil)}},
		"executable outside bundle": {{name: "Payload/Demo.app/Info.plist", body: string(escaping.bytes(escapingTop))}, {name: "Payload/Other", body: iosProgram(0, nil)}},
		"executable missing":        {{name: "Payload/Demo.app/Info.plist", body: string(demoInfo())}, {name: "Payload/Demo.app/Other", body: iosProgram(0, nil)}},
		"executable is not mach-o":  {{name: "Payload/Demo.app/Info.plist", body: string(demoInfo())}, {name: "Payload/Demo.app/Demo", body: "#!/bin/sh\necho"}},
	}
	for name, entries := range cases {
		_, out, err := extractBundle(t, entries...)
		if !errors.Is(err, ErrBadPackage) {
			t.Errorf("%s: %v", name, err)
		}
		if left := filesUnder(t, out); len(left) != 0 {
			t.Errorf("%s: left %v behind", name, left)
		}
	}
}

func TestAppBundleGoesThroughThePipelineWithItsMainProgramChosen(t *testing.T) {
	dir := t.TempDir()
	archive := writeArchive(t, dir, "demo.ipa", demoBundle(iosProgram(1, signatureBlob(demoEntitlements)),
		entry{name: "Payload/Demo.app/PlugIns/Share.appex/Share", body: iosProgram(0, nil) + strings.Repeat("\x00", 4096)})...)
	var stdout, stderr bytes.Buffer
	prepared := filepath.Join(dir, "prepared")
	if err := run([]string{"-in", archive, "-out", filepath.Join(dir, "unpacked"), "-choose", "-prepare", prepared, "-expect", KindMachO}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	var printed summary
	if err := json.Unmarshal(stdout.Bytes(), &printed); err != nil {
		t.Fatal(err)
	}
	if printed.Choice.Primary.Path != "Payload/Demo.app/Demo" || printed.Package == nil || !printed.Package.Encrypted || printed.Package.Format != FormatIPA {
		t.Fatalf("%+v %+v", printed.Choice.Primary, printed.Package)
	}
	if got := writtenUnder(t, prepared); got != "sample" {
		t.Fatalf("prepared: %q", got)
	}
}

func macBundle(program string, extra ...entry) []entry {
	w := &plistWriter{}
	top := w.dictionary(
		w.text("CFBundleIdentifier"), w.text("org.example.desk"),
		w.text("CFBundleName"), w.text("Desk"),
		w.text("CFBundleShortVersionString"), w.text("4.0"),
		w.text("CFBundleVersion"), w.text("400"),
		w.text("LSMinimumSystemVersion"), w.text("13.0"),
		w.text("MinimumOSVersion"), w.text("99.0"),
		w.text("CFBundleExecutable"), w.text("Desk"),
		w.text("NSMicrophoneUsageDescription"), w.text("to listen"),
	)
	return append([]entry{
		{name: "Desk.app/Contents/Info.plist", body: string(w.bytes(top))},
		{name: "Desk.app/Contents/MacOS/Desk", body: program},
	}, extra...)
}

func TestDesktopAppBundleIsDescribedTheSameWayFromItsOwnLayout(t *testing.T) {
	sandbox := `<plist><dict><key>com.apple.security.app-sandbox</key><true/><key>com.apple.security.device.audio-input</key><true/></dict></plist>`
	manifest, out, err := extractBundle(t, macBundle(iosProgram(0, signatureBlob(sandbox)),
		entry{name: "Desk.app/Contents/Frameworks/Sparkle.framework/Sparkle", body: machoBytes(64)},
		entry{name: "Desk.app/Contents/Frameworks/Desk Helper.app/Contents/Info.plist", body: "not a plist"},
		entry{name: "Desk.app/Contents/Frameworks/Desk Helper.app/Contents/MacOS/Desk Helper", body: machoBytes(64)},
		entry{name: "Desk.app/Contents/PlugIns/Share.appex/Contents/MacOS/Share", body: machoBytes(64)},
		entry{name: "Desk.app/Contents/embedded.provisionprofile", body: "profile"})...)
	if err != nil {
		t.Fatal(err)
	}
	pkg := manifest.Package
	if pkg == nil || pkg.Format != FormatMacApp || pkg.MainProgram != "Desk.app/Contents/MacOS/Desk" || !pkg.Bundle.Desktop || pkg.Bundle.MinimumOS != "13.0" ||
		!pkg.Bundle.Signed || !pkg.Bundle.Provisioned || strings.Join(pkg.Bundle.Frameworks, ",") != "Sparkle.framework" || strings.Join(pkg.Bundle.Extensions, ",") != "Share.appex" {
		t.Fatalf("%+v", pkg)
	}
	for category, expected := range map[string][]string{
		"identity":   {"macOS 应用包", "org.example.desk", "macOS 13.0"},
		"permission": {"麦克风"},
		"signature":  {"com.apple.security.app-sandbox", "声明了应用沙盒", "embedded.provisionprofile"},
		"component":  {"Sparkle.framework", "Share.appex"},
	} {
		finding := findingBy(t, pkg.Findings, category)
		for _, want := range expected {
			if !strings.Contains(finding.Summary, want) {
				t.Errorf("%s lacks %q: %s", category, want, finding.Summary)
			}
		}
		if strings.Contains(finding.Summary, "越狱") || strings.Contains(finding.Summary, "iOS") {
			t.Errorf("%s talks about phones: %s", category, finding.Summary)
		}
	}
	choice, err := Choose(out, manifest.Files)
	if err != nil || choice.Primary.Path != pkg.MainProgram {
		t.Fatalf("%+v %v", choice.Primary, err)
	}
	nested, _, err := extractBundle(t, append([]entry{{name: "release/v4/Desk.app/Contents/Info.plist", body: "x"}}, macBundle(iosProgram(0, nil))...)...)
	if err != nil || nested.Package != nil {
		t.Fatalf("two candidate bundles leave the archive undescribed: %+v %v", nested.Package, err)
	}
}

func TestDesktopBundleThatCannotBeReadIsAnalyzedWithoutADescription(t *testing.T) {
	for name, entries := range map[string][]entry{
		"info is not a plist":      {{name: "Desk.app/Contents/Info.plist", body: "hello"}, {name: "Desk.app/Contents/MacOS/Desk", body: machoBytes(64)}},
		"executable is elsewhere":  append(macBundle(iosProgram(0, nil))[:1], entry{name: "Desk.app/Contents/MacOS/Other", body: machoBytes(64)}),
		"executable is not mach-o": macBundle("#!/bin/sh\nexec ./real\n", entry{name: "Desk.app/Contents/MacOS/real", body: machoBytes(64)}),
	} {
		manifest, out, err := extractBundle(t, entries...)
		if err != nil || manifest.Package != nil {
			t.Errorf("%s: %+v %v", name, manifest.Package, err)
			continue
		}
		if _, err := Choose(out, manifest.Files); err != nil {
			t.Errorf("%s: the program in it is still analyzed: %v", name, err)
		}
	}
}
