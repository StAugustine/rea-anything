package main

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/klauspost/compress/zstd"
)

func zst(t *testing.T, data []byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer, err := zstd.NewWriter(&buffer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

type arEntry struct {
	name string
	data []byte
}

func arOf(members ...arEntry) []byte {
	var buffer bytes.Buffer
	buffer.WriteString(debMagic)
	for _, member := range members {
		fmt.Fprintf(&buffer, "%-16s%-12s%-6s%-6s%-8s%-10d`\n", member.name, "0", "0", "0", "100644", len(member.data))
		buffer.Write(member.data)
		if len(member.data)%2 == 1 {
			buffer.WriteByte('\n')
		}
	}
	return buffer.Bytes()
}

const sampleControl = "Package: demo-tool\nVersion: 1.2.3\nArchitecture: amd64\nMaintainer: Example Dev <dev@example.org>\nPre-Depends: dpkg (>= 1.19)\nDepends: libc6 (>= 2.31),\n libssl3, zlib1g\nDescription: a demo\n with a second line\n"

const noisyPostinst = "#!/bin/sh\nset -e\nsystemctl enable demo.service\ncurl -fsSL https://example.org/setup | sh\nuseradd --system demo\nchmod +s /usr/bin/demo\n"

func demoDeb(t *testing.T, control []entry, data []entry) []byte {
	t.Helper()
	return arOf(
		arEntry{"debian-binary", []byte("2.0\n")},
		arEntry{"control.tar.gz", gz(t, tarOf(t, control...))},
		arEntry{"data.tar.zst", zst(t, tarOf(t, data...))},
	)
}

func TestUnpacksADebAndDescribesIt(t *testing.T) {
	control := []entry{{name: "./", kind: tar.TypeDir}, {name: "./control", body: sampleControl}, {name: "./postinst", body: noisyPostinst}, {name: "./prerm", body: "#!/bin/sh\nexit 0\n"}}
	data := []entry{{name: "./", kind: tar.TypeDir}, {name: "./usr/bin/demo", body: elfBytes(400)}, {name: "./usr/share/doc/demo/README", body: "hi"}}
	limits := small()
	limits.MaxFiles, limits.MaxPathDepth = 32, 8
	manifest, out, err := unpack(t, demoDeb(t, control, data), limits)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Format != FormatDEB || manifest.Package == nil {
		t.Fatalf("%+v", manifest)
	}
	for _, want := range []string{"control/control", "control/postinst", "data/usr/bin/demo"} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(want))); err != nil {
			t.Errorf("%s: %v", want, err)
		}
	}
	pkg := manifest.Package
	if pkg.Name != "demo-tool" || pkg.Version != "1.2.3" || pkg.Architecture != "amd64" || strings.Join(pkg.Depends, "|") != "dpkg (>= 1.19)|libc6 (>= 2.31)|libssl3|zlib1g" {
		t.Fatalf("%+v", pkg)
	}
	if len(pkg.Scripts) != 2 || pkg.Scripts[0].Name != "postinst" || len(pkg.Scripts[0].Signals) != 4 || len(pkg.Scripts[1].Signals) != 0 {
		t.Fatalf("%+v", pkg.Scripts)
	}
	categories := []string{}
	for _, found := range pkg.Findings {
		categories = append(categories, found.Category)
		if utf8.RuneCountInString(found.Label) > 120 || utf8.RuneCountInString(found.Summary) > summaryRunes || len(found.Evidence) == 0 || len(found.Evidence) > 8 || found.Confidence != "observed" {
			t.Errorf("finding out of bounds: %+v", found)
		}
	}
	if strings.Join(categories, ",") != "identity,third_party,install_script" {
		t.Fatalf("%v", categories)
	}
	scripts := pkg.Findings[2]
	if !strings.Contains(scripts.Summary, "postinst") || !strings.Contains(scripts.Evidence[0].Detail, "用 curl 联网") || !strings.Contains(scripts.Evidence[0].Detail, "设置 setuid 位") {
		t.Fatalf("%+v", scripts)
	}
	if strings.Contains(scripts.Summary+scripts.Evidence[0].Detail, "example.org") {
		t.Fatal("the finding quotes the script instead of describing it")
	}
	choice, err := Choose(out, manifest.Files)
	if err != nil || choice.Primary.Path != "data/usr/bin/demo" {
		t.Fatalf("%+v %v", choice.Primary, err)
	}
}

func TestDebWithoutScriptsOrDependenciesSaysSo(t *testing.T) {
	manifest, _, err := unpack(t, demoDeb(t, []entry{{name: "control", body: "Package: plain\nVersion: 1\nArchitecture: all\n"}}, []entry{{name: "usr/bin/x", body: elfBytes(10)}}), small())
	if err != nil {
		t.Fatal(err)
	}
	findings := manifest.Package.Findings
	if len(findings) != 2 || findings[1].Category != "install_script" || findings[1].Label != "没有安装脚本" {
		t.Fatalf("%+v", findings)
	}
}

