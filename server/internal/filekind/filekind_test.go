package filekind

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func zipOf(t *testing.T, names ...string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, name := range names {
		if _, err := writer.Create(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func padded(prefix string, size int) []byte {
	data := make([]byte, size)
	copy(data, prefix)
	return data
}

func at(size, offset int, magic string) []byte {
	data := make([]byte, size)
	copy(data[offset:], magic)
	return data
}

func pe(signature string) []byte {
	data := padded("MZ", 256)
	binary.LittleEndian.PutUint32(data[peOffsetField:], 128)
	copy(data[128:], signature)
	return data
}

func managedPE(magic uint16, directories int, count, rva, size uint32) []byte {
	data := make([]byte, 128+peHeaderBytes+64)
	copy(data, "MZ")
	binary.LittleEndian.PutUint32(data[peOffsetField:], 128)
	copy(data[128:], "PE\x00\x00")
	optional := data[128+peOptionalStart:]
	binary.LittleEndian.PutUint16(optional, magic)
	binary.LittleEndian.PutUint32(optional[directories-4:], count)
	binary.LittleEndian.PutUint32(optional[directories+cliDirectory*8:], rva)
	binary.LittleEndian.PutUint32(optional[directories+cliDirectory*8+4:], size)
	return data
}

func installerPE(resource, overlay string) []byte {
	const headers, sectionAt = 512, 128 + peOptionalStart + 16
	data := make([]byte, headers)
	copy(data, "MZ")
	binary.LittleEndian.PutUint32(data[peOffsetField:], 128)
	copy(data[128:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(data[128+peSectionCountAt:], 2)
	binary.LittleEndian.PutUint16(data[128+peOptionalSizeAt:], 16)
	text := strings.Repeat("\x90", 256)
	for i, section := range []struct{ name, body string }{{".text", text}, {".rsrc", resource}} {
		entry := data[sectionAt+i*peSectionBytes:]
		copy(entry, section.name)
		binary.LittleEndian.PutUint32(entry[peSectionRawAt:], uint32(len(section.body)))
		binary.LittleEndian.PutUint32(entry[peSectionRawAt+4:], uint32(len(data)))
		data = append(data, section.body...)
	}
	return append(data, overlay...)
}

func netBundleAt(padding int, header uint64) []byte {
	data := append(pe("PE\x00\x00"), make([]byte, padding)...)
	data = binary.LittleEndian.AppendUint64(data, header)
	data = append(data, bundleSignature...)
	return append(data, make([]byte, 1024)...)
}

func netBundle(header uint64) []byte {
	return netBundleAt(64, header)
}

func fat(slices uint32) []byte {
	data := make([]byte, 64)
	binary.BigEndian.PutUint32(data, 0xcafebabe)
	binary.BigEndian.PutUint32(data[4:], slices)
	return data
}

func asar() []byte {
	data := make([]byte, 64)
	binary.LittleEndian.PutUint32(data, 4)
	binary.LittleEndian.PutUint32(data[4:], 40)
	binary.LittleEndian.PutUint32(data[8:], 36)
	binary.LittleEndian.PutUint32(data[12:], 30)
	copy(data[16:], `{"files":{}}`)
	return data
}

func detect(t *testing.T, data []byte) (Kind, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "upload")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return Detect(path)
}

func TestDetectByContent(t *testing.T) {
	cases := map[string]struct {
		data []byte
		want Kind
	}{
		"apk":                 {zipOf(t, "AndroidManifest.xml", "classes.dex", "res/a.png"), APK},
		"aab":                 {zipOf(t, "BundleConfig.pb", "base/manifest/AndroidManifest.xml", "base/dex/classes.dex"), AAB},
		"apks":                {zipOf(t, "toc.pb", "splits/base-master.apk"), APKS},
		"xapk":                {zipOf(t, "manifest.json", "com.example.apk", "icon.png"), XAPK},
		"ipa":                 {zipOf(t, "Payload/Demo.app/Info.plist", "Payload/Demo.app/Demo"), IPA},
		"jar":                 {zipOf(t, "META-INF/MANIFEST.MF", "org/example/Main.class"), JAR},
		"war":                 {zipOf(t, "META-INF/MANIFEST.MF", "WEB-INF/web.xml", "WEB-INF/classes/A.class"), WAR},
		"electron mac":        {zipOf(t, "Demo.app/Contents/Resources/app.asar", "Demo.app/Contents/MacOS/Demo"), Electron},
		"electron other":      {zipOf(t, "resources/app.asar", "demo.exe"), Electron},
		"plain zip":           {zipOf(t, "readme.txt"), ZIP},
		"empty zip":           {zipOf(t), ZIP},
		"elf":                 {padded("\x7fELF\x02\x01\x01", 64), ELF},
		"appimage":            {padded("\x7fELF\x02\x01\x01\x00AI\x02", 64), AppImage},
		"pe":                  {pe("PE\x00\x00"), PE},
		"net bundle":          {netBundle(900), NetBundle},
		"net bundle far in":   {netBundleAt(3<<20, 900), NetBundle},
		"host without bundle": {netBundle(0), PE},
		"bundle past the end": {netBundle(1 << 40), PE},
		"nsis":                {installerPE("icons", "\x00\x00\x00\x00\xef\xbe\xad\xdeNullsoftInst"+strings.Repeat("d", 64)), NSIS},
		"nsis padded":         {installerPE("icons", strings.Repeat("\x00", 512)+"\x00\x00\x00\x00\xef\xbe\xad\xdeNullsoftInst"), NSIS},
		"inno data":           {installerPE("icons", "zlb\x1a"+strings.Repeat("d", 64)), Inno},
		"inno old data":       {installerPE("icons", "idska32\x1a"+strings.Repeat("d", 64)), Inno},
		"inno loader":         {installerPE("icons rDlPtS\xcd\xe6\xd7{ more", strings.Repeat("d", 64)), Inno},
		"pe with overlay":     {installerPE("icons", "just some appended data, NullsoftInst without its magic"), PE},
		"sections cut short":  {installerPE("icons", "")[:512+200], PE},
		"dotnet pe32":         {managedPE(pe32Magic, pe32Directories, 16, 0x2008, 72), DotNet},
		"dotnet pe32+":        {managedPE(pe32PlusMagic, pe32PlusDirectories, 16, 0x2000, 72), DotNet},
		"native pe32":         {managedPE(pe32Magic, pe32Directories, 16, 0, 0), PE},
		"cli rva only":        {managedPE(pe32Magic, pe32Directories, 16, 0x2008, 0), PE},
		"few directories":     {managedPE(pe32Magic, pe32Directories, 14, 0x2008, 72), PE},
		"odd optional":        {managedPE(0x107, pe32Directories, 16, 0x2008, 72), PE},
		"cut short":           {managedPE(pe32Magic, pe32Directories, 16, 0x2008, 72)[:300], PE},
		"macho 64":            {padded("\xcf\xfa\xed\xfe", 64), MachO},
		"macho 32 be":         {padded("\xfe\xed\xfa\xce", 64), MachO},
		"macho fat":           {fat(2), MachO},
		"deb":                 {padded("!<arch>\ndebian-binary   ", 128), DEB},
		"rpm":                 {padded("\xed\xab\xee\xdb\x03\x00", 128), RPM},
		"7z":                  {padded("7z\xbc\xaf\x27\x1c", 64), SevenZip},
		"xz":                  {padded("\xfd7zXZ\x00", 64), XZ},
		"gzip":                {padded("\x1f\x8b\x08", 64), GZIP},
		"xar":                 {padded("xar!", 64), XAR},
		"msi":                 {padded("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1", 600), MSI},
		"tar":                 {at(1024, tarMagicOffset, "ustar"), TAR},
		"asar":                {asar(), ASAR},
		"dmg":                 {at(4096, 4096-dmgTrailerBytes, "koly"), DMG},
	}
	for name, tc := range cases {
		got, err := detect(t, tc.data)
		if err != nil || got != tc.want {
			t.Errorf("%s: got %q %v, want %q", name, got, err, tc.want)
		}
		if !Known(string(tc.want)) {
			t.Errorf("%s: %q is missing from the known list", name, tc.want)
		}
	}
}

func TestDetectRejectsWhatItCannotName(t *testing.T) {
	cases := map[string][]byte{
		"empty":                 nil,
		"text":                  []byte("#!/bin/sh\necho hello\n"),
		"mz without pe header":  padded("MZ this is not an exe", 256),
		"mz with wrong pointer": pe("NE\x00\x00"),
		"java class":            fat(61),
		"zero fat slices":       fat(0),
		"truncated zip":         zipOf(t, "AndroidManifest.xml", "classes.dex")[:40],
		"zip magic only":        padded("PK\x03\x04", 64),
		"nested apk not root":   nil,
		"koly not at trailer":   at(4096, 100, "koly"),
		"ustar elsewhere":       at(1024, 10, "ustar"),
		"pickle without json":   padded("\x04\x00\x00\x00\x28\x00\x00\x00", 64),
	}
	delete(cases, "nested apk not root")
	for name, data := range cases {
		if got, err := detect(t, data); !errors.Is(err, ErrUnknown) {
			t.Errorf("%s: got %q %v", name, got, err)
		}
	}
}

func TestContentWinsOverAppearance(t *testing.T) {
	nested, err := detect(t, zipOf(t, "x/AndroidManifest.xml", "x/classes.dex"))
	if err != nil || nested != ZIP {
		t.Fatalf("an archive that merely contains an app folder: %q %v", nested, err)
	}
	half, err := detect(t, zipOf(t, "AndroidManifest.xml"))
	if err != nil || half != ZIP {
		t.Fatalf("manifest without code: %q %v", half, err)
	}
	library, err := detect(t, zipOf(t, "META-INF/MANIFEST.MF", "readme.txt"))
	if err != nil || library != ZIP {
		t.Fatalf("manifest without classes: %q %v", library, err)
	}
}

func TestParseSet(t *testing.T) {
	set, err := ParseSet(" apk, elf ,,pe")
	if err != nil || len(set) != 3 || !set[APK] || !set[ELF] || !set[PE] {
		t.Fatalf("%v %v", set, err)
	}
	if names := set.Names(); len(names) != 3 || names[0] != "apk" || names[2] != "pe" {
		t.Fatalf("%v", names)
	}
	for _, bad := range []string{"", " , ", "apk,exe", "APK"} {
		if _, err := ParseSet(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestDetectMatchesTheSampleLock(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	lock, err := os.ReadFile(filepath.Join(root, "samples.lock"))
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, line := range bytes.Split(lock, []byte("\n"))[1:] {
		fields := bytes.Split(line, []byte("\t"))
		if len(fields) < 2 {
			continue
		}
		want, name := string(fields[0]), string(fields[1])
		if !Known(want) {
			t.Errorf("samples.lock uses kind %q that the detector does not know", want)
			continue
		}
		path := filepath.Join(root, "samples", want, name)
		if _, err := os.Stat(path); err != nil {
			continue
		}
		got, err := Detect(path)
		if err != nil || string(got) != want {
			t.Errorf("%s: detected %q %v, the lock says %q", name, got, err, want)
		}
		checked++
	}
	if checked == 0 {
		t.Skip("no samples downloaded; run tools/fetch-samples.sh")
	}
}
