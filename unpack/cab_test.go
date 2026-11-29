package main

import (
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

type lzxWriter struct {
	out   []byte
	held  uint32
	count uint
}

func (w *lzxWriter) bits(value uint32, width uint) {
	for i := int(width) - 1; i >= 0; i-- {
		w.held = w.held<<1 | value>>uint(i)&1
		w.count++
		if w.count == 16 {
			w.out = binary.LittleEndian.AppendUint16(w.out, uint16(w.held))
			w.held, w.count = 0, 0
		}
	}
}

func (w *lzxWriter) bytes() []byte {
	for w.count != 0 {
		w.bits(0, 1)
	}
	return w.out
}

type lzxToken struct {
	literal  byte
	length   int
	distance int
}

func lzxExpand(tokens []lzxToken) []byte {
	out := []byte{}
	for _, token := range tokens {
		if token.length == 0 {
			out = append(out, token.literal)
			continue
		}
		for range token.length {
			if token.distance > len(out) {
				out = append(out, 0)
				continue
			}
			out = append(out, out[len(out)-token.distance])
		}
	}
	return out
}

func lzxTables(w *lzxWriter, count int, width uint32, already bool) {
	for range lzxPretreeSymbols {
		w.bits(5, 4)
	}
	step := (17 - width) % 17
	if already {
		step = 0
	}
	for range count {
		w.bits(step, 5)
	}
}

func lzxEncode(tokens []lzxToken, kind uint32, already bool) []byte {
	reference, _ := newLZX(lzxMinWindowBits)
	w := &lzxWriter{}
	if !already {
		w.bits(0, 1)
	}
	size := len(lzxExpand(tokens))
	w.bits(kind, 3)
	w.bits(uint32(size>>8), 16)
	w.bits(uint32(size&0xff), 8)
	if kind == lzxBlockAligned {
		for range lzxAlignedSymbols {
			w.bits(3, 3)
		}
	}
	lzxTables(w, lzxLiterals, 9, already)
	lzxTables(w, reference.slots*8, 9, already)
	lzxTables(w, lzxLengthSymbols, 8, already)
	for _, token := range tokens {
		if token.length == 0 {
			w.bits(uint32(token.literal), 9)
			continue
		}
		formatted := uint32(token.distance + 2)
		slot := 3
		for slot+1 < reference.slots && reference.base[slot+1] <= formatted {
			slot++
		}
		head := min(token.length-lzxMinMatch, 7)
		w.bits(uint32(lzxLiterals+slot*8+head), 9)
		if head == 7 {
			w.bits(uint32(token.length-lzxMinMatch-7), 8)
		}
		extra, width := formatted-reference.base[slot], uint(reference.extra[slot])
		if kind == lzxBlockAligned && width >= 3 {
			w.bits(extra>>3, width-3)
			w.bits(extra&7, 3)
		} else {
			w.bits(extra, width)
		}
	}
	return w.bytes()
}

func lzxSampleTokens() []lzxToken {
	tokens := []lzxToken{}
	for _, letter := range []byte("a cabinet holds files, and files hold code. ") {
		tokens = append(tokens, lzxToken{literal: letter})
	}
	tokens = append(tokens, lzxToken{length: 44, distance: 44}, lzxToken{length: 2, distance: 1}, lzxToken{length: 257, distance: 17}, lzxToken{literal: '!'},
		lzxToken{length: 9, distance: 3}, lzxToken{length: 40, distance: 200}, lzxToken{length: 5, distance: 388})
	return tokens
}

func TestLZXBlocksOfEachKindDecode(t *testing.T) {
	tokens := lzxSampleTokens()
	want := lzxExpand(tokens)
	for name, kind := range map[string]uint32{"verbatim": lzxBlockVerbatim, "aligned": lzxBlockAligned} {
		decoder, _ := newLZX(lzxMinWindowBits)
		got, err := decoder.frame(lzxEncode(tokens, kind, false), len(want))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s: %d of %d bytes, %v", name, len(got), len(want), err)
		}
		again, err := decoder.frame(lzxEncode(tokens, kind, true), len(want))
		if err != nil || !bytes.Equal(again, want) {
			t.Fatalf("%s: a second frame reuses the code lengths of the first: %v", name, err)
		}
	}
	raw := []byte("stored as it is, an odd number of bytes")
	w := &lzxWriter{}
	w.bits(0, 1)
	w.bits(lzxBlockUncompressed, 3)
	w.bits(uint32(len(raw)>>8), 16)
	w.bits(uint32(len(raw)&0xff), 8)
	packed := append(w.bytes(), 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0)
	packed = append(append(packed, raw...), 0)
	follow := &lzxWriter{}
	follow.bits(lzxBlockUncompressed, 3)
	follow.bits(0, 16)
	follow.bits(4, 8)
	packed = append(append(packed, follow.bytes()...), 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 'm', 'o', 'r', 'e')
	decoder, _ := newLZX(lzxMinWindowBits)
	got, err := decoder.frame(packed, len(raw)+4)
	if err != nil || string(got) != string(raw)+"more" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestDamagedLZXNeverPanicsOrOverruns(t *testing.T) {
	tokens := lzxSampleTokens()
	size := len(lzxExpand(tokens))
	for _, kind := range []uint32{lzxBlockVerbatim, lzxBlockAligned} {
		packed := lzxEncode(tokens, kind, false)
		for at := range packed {
			for _, flip := range []byte{0x01, 0x10, 0x80, 0xff} {
				damaged := bytes.Clone(packed)
				damaged[at] ^= flip
				decoder, _ := newLZX(lzxMinWindowBits)
				out, err := decoder.frame(damaged, size)
				if err != nil && !errors.Is(err, ErrBadLZX) {
					t.Fatalf("byte %d: %v", at, err)
				}
				if len(out) > size {
					t.Fatalf("byte %d: %d bytes out of a frame of %d", at, len(out), size)
				}
			}
			decoder, _ := newLZX(lzxMinWindowBits)
			if _, err := decoder.frame(packed[:at], size); err == nil && at < len(packed)-2 {
				t.Fatalf("a frame cut at byte %d decoded", at)
			}
		}
	}
	early := lzxEncode([]lzxToken{{literal: 'x'}, {length: 4, distance: 9}}, lzxBlockVerbatim, false)
	decoder, _ := newLZX(lzxMinWindowBits)
	if _, err := decoder.frame(early, 5); !errors.Is(err, ErrBadLZX) {
		t.Fatalf("a match that reaches before the first byte: %v", err)
	}
	empty := &lzxWriter{}
	empty.bits(0, 1)
	empty.bits(lzxBlockVerbatim, 3)
	empty.bits(0, 24)
	decoder, _ = newLZX(lzxMinWindowBits)
	if _, err := decoder.frame(append(empty.bytes(), make([]byte, 64)...), 10); !errors.Is(err, ErrBadLZX) {
		t.Fatalf("an empty block: %v", err)
	}
	if _, err := newLZX(25); !errors.Is(err, ErrBadLZX) {
		t.Fatalf("%v", err)
	}
	if _, err := newLZXTree([]uint8{1, 1, 1}); !errors.Is(err, ErrBadLZX) {
		t.Fatalf("three one-bit codes cannot exist: %v", err)
	}
}

type cabEntry struct {
	name string
	data []byte
}

func buildCabinet(kind uint16, entries []cabEntry) []byte {
	all := []byte{}
	for _, entry := range entries {
		all = append(all, entry.data...)
	}
	blocks := []byte{}
	count := 0
	previous := []byte{}
	for at := 0; at < len(all); at += lzxFrameBytes {
		plain := all[at:min(len(all), at+lzxFrameBytes)]
		packed := plain
		switch kind & 0xf {
		case cabMSZIP:
			var buffer bytes.Buffer
			buffer.WriteString("CK")
			writer, _ := flate.NewWriterDict(&buffer, flate.BestCompression, previous)
			_, _ = writer.Write(plain)
			_ = writer.Close()
			packed, previous = buffer.Bytes(), plain
		case cabLZX:
			tokens := make([]lzxToken, len(plain))
			for i, value := range plain {
				tokens[i] = lzxToken{literal: value}
			}
			packed = lzxEncode(tokens, lzxBlockVerbatim, at > 0)
		}
		blocks = binary.LittleEndian.AppendUint32(blocks, 0)
		blocks = binary.LittleEndian.AppendUint16(blocks, uint16(len(packed)))
		blocks = binary.LittleEndian.AppendUint16(blocks, uint16(len(plain)))
		blocks = append(blocks, packed...)
		count++
	}
	table := []byte{}
	offset := 0
	for _, entry := range entries {
		table = binary.LittleEndian.AppendUint32(table, uint32(len(entry.data)))
		table = binary.LittleEndian.AppendUint32(table, uint32(offset))
		table = append(table, 0, 0, 0, 0, 0, 0, 0, 0)
		table = append(append(table, entry.name...), 0)
		offset += len(entry.data)
	}
	header := make([]byte, cabHeaderBytes)
	copy(header, cabMagic)
	binary.LittleEndian.PutUint32(header[16:], cabHeaderBytes+cabFolderBytes)
	header[24], header[25] = 3, 1
	binary.LittleEndian.PutUint16(header[26:], 1)
	binary.LittleEndian.PutUint16(header[28:], uint16(len(entries)))
	folder := binary.LittleEndian.AppendUint32(nil, uint32(cabHeaderBytes+cabFolderBytes+len(table)))
	folder = binary.LittleEndian.AppendUint16(folder, uint16(count))
	folder = binary.LittleEndian.AppendUint16(folder, kind)
	out := append(append(append(header, folder...), table...), blocks...)
	binary.LittleEndian.PutUint32(out[8:], uint32(len(out)))
	return out
}

func installerWith(cab []byte, change func(b *builtDatabase)) []byte {
	b := &builtDatabase{tables: map[string][]byte{}}
	text := func(name string) msiColumn {
		return msiColumn{name: name, kind: msiColumnString | msiColumnValid | 72}
	}
	b.table("Directory", []msiColumn{text("Directory"), text("Directory_Parent"), text("DefaultDir")}, [][]any{
		{"TARGETDIR", "", "SourceDir"}, {"PF", "TARGETDIR", "PFiles"}, {"APP", "PF", "TOOL~1|Tool Suite"}, {"BIN", "APP", "bin:srcbin"},
	})
	b.table("Component", []msiColumn{text("Component"), text("Directory_")}, [][]any{{"main", "BIN"}, {"docs", "APP"}})
	b.table("File", []msiColumn{text("File"), text("Component_"), text("FileName")}, [][]any{
		{"exe0", "main", "TOOL~1.EXE|tool.exe"}, {"doc0", "docs", "README.txt"},
	})
	b.table("Media", []msiColumn{{name: "DiskId", kind: msiColumnValid | 2}, text("Cabinet")}, [][]any{{1, "#files.cab"}})
	b.table("Property", []msiColumn{text("Property"), text("Value")}, [][]any{{"ProductName", "Tool Suite"}, {"ProductVersion", "1.2.3"}, {"Manufacturer", "Example Makers"}})
	b.table("CustomAction", []msiColumn{text("Action"), {name: "Type", kind: msiColumnValid | 2}, text("Source"), text("Target")}, [][]any{{"RunHelper", 3090, "exe0", "--register"}})
	if change != nil {
		change(b)
	}
	return b.compound(builtStream{utf16.Encode([]rune("files.cab")), cab})
}

func installerFiles() []cabEntry {
	program := append([]byte("MZ"), bytes.Repeat([]byte("program bytes that repeat. "), 1300)...)
	return []cabEntry{{"exe0", program}, {"doc0", []byte("read me first\n")}, {"stray", []byte("not in the file table")}}
}

func extractInstaller(t *testing.T, data []byte) (Manifest, string, error) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "setup.msi")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	manifest, err := Extract(path, out, DefaultLimits())
	return manifest, out, err
}

