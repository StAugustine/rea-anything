package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type rpmTag struct {
	tag    uint32
	values []string
}

func rpmHeaderOf(tags ...rpmTag) []byte {
	var index, store bytes.Buffer
	for _, tag := range tags {
		kind := uint32(rpmTypeString)
		if len(tag.values) != 1 {
			kind = rpmTypeStringList
		}
		_ = binary.Write(&index, binary.BigEndian, []uint32{tag.tag, kind, uint32(store.Len()), uint32(len(tag.values))})
		for _, value := range tag.values {
			store.WriteString(value)
			store.WriteByte(0)
		}
	}
	var header bytes.Buffer
	header.WriteString(rpmHeaderMagic)
	header.Write(make([]byte, 4))
	_ = binary.Write(&header, binary.BigEndian, []uint32{uint32(len(tags)), uint32(store.Len())})
	header.Write(index.Bytes())
	header.Write(store.Bytes())
	return header.Bytes()
}

type cpioFile struct {
	name string
	mode int
	body string
}

func cpioOf(files ...cpioFile) []byte {
	var buffer bytes.Buffer
	write := func(name string, mode int, body string) {
		fmt.Fprintf(&buffer, "%s%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x", cpioMagicNew, 1, mode, 0, 0, 1, 0, len(body), 0, 0, 0, 0, len(name)+1, 0)
		buffer.WriteString(name)
		buffer.WriteByte(0)
		for buffer.Len()%4 != 0 {
			buffer.WriteByte(0)
		}
		buffer.WriteString(body)
		for buffer.Len()%4 != 0 {
			buffer.WriteByte(0)
		}
	}
	for _, file := range files {
		write(file.name, file.mode, file.body)
	}
	write(cpioTrailer, 0, "")
	return buffer.Bytes()
}

func rpmOf(header, payload []byte) []byte {
	lead := make([]byte, rpmLeadBytes)
	copy(lead, rpmMagic)
	signature := rpmHeaderOf(rpmTag{tag: 1, values: []string{"sig"}})
	for len(signature)%8 != 0 {
		signature = append(signature, 0)
	}
	return bytes.Join([][]byte{lead, signature, header, payload}, nil)
}

var demoRPMTags = []rpmTag{
	{rpmTagName, []string{"demo-tool"}}, {rpmTagVersion, []string{"1.2.3"}}, {rpmTagRelease, []string{"4.fc41"}}, {rpmTagArch, []string{"x86_64"}},
	{rpmTagVendor, []string{"Example Vendor"}},
	{rpmTagRequires, []string{"/bin/sh", "libc.so.6()(64bit)", "libc.so.6(GLIBC_2.17)(64bit)", "libssl.so.3()(64bit)", "rpmlib(CompressedFileNames)", "systemd"}},
	{rpmTagPostIn, []string{"systemctl enable demo.service\nsetcap cap_net_raw+ep /usr/bin/demo\n"}},
	{rpmTagPreUn, []string{"exit 0\n"}},
}

func TestUnpacksAnRPMAndDescribesIt(t *testing.T) {
	payload := cpioOf(
		cpioFile{"./usr", cpioDirectory | 0o755, ""},
		cpioFile{"./usr/bin/demo", cpioRegular | 0o755, elfBytes(301)},
		cpioFile{"./usr/share/doc/demo/README", cpioRegular | 0o644, "hello"},
		cpioFile{"./usr/bin/demo-link", cpioSymlink | 0o777, "demo"},
	)
	limits := small()
	limits.MaxPathDepth = 8
	for name, compressed := range map[string][]byte{"gzip": gz(t, payload), "zstd": zst(t, payload), "xz": xzOf(t, payload), "none": payload} {
		manifest, out, err := unpack(t, rpmOf(rpmHeaderOf(demoRPMTags...), compressed), limits)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if manifest.Format != FormatRPM || manifest.Package == nil || len(manifest.Files) != 2 || len(manifest.SkippedLinks) != 1 {
			t.Fatalf("%s: %+v", name, manifest)
		}
		if got, err := os.ReadFile(filepath.Join(out, "data", "usr", "bin", "demo")); err != nil || string(got) != elfBytes(301) {
			t.Fatalf("%s: %v", name, err)
		}
		pkg := manifest.Package
		if pkg.Name != "demo-tool" || pkg.Version != "1.2.3-4.fc41" || pkg.Architecture != "x86_64" || pkg.Maintainer != "Example Vendor" {
			t.Fatalf("%s: %+v", name, pkg)
		}
		if strings.Join(pkg.Depends, "|") != "/bin/sh|libc.so.6|libssl.so.3|systemd" {
			t.Fatalf("%s: requirements %v", name, pkg.Depends)
		}
		if len(pkg.Scripts) != 2 || pkg.Scripts[0].Name != "post" || len(pkg.Scripts[0].Signals) != 2 || pkg.Scripts[1].Name != "preun" {
			t.Fatalf("%s: %+v", name, pkg.Scripts)
		}
		if len(pkg.Findings) != 3 || pkg.Findings[2].Category != "install_script" || !strings.Contains(pkg.Findings[2].Evidence[0].Detail, "授予文件 capability") {
			t.Fatalf("%s: %+v", name, pkg.Findings)
		}
		choice, err := Choose(out, manifest.Files)
		if err != nil || choice.Primary.Path != "data/usr/bin/demo" {
			t.Fatalf("%s: %+v %v", name, choice.Primary, err)
		}
	}
}

