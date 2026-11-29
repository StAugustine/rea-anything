package main

import (
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/ulikunitz/xz/lzma"
)

type builtScript struct {
	texts   []byte
	entries []byte
	data    []byte
	solid   bool
}

func (b *builtScript) text(value string) uint32 {
	if len(b.texts) == 0 {
		b.texts = []byte{0, 0}
	}
	offset := uint32(len(b.texts) / 2)
	for _, unit := range utf16.Encode([]rune(value)) {
		if unit == '$' {
			b.texts = append(b.texts, 3, 0, nsisInstallFolder|0x80, 0x80)
			continue
		}
		if unit == '%' {
			b.texts = append(b.texts, 3, 0, 26|0x80, 0x80)
			continue
		}
		b.texts = binary.LittleEndian.AppendUint16(b.texts, unit)
	}
	b.texts = append(b.texts, 0, 0)
	return offset
}

func (b *builtScript) entry(kind uint32, parameters ...uint32) {
	words := append([]uint32{kind}, parameters...)
	for len(words) < 7 {
		words = append(words, 0)
	}
	for _, word := range words {
		b.entries = binary.LittleEndian.AppendUint32(b.entries, word)
	}
}

func flatePacked(data []byte) []byte {
	var buffer bytes.Buffer
	writer, _ := flate.NewWriter(&buffer, flate.BestCompression)
	_, _ = writer.Write(data)
	_ = writer.Close()
	return buffer.Bytes()
}

func (b *builtScript) file(name string, content []byte) {
	b.entry(nsisExtractFile, 0, b.text(name), uint32(len(b.data)))
	if b.solid {
		b.data = binary.LittleEndian.AppendUint32(b.data, uint32(len(content)))
		b.data = append(b.data, content...)
		return
	}
	packed := flatePacked(content)
	b.data = binary.LittleEndian.AppendUint32(b.data, uint32(len(packed))|nsisPacked)
	b.data = append(b.data, packed...)
}

func (b *builtScript) folder(name string) {
	b.entry(nsisSetOutputPath, b.text(name), 1)
}

func (b *builtScript) header() []byte {
	header := make([]byte, nsisBlockTable+8*8)
	put := func(index int, offset, count int) {
		binary.LittleEndian.PutUint32(header[nsisBlockTable+8*index:], uint32(offset))
		binary.LittleEndian.PutUint32(header[nsisBlockTable+8*index+4:], uint32(count))
	}
	put(nsisEntriesBlock, len(header), len(b.entries)/nsisEntryBytes)
	put(nsisStringsBlock, len(header)+len(b.entries), 0)
	put(nsisLanguagesBlock, len(header)+len(b.entries)+len(b.texts), 0)
	return append(append(header, b.entries...), b.texts...)
}

func (b *builtScript) installer(pack func([]byte) []byte) []byte {
	header := b.header()
	var payload []byte
	if b.solid {
		payload = pack(append(append(binary.LittleEndian.AppendUint32(nil, uint32(len(header))), header...), b.data...))
	} else {
		packed := flatePacked(header)
		payload = append(append(binary.LittleEndian.AppendUint32(nil, uint32(len(packed))|nsisPacked), packed...), b.data...)
	}
	out := make([]byte, 2*nsisAlignment)
	copy(out, "MZ")
	out = append(out, 0, 0, 0, 0)
	out = append(out, nsisSignature...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(header)))
	out = binary.LittleEndian.AppendUint32(out, uint32(nsisFirstHeader+len(payload)))
	return append(out, payload...)
}

func lzmaPacked(data []byte) []byte {
	var buffer bytes.Buffer
	writer, _ := lzma.WriterConfig{DictCap: 1 << 20, EOSMarker: true}.NewWriter(&buffer)
	_, _ = writer.Write(data)
	_ = writer.Close()
	packed := buffer.Bytes()
	return append(bytes.Clone(packed[:nsisLZMAProps]), packed[nsisLZMAProps+8:]...)
}

