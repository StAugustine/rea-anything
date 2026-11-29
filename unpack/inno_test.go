package main

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

type builtSetup struct {
	id      string
	first   []byte
	second  []byte
	chunk   []byte
	files   int
	method  byte
	flags   byte
	encrypt byte
}

func wideText(value string) []byte {
	units := utf16.Encode([]rune(value))
	out := binary.LittleEndian.AppendUint32(nil, uint32(2*len(units)))
	for _, unit := range units {
		out = binary.LittleEndian.AppendUint16(out, unit)
	}
	return out
}

func (b *builtSetup) file(destination string, content []byte, flags byte) {
	b.first = append(b.first, wideText("")...)
	b.first = append(b.first, wideText(destination)...)
	for range innoFileStrings - 2 + 1 {
		b.first = append(b.first, 0, 0, 0, 0)
	}
	record := make([]byte, innoFileFixed)
	binary.LittleEndian.PutUint32(record[innoFileLocation:], uint32(b.files))
	b.first = append(b.first, record...)
	entry := make([]byte, innoLocationBytes)
	binary.LittleEndian.PutUint64(entry[16:], uint64(len(b.chunk)))
	binary.LittleEndian.PutUint64(entry[24:], uint64(len(content)))
	sum := sha256.Sum256(content)
	copy(entry[40:], sum[:])
	entry[88] = flags | b.flags
	b.second = append(b.second, entry...)
	stored := bytes.Clone(content)
	if flags&innoCallOptimized != 0 {
		stored = innoOptimize(stored)
	}
	b.chunk = append(b.chunk, stored...)
	b.files++
}

func innoOptimize(data []byte) []byte {
	for at := 0; at+5 <= len(data); at++ {
		if (data[at] != 0xe8 && data[at] != 0xe9) || innoCallBlock-at%innoCallBlock <= 4 {
			continue
		}
		address := data[at+1 : at+5]
		if address[3] == 0x00 || address[3] == 0xff {
			relative := uint32(address[0]) | uint32(address[1])<<8 | uint32(address[2])<<16
			if relative&0x800000 != 0 {
				address[3] = ^address[3]
			}
			relative += uint32(at+5) & 0xffffff
			address[0], address[1], address[2] = byte(relative), byte(relative>>8), byte(relative>>16)
		}
		at += 4
	}
	return data
}

func framed(data []byte) []byte {
	body := []byte{}
	for at := 0; at < len(data); at += innoBlockPiece {
		body = append(append(body, 0, 0, 0, 0), data[at:min(len(data), at+innoBlockPiece)]...)
	}
	head := make([]byte, innoBlockHead)
	binary.LittleEndian.PutUint64(head[4:], uint64(len(body)))
	return append(head, body...)
}

func (b *builtSetup) installer() []byte {
	header := []byte{}
	names := make([]string, innoHeaderStrings)
	names[0], names[4], names[9], names[10] = "Tool Suite", "Example Makers", "2.0", "{autopf}\\Tool Suite"
	for _, name := range names {
		header = append(header, wideText(name)...)
	}
	header = append(header, make([]byte, 4*innoHeaderTexts)...)
	fixed := make([]byte, innoHeaderFixed)
	binary.LittleEndian.PutUint32(fixed[4*innoFilesCount:], uint32(b.files))
	binary.LittleEndian.PutUint32(fixed[4*innoLocationsCount:], uint32(b.files))
	binary.LittleEndian.PutUint32(fixed[4*(innoLocationsCount+1):], 3)
	fixed[innoMethodOffset] = b.method
	first := append(append(header, fixed...), b.first...)
	chunk := b.chunk
	if b.flags&innoChunkCompressed != 0 {
		var buffer bytes.Buffer
		writer := zlib.NewWriter(&buffer)
		_, _ = writer.Write(chunk)
		_ = writer.Close()
		chunk = buffer.Bytes()
	}
	for at := 0; at < len(b.second); at += innoLocationBytes {
		binary.LittleEndian.PutUint64(b.second[at+32:], uint64(len(chunk)))
	}
	out := make([]byte, 1024)
	copy(out, "MZ")
	copy(out[512:], innoLoaderID)
	binary.LittleEndian.PutUint32(out[512+12:], innoLoaderVersion)
	files := len(out)
	out = append(append(out, innoChunkMagic...), chunk...)
	binary.LittleEndian.PutUint64(out[512+40:], uint64(len(out)))
	binary.LittleEndian.PutUint64(out[512+48:], uint64(files))
	id := make([]byte, innoIDBytes+4+innoEncryptionBytes)
	copy(id, b.id)
	id[innoIDBytes+4] = b.encrypt
	out = append(out, id...)
	return append(append(out, framed(first)...), framed(b.second)...)
}

