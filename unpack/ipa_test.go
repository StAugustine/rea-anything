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