func TestMalformedAndHostileRPMsAreRefused(t *testing.T) {
	header := rpmHeaderOf(demoRPMTags...)
	good := cpioOf(cpioFile{"./usr/bin/demo", cpioRegular | 0o755, elfBytes(10)})
	hugeIndex := bytes.Clone(header)
	binary.BigEndian.PutUint32(hugeIndex[8:], 1<<30)
	hugeStore := bytes.Clone(header)
	binary.BigEndian.PutUint32(hugeStore[12:], 1<<31)
	badName := []byte(cpioMagicNew + strings.Repeat("00000000", 11) + "0000ffff" + "00000000")
	notHex := []byte(cpioMagicNew + strings.Repeat("zzzzzzzz", 13))
	cases := map[string]struct {
		data []byte
		want error
	}{
		"traversal":            {rpmOf(header, gz(t, cpioOf(cpioFile{"../../etc/cron.d/x", cpioRegular, "x"}))), ErrUnsafePath},
		"absolute path":        {rpmOf(header, gz(t, cpioOf(cpioFile{"/etc/cron.d/x", cpioRegular, "x"}))), ErrUnsafePath},
		"file through a link":  {rpmOf(header, gz(t, cpioOf(cpioFile{"./usr/lib", cpioSymlink, "/opt"}, cpioFile{"./usr/lib/x", cpioRegular, "x"}))), ErrThroughLink},
		"link climbing out":    {rpmOf(header, gz(t, cpioOf(cpioFile{"./a/x", cpioSymlink, "../../../outside"}))), ErrUnsafeLink},
		"device node":          {rpmOf(header, gz(t, cpioOf(cpioFile{"./dev/x", 0o020000 | 0o600, ""}))), ErrUnsafeType},
		"bomb":                 {rpmOf(header, gz(t, cpioOf(cpioFile{"./bomb", cpioRegular, strings.Repeat("0", 1<<20)}))), ErrFileTooLarge},
		"same file twice":      {rpmOf(header, gz(t, cpioOf(cpioFile{"./a", cpioRegular, "1"}, cpioFile{"./a", cpioRegular, "2"}))), ErrDuplicate},
		"no package name":      {rpmOf(rpmHeaderOf(rpmTag{rpmTagVersion, []string{"1"}}), gz(t, good)), ErrBadPackage},
		"implausible index":    {rpmOf(hugeIndex, gz(t, good)), ErrBadPackage},
		"implausible store":    {rpmOf(hugeStore, gz(t, good)), ErrBadPackage},
		"header magic wrong":   {rpmOf(append([]byte("XXXX"), header[4:]...), gz(t, good)), ErrBadPackage},
		"lead only":            {rpmOf(nil, nil)[:rpmLeadBytes], ErrBadPackage},
		"truncated header":     {rpmOf(header, nil)[:rpmLeadBytes+40], ErrBadPackage},
		"cpio without trailer": {rpmOf(header, gz(t, good[:len(good)-40])), ErrBadPackage},
		"cpio name too long":   {rpmOf(header, gz(t, badName)), ErrBadPackage},
		"cpio fields not hex":  {rpmOf(header, gz(t, notHex)), ErrBadPackage},
		"payload is not cpio":  {rpmOf(header, gz(t, []byte("this is not an archive at all"))), nil},
		"no payload":           {rpmOf(header, nil), nil},
	}
	for name, tc := range cases {
		_, out, err := unpack(t, tc.data, small())
		if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
			t.Errorf("%s: got %v, want %v", name, err, tc.want)
		}
		if left := filesUnder(t, out); len(left) != 0 {
			t.Errorf("%s: left %v", name, left)
		}
	}
}

func TestRPMHeaderStringsStayInsideTheStore(t *testing.T) {
	header := rpmHeader{entries: map[uint32]rpmEntry{
		1: {kind: rpmTypeString, offset: 900, count: 1},
		2: {kind: rpmTypeStringList, offset: 0, count: 1 << 31},
		3: {kind: 4, offset: 0, count: 1},
		4: {kind: rpmTypeString, offset: 6, count: 1},
	}, store: []byte("a\x00b\x00c\x00unterminated")}
	if got := header.strings(1); got != nil {
		t.Errorf("offset past the store: %v", got)
	}
	if got := header.strings(2); strings.Join(got, ",") != "a,b,c" {
		t.Errorf("list with an absurd count: %v", got)
	}
	if got := header.strings(3); got != nil {
		t.Errorf("non-string type: %v", got)
	}
	if got := header.text(4); got != "" {
		t.Errorf("unterminated string: %q", got)
	}
	if got := header.text(99); got != "" {
		t.Errorf("missing tag: %q", got)
	}
}
