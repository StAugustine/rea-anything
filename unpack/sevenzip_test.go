package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/ulikunitz/xz/lzma"
)

const sevenZipWordsSHA = "1a85d92d945ea88a781705f70ff97a6cd594aa50c6802fa3f5a0ae4826cd6164"

var sevenZipFixtures = []string{"lzma1", "lzma2", "bzip2", "deflate", "store"}

func TestSevenZipArchivesOfEachMethodAreUnpacked(t *testing.T) {
	for _, method := range sevenZipFixtures {
		out := filepath.Join(t.TempDir(), "out")
		manifest, err := Extract(filepath.Join("testdata", method+".7z"), out, DefaultLimits())
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		if manifest.Format != FormatSevenZip || len(manifest.Files) != 3 {
			t.Fatalf("%s: %+v", method, manifest)
		}
		for name, want := range map[string]string{"app/bin/words.bin": sevenZipWordsSHA, "readme.txt": lzfsePlain["lzvn"]} {
			got, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(name)))
			if err != nil || fmt.Sprintf("%x", sha256.Sum256(got)) != want {
				t.Fatalf("%s: %s: %d bytes %v", method, name, len(got), err)
			}
		}
		if info, err := os.Stat(filepath.Join(out, "app", "empty.txt")); err != nil || info.Size() != 0 {
			t.Fatalf("%s: an empty file is still a file: %v", method, err)
		}
		if info, err := os.Stat(filepath.Join(out, "hollow")); err != nil || !info.IsDir() {
			t.Fatalf("%s: an empty folder is still a folder: %v", method, err)
		}
	}
}

func TestBranchFiltersRestoreTheOriginalCode(t *testing.T) {
	cases := map[string]struct {
		sum    string
		filter func() func([]byte, uint32) int
	}{
		"x86-filter":   {"af6063924b991bba7431a3fe01644d0d305604b3e102bd9a31faad833f9d724f", func() func([]byte, uint32) int { return (&x86Filter{}).convert }},
		"arm64-filter": {"7667c5a39265b32fee3b19696ba3f8198b910becbf3bf622e42faff2abfba08d", func() func([]byte, uint32) int { return arm64Convert }},
	}
	for name, item := range cases {
		packed, err := os.ReadFile(filepath.Join("testdata", name+".lzma2"))
		if err != nil {
			t.Fatal(err)
		}
		for _, step := range []int{1 << 20, 4096, 7, 1} {
			raw, err := lzma.Reader2Config{DictCap: 1 << 20}.NewReader2(bytes.NewReader(packed))
			if err != nil {
				t.Fatal(err)
			}
			reader := &filterReader{source: raw, convert: item.filter()}
			hash := sha256.New()
			if _, err := io.CopyBuffer(struct{ io.Writer }{hash}, struct{ io.Reader }{reader}, make([]byte, step)); err != nil {
				t.Fatal(err)
			}
			if fmt.Sprintf("%x", hash.Sum(nil)) != item.sum {
				t.Fatalf("%s read %d bytes at a time does not match what xz was given", name, step)
			}
		}
	}
}

