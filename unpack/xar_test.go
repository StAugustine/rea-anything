package main

import (
	"archive/tar"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

type xarMember struct {
	path     string
	body     []byte
	deflated bool
}

func oldCpioOf(files ...cpioFile) []byte {
	var buffer bytes.Buffer
	write := func(name string, mode int, body string) {
		fmt.Fprintf(&buffer, "%s%06o%06o%06o%06o%06o%06o%06o%011o%06o%011o%s\x00%s", cpioMagicOld, 1, 1, mode, 0, 0, 1, 0, 0, len(name)+1, len(body), name, body)
	}
	for _, file := range files {
		write(file.name, file.mode, file.body)
	}
	write(cpioTrailer, 0, "")
	return buffer.Bytes()
}

func deflate(t *testing.T, data []byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zlib.NewWriter(&buffer)
	if _, err := writer.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func xarWithTOC(t *testing.T, toc string, heap []byte) []byte {
	t.Helper()
	compressed := deflate(t, []byte(toc))
	header := []byte(xarMagic)
	header = binary.BigEndian.AppendUint16(header, xarHeaderBytes)
	header = binary.BigEndian.AppendUint16(header, 1)
	header = binary.BigEndian.AppendUint64(header, uint64(len(compressed)))
	header = binary.BigEndian.AppendUint64(header, uint64(len(toc)))
	header = binary.BigEndian.AppendUint32(header, 1)
	return append(append(header, compressed...), heap...)
}

func xarOf(t *testing.T, members ...xarMember) []byte {
	t.Helper()
	var heap []byte
	type node struct {
		children map[string]*node
		order    []string
		entry    string
	}
	root := &node{children: map[string]*node{}}
	for _, member := range members {
		stored, style := member.body, "application/octet-stream"
		if member.deflated {
			stored, style = deflate(t, member.body), "application/x-gzip"
		}
		entry := fmt.Sprintf(`<data><length>%d</length><offset>%d</offset><size>%d</size><encoding style="%s"/></data><type>file</type>`, len(stored), len(heap), len(member.body), style)
		heap = append(heap, stored...)
		at := root
		parts := strings.Split(member.path, "/")
		for _, part := range parts {
			if at.children[part] == nil {
				at.children[part] = &node{children: map[string]*node{}}
				at.order = append(at.order, part)
			}
			at = at.children[part]
		}
		at.entry = entry
	}
	var render func(at *node) string
	render = func(at *node) string {
		var out strings.Builder
		for _, name := range at.order {
			child := at.children[name]
			if child.entry != "" {
				fmt.Fprintf(&out, "<file>%s<name>%s</name></file>", child.entry, name)
				continue
			}
			fmt.Fprintf(&out, "<file><type>directory</type><name>%s</name>%s</file>", name, render(child))
		}
		return out.String()
	}
	return xarWithTOC(t, `<?xml version="1.0" encoding="UTF-8"?><xar><toc>`+render(root)+`</toc></xar>`, heap)
}

const demoPackageInfo = `<pkg-info identifier="org.example.tool" version="3.2" install-location="/usr/local/bin" auth="root"><scripts><postinstall file="./postinstall"/></scripts></pkg-info>`

func demoInstaller(t *testing.T, directory string, payload []byte, script string) []byte {
	t.Helper()
	inside := func(name string) string {
		if directory == "" {
			return name
		}
		return directory + "/" + name
	}
	return xarOf(t,
		xarMember{path: inside("PackageInfo"), body: []byte(demoPackageInfo), deflated: true},
		xarMember{path: inside("Scripts"), body: gz(t, oldCpioOf(cpioFile{".", cpioDirectory | 0o755, ""}, cpioFile{"./postinstall", cpioRegular | 0o755, script}))},
		xarMember{path: inside("Payload"), body: payload},
		xarMember{path: inside("Bom"), body: []byte("bill of materials")})
}

func roomyPackage() Limits {
	return Limits{MaxTotalBytes: 1 << 20, MaxFileBytes: 1 << 19, MaxFiles: 64, MaxPathDepth: 8, MaxLayers: 3}
}

func TestInstallerPackageIsUnpackedAndDescribed(t *testing.T) {
	payload := gz(t, oldCpioOf(
		cpioFile{".", cpioDirectory | 0o755, ""},
		cpioFile{"./tool", cpioRegular | 0o755, machoBytes(300)},
		cpioFile{"./share", cpioDirectory | 0o755, ""},
		cpioFile{"./share/readme", cpioRegular | 0o644, "hello"},
		cpioFile{"./current", cpioSymlink | 0o777, "/usr/local/opt/tool/bin/tool"}))
	for name, directory := range map[string]string{"component package": "", "product archive": "tool-3.2.pkg"} {
		manifest, out, err := unpack(t, demoInstaller(t, directory, payload, "#!/bin/sh\nlaunchctl load /Library/LaunchDaemons/org.example.tool.plist\n"), roomyPackage())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		prefix := "data/"
		if directory != "" {
			prefix += directory + "/"
		}
		pkg := manifest.Package
		if manifest.Format != FormatPKG || pkg == nil || pkg.Name != "org.example.tool" || pkg.Version != "3.2" || len(pkg.Components) != 1 ||
			pkg.Components[0].Location != "/usr/local/bin" || !pkg.Components[0].AsRoot || pkg.Components[0].Directory != directory {
			t.Fatalf("%s: %+v", name, pkg)
		}
		if len(pkg.Scripts) != 1 || !strings.HasSuffix(pkg.Scripts[0].Name, "postinstall") || len(pkg.Scripts[0].Signals) != 2 {
			t.Fatalf("%s: %+v", name, pkg.Scripts)
		}
		if got := writtenUnder(t, out); !strings.Contains(got, prefix+"tool") || !strings.Contains(got, prefix+"share/readme") || strings.Contains(got, "current") || strings.Contains(got, "Bom") {
			t.Fatalf("%s: %q", name, got)
		}
		if len(manifest.SkippedLinks) != 1 || !strings.HasSuffix(manifest.SkippedLinks[0], "current") {
			t.Fatalf("%s: an absolute link in an installer payload is recorded, not followed: %v", name, manifest.SkippedLinks)
		}
		for category, want := range map[string]string{"identity": "org.example.tool", "install_script": "postinstall", "behavior": "/usr/local/bin", "signature": "没有签名"} {
			finding := findingBy(t, pkg.Findings, category)
			if !strings.Contains(finding.Summary+finding.Label, want) || utf8.RuneCountInString(finding.Label) > labelRunes || utf8.RuneCountInString(finding.Summary) > summaryRunes {
				t.Errorf("%s: %s: %+v", name, category, finding)
			}
		}
		choice, err := Choose(out, manifest.Files)
		if err != nil || choice.Primary.Path != prefix+"tool" || choice.Primary.Kind != KindMachO {
			t.Fatalf("%s: %+v %v", name, choice.Primary, err)
		}
	}
}

func TestMalformedAndHostileInstallerPackagesAreRefused(t *testing.T) {
	program := gz(t, oldCpioOf(cpioFile{"./tool", cpioRegular | 0o755, machoBytes(64)}))
	good := demoInstaller(t, "", program, "#!/bin/sh\n")
	withPayload := func(files ...cpioFile) []byte { return demoInstaller(t, "", gz(t, oldCpioOf(files...)), "#!/bin/sh\n") }
	hugeTOC := bytes.Clone(good)
	binary.BigEndian.PutUint64(hugeTOC[8:], 1<<40)
	noTrailer := oldCpioOf(cpioFile{"./tool", cpioRegular, machoBytes(64)})
	deep := "a"
	for i := 0; i < xarMaxDepth+2; i++ {
		deep += "/a"
	}
	cases := map[string]struct {
		data []byte
		want error
	}{
		"traversal in payload":    {withPayload(cpioFile{"../../etc/cron.d/x", cpioRegular, "x"}), ErrUnsafePath},
		"absolute path":           {withPayload(cpioFile{"/etc/cron.d/x", cpioRegular, "x"}), ErrUnsafePath},
		"link climbing out":       {withPayload(cpioFile{"./a/x", cpioSymlink, "../../../../outside"}), ErrUnsafeLink},
		"file through a link":     {withPayload(cpioFile{"./lib", cpioSymlink, "/opt"}, cpioFile{"./lib/x", cpioRegular, "x"}), ErrThroughLink},
		"device node":             {withPayload(cpioFile{"./dev/x", 0o020000 | 0o600, ""}), ErrUnsafeType},
		"bomb":                    {withPayload(cpioFile{"./bomb", cpioRegular, strings.Repeat("0", 1<<20)}), ErrFileTooLarge},
		"same file twice":         {withPayload(cpioFile{"./a", cpioRegular, "1"}, cpioFile{"./a", cpioRegular, "2"}), ErrDuplicate},
		"cpio without trailer":    {demoInstaller(t, "", gz(t, noTrailer[:len(noTrailer)-80]), ""), ErrBadPackage},
		"cpio fields not octal":   {demoInstaller(t, "", gz(t, []byte(cpioMagicOld+strings.Repeat("9", 70))), ""), ErrBadPackage},
		"payload is not archive":  {demoInstaller(t, "", gz(t, []byte("this is not an archive at all")), ""), ErrBadPackage},
		"pbzx payload":            {demoInstaller(t, "", []byte("pbzx\x00\x00\x00\x00\x01\x00\x00\x00rest"), ""), ErrUnsupported},
		"no package info":         {xarOf(t, xarMember{path: "Payload", body: program}), ErrBadPackage},
		"package info not xml":    {xarOf(t, xarMember{path: "PackageInfo", body: []byte("<<<")}, xarMember{path: "Payload", body: program}), ErrBadPackage},
		"no identifier":           {xarOf(t, xarMember{path: "PackageInfo", body: []byte(`<pkg-info version="1"/>`)}, xarMember{path: "Payload", body: program}), ErrBadPackage},
		"components nested deep":  {xarOf(t, xarMember{path: deep + "/PackageInfo", body: []byte(demoPackageInfo)}), ErrTooDeep},
		"directory named dot-dot": {xarWithTOC(t, `<xar><toc><file><type>directory</type><name>..</name></file></toc></xar>`, nil), ErrUnsafePath},
		"member past the end":     {xarWithTOC(t, `<xar><toc><file><data><length>99</length><offset>5</offset><encoding style="application/octet-stream"/></data><name>PackageInfo</name></file></toc></xar>`, []byte("short")), ErrBadPackage},
		"negative member offset":  {xarWithTOC(t, `<xar><toc><file><data><length>1</length><offset>-9</offset></data><name>PackageInfo</name></file></toc></xar>`, []byte("short")), ErrBadPackage},
		"unknown member encoding": {xarWithTOC(t, `<xar><toc><file><data><length>5</length><offset>0</offset><encoding style="application/x-lzma"/></data><name>PackageInfo</name></file></toc></xar>`, []byte("short")), ErrUnsupported},
		"table of contents claim": {hugeTOC, ErrBadPackage},
		"table of contents junk":  {append(bytes.Clone(good[:xarHeaderBytes]), bytes.Repeat([]byte("x"), len(good)-xarHeaderBytes)...), ErrBadPackage},
		"header only":             {good[:xarHeaderBytes], ErrBadPackage},
		"truncated header":        {good[:10], nil},
	}
	for name, tc := range cases {
		_, out, err := unpack(t, tc.data, roomyPackage())
		if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
			t.Errorf("%s: got %v, want %v", name, err, tc.want)
		}
		if left := filesUnder(t, out); len(left) != 0 {
			t.Errorf("%s: left %v behind", name, left)
		}
	}
}

func TestAbsoluteLinksAreToleratedOnlyInsideInstallerPayloads(t *testing.T) {
	control := []entry{{name: "control", body: sampleControl}}
	manifest, out, err := unpack(t, demoDeb(t, control, []entry{{name: "usr/bin/tool", body: elfBytes(10)}, {name: "usr/bin/alias", kind: tar.TypeSymlink, target: "/etc/alternatives/tool"}}), small())
	if err != nil || len(manifest.SkippedLinks) != 1 || strings.Contains(writtenUnder(t, out), "alias") {
		t.Fatalf("deb: %v %v", manifest.SkippedLinks, err)
	}
	if _, _, err := unpack(t, tarOf(t, entry{name: "alias", kind: tar.TypeSymlink, target: "/etc/passwd"}), small()); !errors.Is(err, ErrUnsafeLink) {
		t.Fatalf("an ordinary archive must still refuse absolute links: %v", err)
	}
	if _, _, err := unpack(t, demoDeb(t, control, []entry{{name: "usr/bin/alias", kind: tar.TypeLink, target: "/etc/shadow"}}), small()); !errors.Is(err, ErrUnsafeLink) {
		t.Fatalf("hard links to absolute paths stay refused: %v", err)
	}
}

func TestRealPackagesWithInstallScriptsReportWhatTheScriptsTouch(t *testing.T) {
	for name, tc := range map[string]struct {
		path    string
		script  string
		meaning string
	}{
		"deb": {filepath.Join("..", "samples", "deb", "cron_3.0pl1-137_amd64.deb"), "postinst", "注册开机启动脚本"},
		"rpm": {filepath.Join("..", "samples", "rpm", "cronie-1.6.1-4.fc38.x86_64.rpm"), "post", "systemd"},
	} {
		if _, err := os.Stat(tc.path); err != nil {
			t.Logf("%s: sample not downloaded; run tools/fetch-samples.sh --set prep", name)
			continue
		}
		manifest, err := Extract(tc.path, filepath.Join(t.TempDir(), "out"), DefaultLimits())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		found := false
		for _, script := range manifest.Package.Scripts {
			if script.Name == tc.script && strings.Contains(strings.Join(script.Signals, " "), tc.meaning) {
				found = true
			}
		}
		finding := findingBy(t, manifest.Package.Findings, "install_script")
		if !found || !strings.Contains(finding.Summary, "细节见证据") {
			t.Errorf("%s: %+v\n%s", name, manifest.Package.Scripts, finding.Summary)
		}
	}
}