func TestInstallerIsUnpackedToItsInstallPaths(t *testing.T) {
	entries := installerFiles()
	for name, kind := range map[string]uint16{"stored": cabStored, "mszip": cabMSZIP, "lzx": cabLZX | lzxMinWindowBits<<8} {
		manifest, out, err := extractInstaller(t, installerWith(buildCabinet(kind, entries), nil))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for path, want := range map[string][]byte{"PFiles/Tool Suite/bin/tool.exe": entries[0].data, "PFiles/Tool Suite/README.txt": entries[1].data, "_unlisted/stray": entries[2].data} {
			got, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(path)))
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("%s: %s: %d bytes %v", name, path, len(got), err)
			}
		}
		pkg := manifest.Package
		if manifest.Format != FormatMSI || pkg == nil || pkg.Name != "Tool Suite" || pkg.Version != "1.2.3" || pkg.Maintainer != "Example Makers" || len(pkg.Findings) != 2 {
			t.Fatalf("%s: %+v", name, pkg)
		}
		if action := pkg.Findings[0]; action.Category != "behavior" || !strings.Contains(action.Evidence[0].Detail, "RunHelper（类型 18）: --register") {
			t.Fatalf("%+v", action)
		}
		if pkg.Findings[1].Label != "安装包没有数字签名" {
			t.Fatalf("%+v", pkg.Findings[1])
		}
	}
}

