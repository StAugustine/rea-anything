package main

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

type bundled struct {
	name     string
	body     string
	kind     byte
	compress bool
}

func rawDeflate(t *testing.T, data string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer, err := flate.NewWriter(&buffer, flate.BestSpeed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte(data)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func bundleName(name string) []byte {
	length := len(name)
	if length < 0x80 {
		return append([]byte{byte(length)}, name...)
	}
	return append([]byte{byte(length&0x7f) | 0x80, byte(length >> 7)}, name...)
}

func bundleOf(t *testing.T, major uint32, files ...bundled) []byte {
	t.Helper()
	host := []byte(peBytes(512))
	host = append(host, make([]byte, 8)...)
	pointerAt := len(host) - 8
	host = append(host, bundleSignature...)
	host = append(host, make([]byte, 64)...)
	var manifest []byte
	manifest = binary.LittleEndian.AppendUint32(manifest, major)
	manifest = binary.LittleEndian.AppendUint32(manifest, 0)
	manifest = binary.LittleEndian.AppendUint32(manifest, uint32(len(files)))
	manifest = append(manifest, bundleName("bundle-id")...)
	if major >= bundleExtraMin {
		manifest = append(manifest, make([]byte, bundleExtraBytes)...)
	}
	data := host
	for _, file := range files {
		stored, compressed := []byte(file.body), uint64(0)
		if file.compress {
			stored = rawDeflate(t, file.body)
			compressed = uint64(len(stored))
		}
		manifest = binary.LittleEndian.AppendUint64(manifest, uint64(len(data)))
		manifest = binary.LittleEndian.AppendUint64(manifest, uint64(len(file.body)))
		if major >= bundleCompressedMin {
			manifest = binary.LittleEndian.AppendUint64(manifest, compressed)
		}
		manifest = append(manifest, file.kind)
		manifest = append(manifest, bundleName(file.name)...)
		data = append(data, stored...)
	}
	binary.LittleEndian.PutUint64(data[pointerAt:], uint64(len(data)))
	return append(data, manifest...)
}

func managedAssembly(marker string) string {
	return managedPE(pe32Magic, pe32Directories, 16, 0x2008, 72) + marker
}

func demoBundleFiles() []bundled {
	return []bundled{
		{name: "Tool.dll", body: managedAssembly("main assembly"), kind: bundleTypeAssembly},
		{name: "Tool.Core.dll", body: managedAssembly(strings.Repeat("core ", 200)), kind: bundleTypeAssembly, compress: true},
		{name: "System.Private.CoreLib.dll", body: managedAssembly(strings.Repeat("runtime ", 400)), kind: bundleTypeAssembly, compress: true},
		{name: "zh-Hans/System.Windows.Forms.resources.dll", body: managedAssembly("satellite"), kind: bundleTypeAssembly, compress: true},
		{name: "coreclr.dll", body: peBytes(64), kind: 2},
		{name: "Newtonsoft.Json.dll", body: managedAssembly("third party"), kind: bundleTypeAssembly, compress: true},
		{name: "Tool.deps.json", body: "{}", kind: 3},
		{name: "Tool.runtimeconfig.json", body: "{}", kind: bundleTypeConfig},
	}
}

func TestSingleFileBundleYieldsOnlyTheApplicationsOwnAssemblies(t *testing.T) {
	for _, major := range []uint32{1, 2, 6} {
		files := demoBundleFiles()
		if major < bundleCompressedMin {
			for i := range files {
				files[i].compress = false
			}
		}
		manifest, out, err := unpack(t, bundleOf(t, major, files...), roomyPackage())
		if err != nil {
			t.Fatalf("version %d: %v", major, err)
		}
		pkg := manifest.Package
		if manifest.Format != FormatNetBundle || pkg == nil || pkg.Name != "Tool" || pkg.MainProgram != "Tool.dll" || pkg.NetBundle.Files != 8 ||
			strings.Join(pkg.NetBundle.Own, ",") != "Tool.Core.dll,Tool.dll" || pkg.NetBundle.Frameworks != 3 || pkg.NetBundle.Others != 1 {
			t.Fatalf("version %d: %+v %+v", major, pkg, pkg.NetBundle)
		}
		if got := writtenUnder(t, out); got != "Tool.Core.dll Tool.dll" {
			t.Fatalf("version %d: wrote %q", major, got)
		}
		choice, err := ChoosePreferring(out, manifest.Files, preferredProgram(manifest))
		if err != nil || choice.Primary.Path != "Tool.dll" || choice.Primary.Kind != KindDotNet {
			t.Fatalf("version %d: %+v %v", major, choice.Primary, err)
		}
		if len(pkg.Findings) != 2 || !strings.Contains(pkg.Findings[0].Summary, "Tool.dll") || !strings.Contains(pkg.Findings[0].Summary, "3 个文件是随包携带的") || !strings.Contains(pkg.Findings[1].Summary, "Newtonsoft.Json.dll") {
			t.Fatalf("version %d: %+v", major, pkg.Findings)
		}
		for _, finding := range pkg.Findings {
			if utf8.RuneCountInString(finding.Label) > labelRunes || utf8.RuneCountInString(finding.Summary) > summaryRunes || len(finding.Evidence) == 0 {
				t.Errorf("finding outside the limits the server enforces: %+v", finding)
			}
		}
	}
}

func TestMalformedAndHostileBundlesAreRefused(t *testing.T) {
	good := bundleOf(t, 6, demoBundleFiles()...)
	pointer := bytes.Index(good, bundleSignature) - 8
	header := int(binary.LittleEndian.Uint64(good[pointer:]))
	patched := func(change func(data []byte)) []byte {
		copied := bytes.Clone(good)
		change(copied)
		return copied
	}
	bomb := demoBundleFiles()
	bomb[0].body = managedAssembly(strings.Repeat("0", 2<<20))
	bomb[0].compress = true
	lying := bundleOf(t, 6, bundled{name: "Tool.dll", body: managedAssembly(strings.Repeat("0", 4096)), kind: bundleTypeAssembly, compress: true}, bundled{name: "Tool.runtimeconfig.json", body: "{}", kind: bundleTypeConfig})
	lyingHeader := int(binary.LittleEndian.Uint64(lying[bytes.Index(lying, bundleSignature)-8:]))
	binary.LittleEndian.PutUint64(lying[lyingHeader+12+10+bundleExtraBytes+8:], 16)
	cases := map[string]struct {
		data []byte
		want error
	}{
		"manifest past the end":     {patched(func(d []byte) { binary.LittleEndian.PutUint64(d[pointer:], 1<<40) }), ErrBadBundle},
		"absurd file count":         {patched(func(d []byte) { binary.LittleEndian.PutUint32(d[header+8:], 1<<30) }), ErrBadBundle},
		"negative file count":       {patched(func(d []byte) { binary.LittleEndian.PutUint32(d[header+8:], 0xffffffff) }), ErrBadBundle},
		"version zero":              {patched(func(d []byte) { binary.LittleEndian.PutUint32(d[header:], 0) }), ErrBadBundle},
		"truncated manifest":        {good[:len(good)-9], ErrBadBundle},
		"file outside the bundle":   {patched(func(d []byte) { binary.LittleEndian.PutUint64(d[header+12+10+bundleExtraBytes:], 1<<40) }), ErrBadBundle},
		"no runtime configuration":  {bundleOf(t, 6, demoBundleFiles()[:6]...), ErrBadBundle},
		"application assembly gone": {bundleOf(t, 6, demoBundleFiles()[1:]...), ErrBadBundle},
		"path climbing out":         {bundleOf(t, 6, bundled{name: "Tool.dll", body: managedAssembly(""), kind: bundleTypeAssembly}, bundled{name: "Tool.../../x.dll", body: "x", kind: bundleTypeAssembly}, bundled{name: "Tool.runtimeconfig.json", body: "{}", kind: bundleTypeConfig}), ErrUnsafePath},
		"decompression bomb":        {bundleOf(t, 6, bomb...), ErrFileTooLarge},
		"more data than declared":   {lying, nil},
	}
	for name, tc := range cases {
		manifest, out, err := unpack(t, tc.data, roomyPackage())
		if name == "more data than declared" {
			if err != nil {
				continue
			}
			if size := manifest.Files[0].Size; size > 17 {
				t.Errorf("%s: wrote %d bytes for a file declared as 16", name, size)
			}
			continue
		}
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", name, err, tc.want)
		}
		if left := filesUnder(t, out); len(left) != 0 {
			t.Errorf("%s: left %v behind", name, left)
		}
	}
}

func TestOrdinaryProgramsAreNotMistakenForBundles(t *testing.T) {
	for name, data := range map[string]string{
		"plain program":                peBytes(4096),
		"signature without a manifest": peBytes(512) + strings.Repeat("\x00", 8) + string(bundleSignature) + strings.Repeat("\x00", 64),
		"signature at the very start":  "MZ" + string(bundleSignature),
	} {
		if _, _, err := unpack(t, []byte(data), roomyPackage()); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