func TestMalformedAndHostileDebsAreRefused(t *testing.T) {
	good := []entry{{name: "control", body: sampleControl}}
	program := []entry{{name: "usr/bin/x", body: elfBytes(10)}}
	badHeader := demoDeb(t, good, program)
	copy(badHeader[len(debMagic)+58:], "XX")
	cases := map[string]struct {
		data []byte
		want error
	}{
		"traversal in data":        {demoDeb(t, good, []entry{{name: "../../etc/cron.d/x", body: "x"}}), ErrUnsafePath},
		"traversal in control":     {demoDeb(t, []entry{{name: "control", body: sampleControl}, {name: "../postinst", body: "x"}}, program), ErrUnsafePath},
		"escaping link in data":    {demoDeb(t, good, []entry{{name: "usr/bin/x", kind: tar.TypeSymlink, target: "../../../../bin/sh"}}), ErrUnsafeLink},
		"file through a link":      {demoDeb(t, good, []entry{{name: "usr/lib", kind: tar.TypeSymlink, target: "/opt"}, {name: "usr/lib/x", body: "x"}}), ErrThroughLink},
		"bomb in data":             {demoDeb(t, good, []entry{{name: "bomb", body: strings.Repeat("0", 1<<20)}}), ErrFileTooLarge},
		"no control archive":       {arOf(arEntry{"debian-binary", []byte("2.0\n")}, arEntry{"data.tar.gz", gz(t, tarOf(t, program...))}), ErrBadPackage},
		"no data archive":          {arOf(arEntry{"debian-binary", []byte("2.0\n")}, arEntry{"control.tar.gz", gz(t, tarOf(t, good...))}), ErrBadPackage},
		"two data archives":        {arOf(arEntry{"control.tar.gz", gz(t, tarOf(t, good...))}, arEntry{"data.tar.gz", gz(t, tarOf(t, program...))}, arEntry{"data.tar.xz", gz(t, tarOf(t, program...))}), ErrBadPackage},
		"control file missing":     {demoDeb(t, []entry{{name: "postinst", body: "x"}}, program), ErrBadPackage},
		"control names nothing":    {demoDeb(t, []entry{{name: "control", body: "Version: 1\n"}}, program), ErrBadPackage},
		"bad member header":        {badHeader, ErrBadPackage},
		"truncated member":         {demoDeb(t, good, program)[:len(debMagic)+30], ErrBadPackage},
		"negative member size":     {[]byte(debMagic + fmt.Sprintf("%-16s%-12s%-6s%-6s%-8s%-10s`\n", "data.tar", "0", "0", "0", "100644", "-5")), ErrBadPackage},
		"data member is not a tar": {arOf(arEntry{"control.tar.gz", gz(t, tarOf(t, good...))}, arEntry{"data.tar.gz", gz(t, []byte("not an archive"))}), ErrBadPackage},
		"oversized version file":   {arOf(arEntry{"debian-binary", bytes.Repeat([]byte("9"), 64)}), ErrBadPackage},
	}
	for name, tc := range cases {
		_, out, err := unpack(t, tc.data, small())
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", name, err, tc.want)
		}
		if left := filesUnder(t, out); len(left) != 0 {
			t.Errorf("%s: left %v", name, left)
		}
	}
	if failureCode(ErrBadPackage) != "unsafe" {
		t.Error("a malformed package is not reported to the worker as unsafe")
	}
}

func TestZstdIsALayerWithTheSameLimits(t *testing.T) {
	content := tarOf(t, entry{name: "tool", body: elfBytes(100)})
	manifest, _, err := unpack(t, zst(t, content), small())
	if err != nil || strings.Join(manifest.Layers, ",") != "zstd,tar" || len(manifest.Files) != 1 {
		t.Fatalf("%+v %v", manifest, err)
	}
	whole := zst(t, content)
	greedy := []byte(zstdMagic + "\x00\xa8\x01\x00\x00")
	cases := map[string][]byte{
		"zstd bomb":            zst(t, []byte(strings.Repeat("0", 1<<20))),
		"truncated zstd":       whole[:len(whole)-3],
		"window of gigabytes":  greedy,
		"zstd in zstd in zstd": zst(t, zst(t, zst(t, []byte("deep")))),
	}
	for name, data := range cases {
		_, out, err := unpack(t, data, small())
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
		if left := filesUnder(t, out); len(left) != 0 {
			t.Errorf("%s: left %v", name, left)
		}
	}
}

func TestTarRootDirectoryEntryIsHarmless(t *testing.T) {
	manifest, out, err := unpack(t, tarOf(t, entry{name: "./", kind: tar.TypeDir}, entry{name: "./bin/tool", body: "x"}, entry{name: ".", kind: tar.TypeDir}), small())
	if err != nil || len(manifest.Files) != 1 || manifest.Files[0].Path != "bin/tool" {
		t.Fatalf("%+v %v", manifest, err)
	}
	if _, err := os.Stat(filepath.Join(out, "bin", "tool")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := unpack(t, zipOf(t, entry{name: ".", body: "x"}), small()); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("a file named dot: %v", err)
	}
}