func builtInnoInstaller(change func(b *builtSetup)) []byte {
	b := &builtSetup{id: innoSupportedID, method: innoZlib, flags: innoChunkCompressed}
	code := append([]byte("MZ"), bytes.Repeat([]byte{0xe8, 0x10, 0x00, 0x00, 0x00, 0x90, 0xe9, 0xf0, 0xff, 0xff, 0xff, 0x55, 0xe8, 0x01, 0x02, 0x03, 0x04}, 5000)...)
	b.file("{app}\\tool.exe", code, innoCallOptimized)
	b.file("{app}\\docs\\guide.txt", []byte("how to use it\n"), 0)
	b.file("{tmp}\\helper.dll", []byte("used while installing"), 0)
	b.file("{code:Where|x}\\odd.txt", []byte("placed by script"), 0)
	if change != nil {
		change(b)
	}
	return b.installer()
}

func TestInnoSetupInstallerIsUnpackedAndChecked(t *testing.T) {
	for name, change := range map[string]func(b *builtSetup){
		"zlib":   nil,
		"stored": func(b *builtSetup) { b.method, b.flags = innoStored, 0 },
	} {
		data := builtInnoInstaller(nil)
		if change != nil {
			b := &builtSetup{id: innoSupportedID}
			change(b)
			b.file("{app}\\tool.exe", append([]byte("MZ"), bytes.Repeat([]byte{0xe8, 0x10, 0, 0, 0, 0x90}, 9000)...), innoCallOptimized)
			b.file("{app}\\docs\\guide.txt", []byte("how to use it\n"), 0)
			b.file("{tmp}\\helper.dll", []byte("used while installing"), 0)
			b.file("{code:Where|x}\\odd.txt", []byte("placed by script"), 0)
			data = b.installer()
		}
		manifest, out, err := extractBytes(t, data, DefaultLimits())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		pkg := manifest.Package
		if manifest.Format != FormatInno || len(manifest.Files) != 4 || pkg == nil || pkg.Name != "Tool Suite" || pkg.Version != "2.0" || !strings.Contains(pkg.Findings[0].Summary, "3 个快捷方式") {
			t.Fatalf("%s: %+v", name, manifest)
		}
		for path, want := range map[string]string{"tool.exe": "MZ\xe8\x10", "docs/guide.txt": "how to use it\n", "$tmp/helper.dll": "used while", "$code_Where_x/odd.txt": "placed"} {
			got, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(path)))
			if err != nil || !strings.HasPrefix(string(got), want) {
				t.Fatalf("%s: %s: %q %v", name, path, got[:min(len(got), 12)], err)
			}
		}
	}
}

func TestInnoSetupInstallersThisReaderCannotTrustAreRefused(t *testing.T) {
	cases := map[string]struct {
		change func(b *builtSetup)
		want   error
	}{
		"another version":            {func(b *builtSetup) { b.id = "Inno Setup Setup Data (6.4.0)" }, ErrUnsupported},
		"encrypted":                  {func(b *builtSetup) { b.encrypt = 2 }, ErrUnsupported},
		"encrypted files":            {func(b *builtSetup) { b.second[88] |= innoChunkEncrypted }, ErrUnsupported},
		"several disk files":         {func(b *builtSetup) { binary.LittleEndian.PutUint32(b.second[4:], 1) }, ErrUnsupported},
		"a compression nobody reads": {func(b *builtSetup) { b.method = 9 }, ErrUnsupported},
		"a wrong checksum":           {func(b *builtSetup) { b.second[40] ^= 1 }, ErrBadInno},
		"files that overlap":         {func(b *builtSetup) { binary.LittleEndian.PutUint64(b.second[innoLocationBytes+16:], 4) }, ErrBadInno},
		"a file past its chunk":      {func(b *builtSetup) { binary.LittleEndian.PutUint64(b.second[3*innoLocationBytes+24:], 1<<20) }, ErrBadInno},
		"a name that climbs out":     {func(b *builtSetup) { b.file("{app}\\..\\..\\up.txt", []byte("x"), 0) }, ErrUnsafePath},
		"a location that is not there": {func(b *builtSetup) {
			b.files = 50
			b.file("{app}\\ghost.txt", []byte("x"), 0)
			b.files = 5
		}, ErrBadInno},
	}
	for name, item := range cases {
		manifest, out, err := extractBytes(t, builtInnoInstaller(item.change), DefaultLimits())
		if !errors.Is(err, item.want) {
			t.Errorf("%s: %+v %v", name, manifest, err)
		}
		if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
			t.Errorf("%s: left files behind", name)
		}
	}
	few := DefaultLimits()
	few.MaxFiles = 2
	if _, _, err := extractBytes(t, builtInnoInstaller(nil), few); !errors.Is(err, ErrTooManyFiles) {
		t.Fatalf("%v", err)
	}
	good := builtInnoInstaller(nil)
	start := bytes.Index(good, []byte(innoSupportedID))
	limits := DefaultLimits()
	limits.MaxTotalBytes = 4 << 20
	for at := 512; at < len(good); at++ {
		if at > 1100 && at < start && at%211 != 0 {
			continue
		}
		damaged := bytes.Clone(good)
		damaged[at] ^= 0xff
		manifest, _, err := extractBytes(t, damaged, limits)
		if manifest.TotalBytes > limits.MaxTotalBytes || (err != nil && strings.Contains(err.Error(), "runtime error")) {
			t.Fatalf("byte %d: %d bytes, %v", at, manifest.TotalBytes, err)
		}
	}
}