func TestHostileInstallersAreRefusedAndLeaveNothingBehind(t *testing.T) {
	entries := installerFiles()
	good := buildCabinet(cabMSZIP, entries)
	fileTable := cabHeaderBytes + cabFolderBytes
	firstBlock := int(binary.LittleEndian.Uint32(good[cabHeaderBytes:]))
	cabinets := map[string]struct {
		change func(c []byte)
		want   error
	}{
		"not a cabinet":                      {func(c []byte) { c[0] = 'X' }, ErrBadCabinet},
		"one part of a set":                  {func(c []byte) { c[30] = cabHasNext }, ErrUnsupported},
		"file table outside":                 {func(c []byte) { binary.LittleEndian.PutUint32(c[16:], 1<<30) }, ErrBadCabinet},
		"file in a folder that is not there": {func(c []byte) { c[fileTable+8] = 7 }, ErrBadCabinet},
		"file continuing elsewhere":          {func(c []byte) { binary.LittleEndian.PutUint16(c[fileTable+8:], 0xfffe) }, ErrUnsupported},
		"files that overlap":                 {func(c []byte) { binary.LittleEndian.PutUint32(c[fileTable+4+cabFileBytes+5:], 0) }, ErrBadCabinet},
		"file larger than its folder":        {func(c []byte) { binary.LittleEndian.PutUint32(c[fileTable:], 1<<24) }, ErrBadCabinet},
		"data outside the cabinet":           {func(c []byte) { binary.LittleEndian.PutUint32(c[cabHeaderBytes:], 1<<30) }, ErrBadCabinet},
		"block without its signature":        {func(c []byte) { c[firstBlock+cabBlockBytes] = 'X' }, ErrBadCabinet},
		"block that lies about its size":     {func(c []byte) { binary.LittleEndian.PutUint16(c[firstBlock+6:], 100) }, ErrBadCabinet},
		"block of nothing":                   {func(c []byte) { binary.LittleEndian.PutUint16(c[firstBlock+6:], 0) }, ErrBadCabinet},
		"compression nobody reads":           {func(c []byte) { c[cabHeaderBytes+6] = 2 }, ErrUnsupported},
		"lzx window too large":               {func(c []byte) { binary.LittleEndian.PutUint16(c[cabHeaderBytes+6:], cabLZX|30<<8) }, ErrBadCabinet},
	}
	for name, item := range cabinets {
		damaged := bytes.Clone(good)
		item.change(damaged)
		manifest, out, err := extractInstaller(t, installerWith(damaged, nil))
		if !errors.Is(err, item.want) {
			t.Errorf("%s: %+v %v", name, manifest, err)
		}
		if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
			t.Errorf("%s: left files behind", name)
		}
	}
	databases := map[string]struct {
		change func(b *builtDatabase)
		want   error
	}{
		"a file name that climbs out":     {func(b *builtDatabase) { b.strings[b.text("TOOL~1.EXE|tool.exe")-1] = "x|../../../tool.exe" }, ErrUnsafePath},
		"a folder name that climbs out":   {func(b *builtDatabase) { b.strings[b.text("PFiles")-1] = ".." }, ErrUnsafePath},
		"a backslash in a name":           {func(b *builtDatabase) { b.strings[b.text("README.txt")-1] = "a\\b" }, ErrUnsafePath},
		"folders that contain each other": {func(b *builtDatabase) { b.strings[b.text("TARGETDIR")-1] = "BIN" }, ErrBadMSI},
		"a folder name of absurd length":  {func(b *builtDatabase) { b.strings[b.text("PFiles")-1] = strings.Repeat("n", 300) }, ErrUnsafePath},
		"a line break in a name":          {func(b *builtDatabase) { b.strings[b.text("README.txt")-1] = "a\nb" }, ErrUnsafePath},
		"only an outside cabinet":         {func(b *builtDatabase) { b.strings[b.text("#files.cab")-1] = "disk1.cab" }, ErrUnsupported},
	}
	for name, item := range databases {
		manifest, out, err := extractInstaller(t, installerWith(good, item.change))
		if !errors.Is(err, item.want) {
			t.Errorf("%s: %+v %v", name, manifest, err)
		}
		if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
			t.Errorf("%s: left files behind", name)
		}
	}
	for at := range good[:firstBlock+64] {
		damaged := bytes.Clone(good)
		damaged[at] ^= 0xff
		data := installerWith(damaged, nil)
		if _, _, err := extractInstaller(t, data); err != nil && !errors.Is(err, ErrBadCabinet) && !errors.Is(err, ErrUnsupported) && !errors.Is(err, ErrUnsafePath) && !errors.Is(err, ErrDuplicate) && !errors.Is(err, ErrTotalTooBig) && !errors.Is(err, ErrFileTooLarge) {
			t.Fatalf("cabinet byte %d: %v", at, err)
		}
	}
}

func TestRealInstallerYieldsItsProgram(t *testing.T) {
	sample := filepath.Join("..", "samples", "msi", "starship-i686-pc-windows-msvc.msi")
	if _, err := os.Stat(sample); err != nil {
		t.Skip("sample not downloaded; run tools/fetch-samples.sh --only msi")
	}
	out := filepath.Join(t.TempDir(), "out")
	manifest, err := Extract(sample, out, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(filepath.Join(out, "PFiles", "starship", "bin", "starship.exe"))
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(program)) != "e7f948be5d90ac56e4a46dfbdf86a1a2b5dc235ffa657272bc349f34756a6e54" {
		t.Fatalf("the program matches what another extractor produces: %d bytes %v", len(program), err)
	}
	if pkg := manifest.Package; pkg == nil || pkg.Name != "starship" || pkg.Version != "1.27.0" || pkg.Findings[len(pkg.Findings)-1].Label != "带数字签名" {
		t.Fatalf("%+v", manifest.Package)
	}
	choice, err := Choose(out, manifest.Files)
	if err != nil || choice.Primary.Kind != KindPE || choice.Primary.Path != "PFiles/starship/bin/starship.exe" {
		t.Fatalf("%+v %v", choice.Primary, err)
	}
}