func TestDamagedSevenZipArchivesNeverPanicOrEscape(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxTotalBytes = 8 << 20
	for _, method := range []string{"lzma2", "store"} {
		good, err := os.ReadFile(filepath.Join("testdata", method+".7z"))
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		for at := 0; at < len(good); at++ {
			if at > sevenZipHeadBytes && at < len(good)-400 && at%97 != 0 {
				continue
			}
			for _, flip := range []byte{0x01, 0xff} {
				damaged := bytes.Clone(good)
				damaged[at] ^= flip
				path := filepath.Join(dir, "damaged.7z")
				if err := os.WriteFile(path, damaged, 0o600); err != nil {
					t.Fatal(err)
				}
				out := filepath.Join(dir, "out")
				manifest, err := Extract(path, out, limits)
				if manifest.TotalBytes > limits.MaxTotalBytes {
					t.Fatalf("%s byte %d: %d bytes written", method, at, manifest.TotalBytes)
				}
				if err == nil {
					if removeErr := os.RemoveAll(out); removeErr != nil {
						t.Fatal(removeErr)
					}
				}
			}
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 1 {
			t.Fatalf("%s: something was written beside the output folder: %v %v", method, entries, err)
		}
	}
}

func TestSevenZipPartsThisReaderLacksAreNamed(t *testing.T) {
	if _, err := sevenZipDecoder(sevenZipCoder{id: sevenZipAES}, nil, 0); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("an encrypted archive is named as such: %v", err)
	}
	if _, err := sevenZipDecoder(sevenZipCoder{id: "0303011b"}, nil, 0); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("%v", err)
	}
	if _, err := sevenZipDecoder(sevenZipCoder{id: sevenZipLZMA2, properties: []byte{40}}, nil, 0); !errors.Is(err, ErrDictionaryTooLarge) {
		t.Fatalf("%v", err)
	}
	if _, err := sevenZipDecoder(sevenZipCoder{id: sevenZipLZMA, properties: []byte{0x5d, 0, 0, 0, 0x40}}, nil, 0); !errors.Is(err, ErrDictionaryTooLarge) {
		t.Fatalf("%v", err)
	}
	if _, err := sevenZipDecoder(sevenZipCoder{id: sevenZipARM64, properties: []byte{0, 0, 1, 0}}, nil, 0); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("%v", err)
	}
	complex := &sevenZipCursor{data: []byte{1, 0x14, 3, 3, 1, 0x1b, 4, 1}}
	if complex.folder(); !errors.Is(complex.err, ErrUnsupported) {
		t.Fatalf("a coder with several inputs: %v", complex.err)
	}
	looped := &sevenZipCursor{data: []byte{2, 1, 0, 1, 0, 0, 0}}
	if looped.folder(); !errors.Is(looped.err, ErrBadSevenZip) {
		t.Fatalf("coders bound in a way that is not a chain: %v", looped.err)
	}
	for raw, want := range map[string]uint64{"\x7f": 0x7f, "\x80\xff": 0xff, "\xc1\x02\x03": 0x10302, "\xff\x01\x02\x03\x04\x05\x06\x07\x08": 0x0807060504030201} {
		cursor := &sevenZipCursor{data: []byte(raw)}
		if got := cursor.number(); got != want || cursor.err != nil {
			t.Fatalf("%x: %#x %v", raw, got, cursor.err)
		}
	}
	repeated := &sevenZipCursor{data: []byte{sevenZipPackInfo, 0, 0, sevenZipSizes, sevenZipSizes, 0}}
	if repeated.streams(100); !errors.Is(repeated.err, ErrBadSevenZip) {
		t.Fatalf("a part that appears twice: %v", repeated.err)
	}
	unsized := &sevenZipCursor{data: []byte{sevenZipUnpackInfo, sevenZipFolderList, 1, 0, 1, 1, 0, 0, sevenZipSubStreams, 0, 0}}
	if unsized.streams(100); !errors.Is(unsized.err, ErrBadSevenZip) {
		t.Fatalf("a folder without sizes: %v", unsized.err)
	}
	countless := &sevenZipCursor{data: []byte{0xff, 0, 0, 0, 0, 0, 0, 0, 0x80}}
	if countless.files(100); !errors.Is(countless.err, ErrTooManyFiles) {
		t.Fatalf("a file count beyond any integer: %v", countless.err)
	}
	swelling := sevenZipStreams{packed: []uint64{10}, folders: []sevenZipFolder{{coders: []sevenZipCoder{{id: sevenZipCopy}, {id: sevenZipCopy}}, order: []int{0, 1}, sizes: []uint64{1 << 30, 5}}}}
	if _, err := sevenZipUnpack(bytes.NewReader(make([]byte, 64)), 64, swelling, 0); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("a chain whose middle is far larger than its ends: %v", err)
	}
	few := DefaultLimits()
	few.MaxFiles = 2
	if _, err := Extract(filepath.Join("testdata", "lzma2.7z"), filepath.Join(t.TempDir(), "out"), few); !errors.Is(err, ErrTooManyFiles) {
		t.Fatalf("%v", err)
	}
	small := DefaultLimits()
	small.MaxFileBytes = 1000
	if _, err := Extract(filepath.Join("testdata", "lzma2.7z"), filepath.Join(t.TempDir(), "out"), small); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("%v", err)
	}
}

func TestRealSevenZipArchiveYieldsItsProgram(t *testing.T) {
	sample := filepath.Join("..", "samples", "7z", "npp.8.9.9.1.portable.arm64.7z")
	if _, err := os.Stat(sample); err != nil {
		t.Skip("sample not downloaded; run tools/fetch-samples.sh --only 7z")
	}
	out := filepath.Join(t.TempDir(), "out")
	manifest, err := Extract(sample, out, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	choice, err := Choose(out, manifest.Files)
	if err != nil || len(manifest.Files) != 221 || choice.Primary.Kind != KindPE || choice.Primary.Path != "notepad++.exe" || choice.Primary.Size != 8935408 {
		t.Fatalf("%d files, %+v %v", len(manifest.Files), choice.Primary, err)
	}
}