func TestRealInnoSetupInstallerYieldsItsPrograms(t *testing.T) {
	sample := filepath.Join("..", "samples", "inno", "innosetup-7.1.1-x86.exe")
	if _, err := os.Stat(sample); err != nil {
		t.Skip("sample not downloaded; run tools/fetch-samples.sh --only inno")
	}
	out := filepath.Join(t.TempDir(), "out")
	manifest, err := Extract(sample, out, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	choice, err := Choose(out, manifest.Files)
	if err != nil || len(manifest.Files) != 138 || choice.Primary.Kind != KindPE || choice.Primary.Path != "ISIDE.exe" || manifest.Package.Name != "Inno Setup" {
		t.Fatalf("%d files, %+v %v", len(manifest.Files), choice.Primary, err)
	}
}

func TestCallAddressesAreRestoredHoweverTheDataArrives(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 9))
	for round := range 300 {
		plain := make([]byte, 60000+random.IntN(80000))
		for i := range plain {
			switch random.IntN(6) {
			case 0:
				plain[i] = 0xe8
			case 1:
				plain[i] = 0xe9
			case 2:
				plain[i] = 0x00
			case 3:
				plain[i] = 0xff
			default:
				plain[i] = byte(random.IntN(256))
			}
		}
		if round == 0 {
			copy(plain[32762:], []byte{0xe8, 0x10, 0xe8, 0x00, 0x00})
		}
		stored := innoOptimize(bytes.Clone(plain))
		filter := &innoCalls{source: &unevenReader{data: stored, random: random}}
		got := []byte{}
		buffer := make([]byte, 1+random.IntN(70000))
		for {
			count, err := filter.Read(buffer[:1+random.IntN(len(buffer))])
			got = append(got, buffer[:count]...)
			if err != nil {
				break
			}
		}
		if !bytes.Equal(got, plain) {
			t.Fatalf("round %d: %d bytes back from %d", round, len(got), len(plain))
		}
	}
}

type unevenReader struct {
	data   []byte
	random *rand.Rand
}

func (u *unevenReader) Read(target []byte) (int, error) {
	if len(u.data) == 0 {
		return 0, io.EOF
	}
	count := copy(target[:1+u.random.IntN(len(target))], u.data)
	u.data = u.data[count:]
	return count, nil
}

func TestSamePathWithDifferentContentIsKeptApart(t *testing.T) {
	data := builtInnoInstaller(func(b *builtSetup) { b.file("{app}\\TOOL.exe", []byte("the 64-bit variant"), 0) })
	manifest, out, err := extractBytes(t, data, DefaultLimits())
	if err != nil || len(manifest.Files) != 5 {
		t.Fatalf("%+v %v", manifest, err)
	}
	if got, err := os.ReadFile(filepath.Join(out, "$alternative2", "TOOL.exe")); err != nil || string(got) != "the 64-bit variant" {
		t.Fatalf("%q %v", got, err)
	}
	if _, _, err := extractBytes(t, builtInnoInstaller(func(b *builtSetup) { b.file("{app}\\a\nb.txt", []byte("x"), 0) }), DefaultLimits()); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("a line break in a destination: %v", err)
	}
}