func builtInstallerScript(solid bool) *builtScript {
	b := &builtScript{solid: solid}
	b.file("%\\System.dll", []byte("a plugin the installer uses while it runs"))
	b.folder("$")
	b.file("tool.exe", append([]byte("MZ"), bytes.Repeat([]byte("program. "), 900)...))
	b.file("tool.exe", []byte("the same destination under another condition"))
	b.folder("$\\docs\\")
	b.file("guide.txt", []byte("how to use it\n"))
	b.file("$\\license.txt", []byte("terms\n"))
	return b
}

func extractBytes(t *testing.T, data []byte, limits Limits) (Manifest, string, error) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "setup.exe")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	manifest, err := Extract(path, out, limits)
	return manifest, out, err
}

func TestNSISInstallersOfEachLayoutAreUnpacked(t *testing.T) {
	layouts := map[string][]byte{
		"solid zlib":    builtInstallerScript(true).installer(flatePacked),
		"solid lzma":    builtInstallerScript(true).installer(lzmaPacked),
		"separate zlib": builtInstallerScript(false).installer(nil),
	}
	for name, data := range layouts {
		manifest, out, err := extractBytes(t, data, DefaultLimits())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if manifest.Format != FormatNSIS || len(manifest.Files) != 5 || manifest.Package == nil || !strings.Contains(manifest.Package.Findings[0].Summary, "另有 1 个文件") {
			t.Fatalf("%s: %+v", name, manifest)
		}
		for path, want := range map[string]string{"tool.exe": "MZprogram. ", "docs/guide.txt": "how to use it\n", "license.txt": "terms\n", "$26/System.dll": "a plugin", "$alternative2/tool.exe": "the same destination"} {
			got, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(path)))
			if err != nil || !strings.HasPrefix(string(got), want) {
				t.Fatalf("%s: %s: %q %v", name, path, got, err)
			}
		}
	}
}

func TestHostileNSISInstallersAreRefused(t *testing.T) {
	climbing := &builtScript{solid: true}
	climbing.folder("$\\..\\..\\up")
	climbing.file("x.txt", []byte("x"))
	if manifest, _, err := extractBytes(t, climbing.installer(flatePacked), DefaultLimits()); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("%+v %v", manifest, err)
	}
	overlapping := &builtScript{solid: true}
	overlapping.file("a.txt", []byte("0123456789"))
	overlapping.entry(nsisExtractFile, 0, overlapping.text("b.txt"), 6)
	if manifest, _, err := extractBytes(t, overlapping.installer(flatePacked), DefaultLimits()); !errors.Is(err, ErrBadNSIS) {
		t.Fatalf("%+v %v", manifest, err)
	}
	empty := &builtScript{solid: true}
	empty.folder("$")
	if manifest, _, err := extractBytes(t, empty.installer(flatePacked), DefaultLimits()); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("an installer whose file instructions cannot be found: %+v %v", manifest, err)
	}
	endless := &builtScript{solid: true}
	endless.folder(strings.Repeat("n", 3000))
	endless.file("x.txt", []byte("x"))
	if manifest, _, err := extractBytes(t, endless.installer(flatePacked), DefaultLimits()); !errors.Is(err, ErrBadNSIS) {
		t.Fatalf("a name of absurd length: %+v %v", manifest, err)
	}
	shell := &nsisStrings{raw: []byte{0, 0, 2, 0, 0x26, 0x26, 'a', 0, 4, 0, 3, 0, 'b', 0, 0, 0}, wide: true, budget: 100}
	if name, rooted, err := shell.text(1); err != nil || !rooted || name != "$shell38a\x03b" {
		t.Fatalf("a shell folder is named and a skipped code is kept as a character: %q %v %v", name, rooted, err)
	}
	old := &nsisStrings{raw: []byte{0, 0xfd, 0x95, 0x80, '\\', 'a', 0xe9, 0}, budget: 100}
	old.legacy = nsisLegacyCodes(old.raw)
	if name, rooted, err := old.text(1); err != nil || !rooted || name != "\\a\u00e9" {
		t.Fatalf("an older installer's variable codes and single-byte letters: %q %v %v", name, rooted, err)
	}
	spent := &nsisStrings{raw: []byte{0, 'a', 'b', 'c', 0}, budget: 2}
	if _, _, err := spent.text(1); !errors.Is(err, ErrBadNSIS) {
		t.Fatalf("decoding names is budgeted: %v", err)
	}
	few := DefaultLimits()
	few.MaxFiles = 2
	if _, _, err := extractBytes(t, builtInstallerScript(true).installer(flatePacked), few); !errors.Is(err, ErrTooManyFiles) {
		t.Fatalf("%v", err)
	}
	bzip := builtInstallerScript(true).installer(func(data []byte) []byte { return append([]byte{0x31, 0x09}, data...) })
	if _, _, err := extractBytes(t, bzip, DefaultLimits()); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("%v", err)
	}
	for name, data := range map[string][]byte{"solid": builtInstallerScript(true).installer(func(data []byte) []byte { return data }), "separate": builtInstallerScript(false).installer(nil)} {
		limits := DefaultLimits()
		limits.MaxTotalBytes = 4 << 20
		for at := 2 * nsisAlignment; at < len(data); at++ {
			if name == "solid" && at > 2*nsisAlignment+nsisFirstHeader+400 && at%53 != 0 {
				continue
			}
			damaged := bytes.Clone(data)
			damaged[at] ^= 0xff
			manifest, _, err := extractBytes(t, damaged, limits)
			if manifest.TotalBytes > limits.MaxTotalBytes {
				t.Fatalf("%s byte %d: %d bytes written", name, at, manifest.TotalBytes)
			}
			if err != nil && strings.Contains(err.Error(), "runtime error") {
				t.Fatalf("%s byte %d: %v", name, at, err)
			}
		}
	}
}

