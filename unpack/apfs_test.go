package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

const apfsSparseSHA = "5dd4592b8d728afe979336d03c84ab45cfd77345670551c09c51af4963ab77d8"

func apfsFixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "apfs.img"))
	if err != nil {
		t.Fatal(err)
	}
	image, err := openUDIF(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	partition, kind, err := image.volume()
	if err != nil || kind != "apfs" {
		t.Fatalf("%s %v", kind, err)
	}
	raw := make([]byte, partition.Size())
	if _, err := partition.ReadAt(raw, 0); err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestAPFSImageMadeByHdiutilIsUnpacked(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	manifest, err := Extract(filepath.Join("testdata", "apfs.img"), out, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Format != FormatDMG || len(manifest.Files) != 4 || fmt.Sprint(manifest.SkippedLinks) != "[Applications near]" {
		t.Fatalf("%+v", manifest)
	}
	want := map[string]string{
		"Demo.app/Contents/MacOS/words.bin": lzfsePlain["packed"],
		"docs/a/b/small.txt":                lzfsePlain["lzvn"],
		"docs/noise.bin":                    lzfsePlain["stored"],
		"docs/sparse.bin":                   apfsSparseSHA,
	}
	for name, sum := range want {
		got, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(name)))
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(got)) != sum {
			t.Errorf("%s: %d bytes %v", name, len(got), err)
		}
	}
	for _, link := range manifest.SkippedLinks {
		if _, err := os.Lstat(filepath.Join(out, link)); !os.IsNotExist(err) {
			t.Errorf("link %s is recorded, never created", link)
		}
	}
}

func TestAPFSLimitsApply(t *testing.T) {
	cases := map[string]struct {
		limits func(l *Limits)
		want   error
	}{
		"entries": {func(l *Limits) { l.MaxFiles = 5 }, ErrTooManyFiles},
		"file":    {func(l *Limits) { l.MaxFileBytes = 50000 }, ErrFileTooLarge},
		"total":   {func(l *Limits) { l.MaxTotalBytes = 100000 }, ErrTotalTooBig},
		"depth":   {func(l *Limits) { l.MaxPathDepth = 2 }, ErrTooDeep},
	}
	for name, item := range cases {
		limits := DefaultLimits()
		item.limits(&limits)
		out := filepath.Join(t.TempDir(), "out")
		if manifest, err := Extract(filepath.Join("testdata", "apfs.img"), out, limits); !errors.Is(err, item.want) {
			t.Errorf("%s: %+v %v", name, manifest, err)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Errorf("%s: left files behind", name)
		}
	}
}

func readEverything(raw []byte, limits Limits) (int64, error) {
	entries, err := openAPFS(bytes.NewReader(raw), int64(len(raw)), limits)
	if err != nil {
		return 0, err
	}
	total := int64(0)
	for _, entry := range entries {
		switch entry.kind {
		case diskFile:
			content, err := entry.open()
			if err != nil {
				return total, err
			}
			count, err := io.Copy(io.Discard, io.LimitReader(content, limits.MaxFileBytes+1))
			total += count
			if err != nil {
				return total, err
			}
		case diskLink:
			if _, err := entry.target(); err != nil {
				return total, err
			}
		}
	}
	return total, nil
}

func TestDamagedAPFSVolumesNeverPanicOrRunAway(t *testing.T) {
	raw := apfsFixture(t)
	limits := DefaultLimits()
	limits.MaxFileBytes = 4 << 20
	if total, err := readEverything(raw, limits); err != nil || total != 374505 {
		t.Fatalf("%d %v", total, err)
	}
	blockSize := int(binary.LittleEndian.Uint32(raw[36:]))
	metadata := map[uint32]bool{1: true, 2: true, 3: true, 11: true, 13: true}
	tried := 0
	for at := 0; at+blockSize <= len(raw); at += blockSize {
		if !metadata[binary.LittleEndian.Uint32(raw[at+24:])&0xffff] || binary.LittleEndian.Uint64(raw[at+8:]) == 0 {
			continue
		}
		for offset := 32; offset < blockSize; offset += 7 {
			if offset > 600 && offset < blockSize-900 && offset%203 != 0 {
				continue
			}
			for _, flip := range []byte{0x01, 0xff} {
				if (offset/7)%2 == 0 && flip == 0x01 {
					continue
				}
				raw[at+offset] ^= flip
				total, err := readEverything(raw, limits)
				raw[at+offset] ^= flip
				tried++
				if total > 64<<20 {
					t.Fatalf("block %d byte %d: read %d bytes out of a 10 MB volume", at/blockSize, offset, total)
				}
				if err != nil && !errors.Is(err, ErrBadVolume) && !errors.Is(err, ErrUnsupported) && !errors.Is(err, ErrFileTooLarge) && !errors.Is(err, ErrTooManyFiles) && !errors.Is(err, ErrImageCompression) {
					t.Fatalf("block %d byte %d: %v", at/blockSize, offset, err)
				}
			}
		}
	}
	if tried < 1500 {
		t.Fatalf("only %d damaged volumes were tried; the fixture's metadata was not found", tried)
	}
	t.Logf("%d damaged volumes", tried)
}

func TestAPFSVolumesThisReaderCannotOpenAreNamed(t *testing.T) {
	raw := apfsFixture(t)
	blockSize := int(binary.LittleEndian.Uint32(raw[36:]))
	volume := -1
	for at := 0; at+blockSize <= len(raw); at += blockSize {
		if string(raw[at+32:at+36]) == apfsVolumeMagic {
			volume = at
		}
	}
	if volume < 0 {
		t.Fatal("no volume superblock in the fixture")
	}
	encrypted := bytes.Clone(raw)
	for at := 0; at+blockSize <= len(encrypted); at += blockSize {
		if string(encrypted[at+32:at+36]) == apfsVolumeMagic {
			encrypted[at+264] &^= apfsUnencrypted
		}
	}
	if _, err := readEverything(encrypted, DefaultLimits()); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("an encrypted volume is named as such: %v", err)
	}
	for name, change := range map[string]func(v []byte){
		"not a container":            func(v []byte) { copy(v[32:], "XXXX") },
		"block size zero":            func(v []byte) { binary.LittleEndian.PutUint32(v[36:], 0) },
		"block size odd":             func(v []byte) { binary.LittleEndian.PutUint32(v[36:], 5000) },
		"more blocks than the image": func(v []byte) { binary.LittleEndian.PutUint64(v[40:], 1<<40) },
	} {
		damaged := bytes.Clone(raw)
		change(damaged)
		if _, err := readEverything(damaged, DefaultLimits()); !errors.Is(err, ErrBadVolume) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