func TestRealNSISInstallerYieldsItsProgram(t *testing.T) {
	sample := filepath.Join("..", "samples", "nsis", "npp.8.9.9.1.Installer.arm64.exe")
	if _, err := os.Stat(sample); err != nil {
		t.Skip("sample not downloaded; run tools/fetch-samples.sh --only nsis")
	}
	out := filepath.Join(t.TempDir(), "out")
	manifest, err := Extract(sample, out, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	choice, err := Choose(out, manifest.Files)
	if err != nil || len(manifest.Files) != 254 || choice.Primary.Kind != KindPE || choice.Primary.Path != "notepad++.exe" || choice.Primary.Size != 8935408 {
		t.Fatalf("%d files, %+v %v", len(manifest.Files), choice.Primary, err)
	}
	program, err := os.ReadFile(filepath.Join(out, "notepad++.exe"))
	if err != nil {
		t.Fatal(err)
	}
	portable := filepath.Join("..", "samples", "7z", "npp.8.9.9.1.portable.arm64.7z")
	if _, err := os.Stat(portable); err != nil {
		return
	}
	other := filepath.Join(t.TempDir(), "out")
	if _, err := Extract(portable, other, DefaultLimits()); err != nil {
		t.Fatal(err)
	}
	same, err := os.ReadFile(filepath.Join(other, "notepad++.exe"))
	if err != nil || sha256.Sum256(same) != sha256.Sum256(program) {
		t.Fatalf("the installer and the portable archive of one release hold the same program: %v %s", err, fmt.Sprintf("%x", sha256.Sum256(program))[:12])
	}
}

func TestManyFilesUnderOneNameAreNumberedWithoutSlowingDown(t *testing.T) {
	script := &builtScript{solid: true}
	name := script.text("$\\" + strings.Repeat("n", 300) + ".dll")
	for i := range 15000 {
		script.entry(nsisExtractFile, 0, name, uint32(8*i))
	}
	started := time.Now()
	parsed, err := nsisParse(script.header(), 20000)
	if err != nil || len(parsed.files) != 15000 || parsed.alternates != 14999 || !strings.HasPrefix(parsed.files[14999].name, "$alternative15000/") {
		t.Fatalf("%d files, %d alternates, %v", len(parsed.files), parsed.alternates, err)
	}
	if spent := time.Since(started); spent > 5*time.Second {
		t.Fatalf("numbering alternates took %s; it must not grow with the square of their count", spent)
	}
	if failureCode(ErrImageCompression) != "unsupported" || failureCode(damaged(io.ErrUnexpectedEOF, ErrBadSevenZip)) != "unsafe" || failureCode(damaged(ErrTotalTooBig, ErrBadNSIS)) != "too_large" {
		t.Fatal("a compression this reader lacks is unsupported; a stream that breaks while being read is a damaged archive; a limit stays a limit")
	}
}
