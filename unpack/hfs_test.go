package main

import (
	"bytes"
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

const (
	testBlock     = 512
	testNodeBytes = 4096
	treeBlocks    = 2 * testNodeBytes / testBlock
	catalogBlock  = 4
	attrBlock     = catalogBlock + treeBlocks
	helloBlock    = attrBlock + treeBlocks
	linkBlock     = helloBlock + 1
	bigBlock      = helloBlock + 2
	extentsBlock  = helloBlock + 8
	forkBlock     = extentsBlock + treeBlocks
	lzvnBlockAt   = forkBlock + 8
	testBlocks    = lzvnBlockAt + 4
)

func utf16be(name string) []byte {
	units := utf16.Encode([]rune(name))
	out := binary.BigEndian.AppendUint16(nil, uint16(len(units)))
	for _, unit := range units {
		out = binary.BigEndian.AppendUint16(out, unit)
	}
	return out
}

func catalogRecord(parent uint32, name string, data []byte) []byte {
	key := append(be32(parent), utf16be(name)...)
	record := append(binary.BigEndian.AppendUint16(nil, uint16(len(key))), key...)
	if len(record)%2 == 1 {
		record = append(record, 0)
	}
	return append(record, data...)
}

func folderData(id uint32) []byte {
	data := make([]byte, hfsFolderBytes)
	binary.BigEndian.PutUint16(data, hfsFolderRecord)
	binary.BigEndian.PutUint32(data[8:], id)
	binary.BigEndian.PutUint16(data[42:], 0x41ed)
	return data
}

func fileData(id uint32, mode uint16, flags byte, size uint64, start, count uint32) []byte {
	data := make([]byte, hfsFileBytes)
	binary.BigEndian.PutUint16(data, hfsFileRecord)
	binary.BigEndian.PutUint32(data[8:], id)
	data[41] = flags
	binary.BigEndian.PutUint16(data[42:], mode)
	binary.BigEndian.PutUint64(data[88:], size)
	binary.BigEndian.PutUint32(data[88+12:], count)
	binary.BigEndian.PutUint32(data[88+16:], start)
	binary.BigEndian.PutUint32(data[88+20:], count)
	return data
}

const lzvnPlainBytes = 1500

func lzvnStream(t *testing.T) []byte {
	t.Helper()
	packed, err := os.ReadFile(filepath.Join("testdata", "lzvn.lzfse"))
	if err != nil {
		t.Fatal(err)
	}
	return packed[12 : 12+binary.LittleEndian.Uint32(packed[8:])]
}

func lzvnHeader(kind uint32, body []byte) []byte {
	header := append([]byte(hfsCompressionMagic), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(header[4:], kind)
	binary.LittleEndian.PutUint64(header[8:], lzvnPlainBytes)
	return append(header, body...)
}

func attributeRecord(file uint32, value []byte) []byte {
	key := append(append([]byte{0, 0}, be32(file, 0)...), utf16be(hfsCompressionAttr)...)
	record := append(binary.BigEndian.AppendUint16(nil, uint16(len(key))), key...)
	record = append(record, be32(hfsInlineAttribute, 0, 0, uint32(len(value)))...)
	record = append(record, value...)
	if len(record)%2 == 1 {
		record = append(record, 0)
	}
	return record
}

func leafNode(records ...[]byte) []byte {
	node := make([]byte, testNodeBytes)
	node[8], node[9] = 0xff, 1
	binary.BigEndian.PutUint16(node[10:], uint16(len(records)))
	at := hfsNodeDescriptor
	for i, record := range records {
		binary.BigEndian.PutUint16(node[testNodeBytes-2*(i+1):], uint16(at))
		copy(node[at:], record)
		at += len(record)
	}
	binary.BigEndian.PutUint16(node[testNodeBytes-2*(len(records)+1):], uint16(at))
	return node
}

func headerNode() []byte {
	node := make([]byte, testNodeBytes)
	node[8] = 1
	binary.BigEndian.PutUint16(node[10:], 3)
	binary.BigEndian.PutUint32(node[hfsNodeDescriptor+2:], 1)
	binary.BigEndian.PutUint32(node[hfsNodeDescriptor+10:], 1)
	binary.BigEndian.PutUint32(node[hfsNodeDescriptor+14:], 1)
	binary.BigEndian.PutUint16(node[hfsNodeDescriptor+18:], testNodeBytes)
	return node
}

func putFork(header []byte, at int, start, count uint32) {
	binary.BigEndian.PutUint64(header[at:], uint64(count)*testBlock)
	binary.BigEndian.PutUint32(header[at+12:], count)
	binary.BigEndian.PutUint32(header[at+16:], start)
	binary.BigEndian.PutUint32(header[at+20:], count)
}

func testVolume(t *testing.T) []byte {
	t.Helper()
	return testVolumeNamed(t, "App.app")
}

func testVolumeNamed(t *testing.T, folder string) []byte {
	t.Helper()
	volume := make([]byte, testBlocks*testBlock)
	header := volume[hfsHeaderOffset : hfsHeaderOffset+hfsHeaderBytes]
	copy(header, "H+")
	binary.BigEndian.PutUint32(header[40:], testBlock)
	binary.BigEndian.PutUint32(header[44:], testBlocks)
	putFork(header, 272, catalogBlock, treeBlocks)
	putFork(header, 352, attrBlock, treeBlocks)
	big := bytes.Repeat([]byte("packed in the attribute. "), 40)
	packed := append([]byte(hfsCompressionMagic), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(packed[4:], hfsZlibInline)
	binary.LittleEndian.PutUint64(packed[8:], uint64(len(big)))
	packed = append(packed, zlibBytes(t, big)...)
	attrRecord := attributeRecord(19, packed)
	forked := bytes.Repeat([]byte("kept in the resource fork, block by block. "), 1700)
	inFork := append([]byte(hfsCompressionMagic), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(inFork[4:], hfsZlibInFork)
	binary.LittleEndian.PutUint64(inFork[8:], uint64(len(forked)))
	first, second := zlibBytes(t, forked[:hfsCompressedBlock]), zlibBytes(t, forked[hfsCompressedBlock:])
	resource := make([]byte, 260)
	binary.BigEndian.PutUint32(resource, 256)
	table := make([]byte, 4+16)
	binary.LittleEndian.PutUint32(table, 2)
	binary.LittleEndian.PutUint32(table[4:], uint32(len(table)))
	binary.LittleEndian.PutUint32(table[8:], uint32(len(first)))
	binary.LittleEndian.PutUint32(table[12:], uint32(len(table)+len(first)))
	binary.LittleEndian.PutUint32(table[16:], uint32(len(second)))
	resource = append(append(append(resource, table...), first...), second...)
	if len(resource) > 8*testBlock {
		t.Fatalf("resource fork of %d bytes does not fit the test volume", len(resource))
	}
	lzvnFork := append(binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, 8), uint32(8+len(lzvnStream(t)))), lzvnStream(t)...)
	lzvnFile := fileData(22, 0x81a4, hfsCompressedFlag, 0, 0, 0)
	binary.BigEndian.PutUint64(lzvnFile[168:], uint64(len(lzvnFork)))
	binary.BigEndian.PutUint32(lzvnFile[168+12:], 4)
	binary.BigEndian.PutUint32(lzvnFile[168+16:], lzvnBlockAt)
	binary.BigEndian.PutUint32(lzvnFile[168+20:], 4)
	forkedFile := fileData(21, 0x81a4, hfsCompressedFlag, 0, 0, 0)
	binary.BigEndian.PutUint64(forkedFile[168:], uint64(len(resource)))
	binary.BigEndian.PutUint32(forkedFile[168+12:], 8)
	binary.BigEndian.PutUint32(forkedFile[168+16:], forkBlock)
	binary.BigEndian.PutUint32(forkedFile[168+20:], 8)
	copy(volume[catalogBlock*testBlock:], headerNode())
	copy(volume[catalogBlock*testBlock+testNodeBytes:], leafNode(
		catalogRecord(1, "Volume", folderData(2)),
		catalogRecord(2, folder, folderData(16)),
		catalogRecord(2, "Applications", fileData(18, 0xa1ed, 0, 13, linkBlock, 1)),
		catalogRecord(16, "big.txt", fileData(19, 0x81a4, hfsCompressedFlag, 0, 0, 0)),
		catalogRecord(16, "hello.txt", fileData(17, 0x81a4, 0, 5, helloBlock, 1)),
		catalogRecord(16, "a/b", fileData(20, 0x81a4, 0, 3, bigBlock, 1)),
		catalogRecord(16, "forked.bin", forkedFile),
		catalogRecord(16, "lzvn-fork.txt", lzvnFile),
		catalogRecord(16, "lzvn-inline.txt", fileData(23, 0x81a4, hfsCompressedFlag, 0, 0, 0)),
	))
	copy(volume[lzvnBlockAt*testBlock:], lzvnFork)
	copy(volume[forkBlock*testBlock:], resource)
	copy(volume[attrBlock*testBlock:], headerNode())
	copy(volume[attrBlock*testBlock+testNodeBytes:], leafNode(attrRecord, attributeRecord(21, inFork), attributeRecord(22, lzvnHeader(hfsLZVNInFork, nil)), attributeRecord(23, lzvnHeader(hfsLZVNInline, lzvnStream(t)))))
	copy(volume[helloBlock*testBlock:], "hello")
	copy(volume[linkBlock*testBlock:], "/Applications")
	copy(volume[bigBlock*testBlock:], "abc")
	return volume
}

func imageOf(volume []byte) []byte {
	var fork bytes.Buffer
	table := chunkTable([]testChunk{{udifChunkRaw, volume, len(volume)}}, &fork)
	return buildUDIF(map[string][]byte{"disk image (Apple_HFS : 0)": table}, fork.Bytes())
}

func extractImage(t *testing.T, data []byte) (Manifest, string, error) {
	t.Helper()
	return extractImageWithin(t, data, DefaultLimits())
}

func extractImageWithin(t *testing.T, data []byte, limits Limits) (Manifest, string, error) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.dmg")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	manifest, err := Extract(path, out, limits)
	return manifest, out, err
}

func recordOf(volume []byte, name string) int {
	leaf := catalogBlock*testBlock + testNodeBytes
	return leaf + bytes.Index(volume[leaf:], utf16be(name)[2:]) + len(utf16be(name)) - 2
}

func TestDiskImageWithAnHFSVolumeIsUnpacked(t *testing.T) {
	manifest, out, err := extractImage(t, imageOf(testVolume(t)))
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Format != FormatDMG || len(manifest.Files) != 6 || len(manifest.SkippedLinks) != 1 || manifest.SkippedLinks[0] != "Applications" {
		t.Fatalf("%+v", manifest)
	}
	for name, want := range map[string]string{"App.app/hello.txt": "hello", "App.app/a_b": "abc"} {
		got, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(name)))
		if err != nil || string(got) != want {
			t.Fatalf("%s: %q %v", name, got, err)
		}
	}
	big, err := os.ReadFile(filepath.Join(out, "App.app", "big.txt"))
	if err != nil || len(big) != 1000 || !strings.HasPrefix(string(big), "packed in the attribute. ") {
		t.Fatalf("a file compressed inside its attribute comes out whole: %d %v", len(big), err)
	}
	forked, err := os.ReadFile(filepath.Join(out, "App.app", "forked.bin"))
	if err != nil || len(forked) != 43*1700 || !strings.HasSuffix(string(forked), "block by block. ") {
		t.Fatalf("a file compressed block by block in its resource fork comes out whole: %d %v", len(forked), err)
	}
	for _, name := range []string{"lzvn-fork.txt", "lzvn-inline.txt"} {
		got, err := os.ReadFile(filepath.Join(out, "App.app", name))
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(got)) != lzfsePlain["lzvn"] {
			t.Fatalf("%s: %d bytes %v", name, len(got), err)
		}
	}
	if _, err := os.Lstat(filepath.Join(out, "Applications")); !os.IsNotExist(err) {
		t.Fatal("a link to an absolute path is recorded, never created")
	}
}

func TestHostileHFSVolumesAreRefusedAndLeaveNothingBehind(t *testing.T) {
	catalogLeaf := catalogBlock*testBlock + testNodeBytes
	cases := map[string]func(volume []byte){
		"no signature":                   func(v []byte) { copy(v[hfsHeaderOffset:], "XX") },
		"block size zero":                func(v []byte) { binary.BigEndian.PutUint32(v[hfsHeaderOffset+40:], 0) },
		"block size odd":                 func(v []byte) { binary.BigEndian.PutUint32(v[hfsHeaderOffset+40:], 1000) },
		"more blocks than the image":     func(v []byte) { binary.BigEndian.PutUint32(v[hfsHeaderOffset+44:], 1<<30) },
		"catalog outside the volume":     func(v []byte) { binary.BigEndian.PutUint32(v[hfsHeaderOffset+272+16:], 1<<20) },
		"catalog larger than the volume": func(v []byte) { binary.BigEndian.PutUint64(v[hfsHeaderOffset+272:], 1<<40) },
		"node size zero":                 func(v []byte) { binary.BigEndian.PutUint16(v[catalogBlock*testBlock+hfsNodeDescriptor+18:], 0) },
		"node size not a power of two":   func(v []byte) { binary.BigEndian.PutUint16(v[catalogBlock*testBlock+hfsNodeDescriptor+18:], 600) },
		"first leaf out of range":        func(v []byte) { binary.BigEndian.PutUint32(v[catalogBlock*testBlock+hfsNodeDescriptor+10:], 99) },
		"leaf chain loops":               func(v []byte) { binary.BigEndian.PutUint32(v[catalogLeaf:], 1) },
		"leaf that is not a leaf":        func(v []byte) { v[catalogLeaf+8] = 0 },
		"record count beyond the node":   func(v []byte) { binary.BigEndian.PutUint16(v[catalogLeaf+10:], 5000) },
		"record offset beyond the node":  func(v []byte) { binary.BigEndian.PutUint16(v[catalogLeaf+testNodeBytes-2:], 60000) },
		"record offsets going backwards": func(v []byte) { binary.BigEndian.PutUint16(v[catalogLeaf+testNodeBytes-4:], 2) },
		"file extent outside the volume": func(v []byte) {
			at := bytes.Index(v[catalogLeaf:], utf16be("hello.txt")[2:])
			binary.BigEndian.PutUint32(v[catalogLeaf+at+18+88+16:], 1<<28)
		},
		"file larger than the volume": func(v []byte) {
			at := bytes.Index(v[catalogLeaf:], utf16be("hello.txt")[2:])
			binary.BigEndian.PutUint64(v[catalogLeaf+at+18+88:], 1<<40)
		},
		"file needing extents that do not exist": func(v []byte) {
			at := bytes.Index(v[catalogLeaf:], utf16be("hello.txt")[2:])
			binary.BigEndian.PutUint64(v[catalogLeaf+at+18+88:], 9*testBlock)
		},
		"compressed file with a broken stream": func(v []byte) {
			at := bytes.Index(v, []byte(hfsCompressionMagic))
			v[at+hfsCompressedHead+4] ^= 0xff
		},
		"compressed file without its attribute": func(v []byte) {
			at := bytes.Index(v, []byte(hfsCompressionMagic))
			copy(v[at:], "nope")
		},
	}
	for name, change := range cases {
		volume := testVolume(t)
		change(volume)
		manifest, out, err := extractImage(t, imageOf(volume))
		if err == nil {
			t.Fatalf("%s: unpacked anyway: %+v", name, manifest)
		}
		if !errors.Is(err, ErrBadVolume) && !errors.Is(err, ErrBadDiskImage) {
			t.Fatalf("%s: %v", name, err)
		}
		if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
			t.Fatalf("%s: left files behind", name)
		}
	}
}

func TestPathsInsideAVolumeCannotEscapeAndUnsupportedPartsAreNamed(t *testing.T) {
	if manifest, _, err := extractImage(t, imageOf(testVolumeNamed(t, ".."))); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("a folder named dot-dot: %+v %v", manifest, err)
	}
	slashed, out, err := extractImage(t, imageOf(testVolumeNamed(t, "../../up")))
	if err != nil || len(slashed.Files) != 6 {
		t.Fatalf("%+v %v", slashed, err)
	}
	if _, err := os.Stat(filepath.Join(out, ".._.._up", "hello.txt")); err != nil {
		t.Fatalf("a slash inside a name is part of the name, never a separator: %v", err)
	}
	relative := testVolume(t)
	copy(relative[linkBlock*testBlock:], "../../../etc")
	if manifest, _, err := extractImage(t, imageOf(relative)); !errors.Is(err, ErrUnsafeLink) {
		t.Fatalf("a relative link that climbs out is refused: %+v %v", manifest, err)
	}
	lzvn := testVolume(t)
	header := bytes.Index(lzvn, []byte(hfsCompressionMagic))
	binary.LittleEndian.PutUint32(lzvn[header+4:], 12)
	if manifest, _, err := extractImage(t, imageOf(lzvn)); !errors.Is(err, ErrUnsupported) || !errors.Is(err, ErrImageCompression) {
		t.Fatalf("a file compression this reader lacks is named, not guessed at: %+v %v", manifest, err)
	}
	apfs := make([]byte, 8192)
	copy(apfs[32:], "NXSB")
	if manifest, _, err := extractImage(t, imageOf(apfs)); !errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), "APFS") {
		t.Fatalf("%+v %v", manifest, err)
	}
	if manifest, _, err := extractImage(t, imageOf(make([]byte, 8192))); !errors.Is(err, ErrBadDiskImage) {
		t.Fatalf("an image with no volume inside: %+v %v", manifest, err)
	}
}

func TestRealDiskImageYieldsItsAppBundle(t *testing.T) {
	sample := filepath.Join("..", "samples", "dmg", "Cicada-1.10.1-macOS-AppleSilicon.dmg")
	if _, err := os.Stat(sample); err != nil {
		t.Skip("sample not downloaded; run tools/fetch-samples.sh --only dmg")
	}
	out := filepath.Join(t.TempDir(), "out")
	manifest, err := Extract(sample, out, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Format != FormatDMG || manifest.Package == nil || manifest.Package.Bundle == nil || manifest.Package.Bundle.Identifier != "com.wquguru.cicada" || !manifest.Package.Bundle.Desktop {
		t.Fatalf("%+v", manifest.Package)
	}
	program, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(manifest.Package.MainProgram)))
	if err != nil || len(program) < 4 || binary.LittleEndian.Uint32(program) != 0xfeedfacf {
		t.Fatalf("the main program is a 64-bit Mach-O: %v", err)
	}
	choice, err := Choose(out, manifest.Files)
	if err != nil || choice.Primary.Kind != KindMachO || choice.Primary.Path != manifest.Package.MainProgram {
		t.Fatalf("%+v %v", choice.Primary, err)
	}
}

func TestCraftedVolumesCannotHangOrOutgrowTheLimits(t *testing.T) {
	even := func(at int) int { return at + at%2 }
	data := func(v []byte, name string) int { return even(recordOf(v, name)) }
	cases := map[string]struct {
		change func(v []byte)
		limits func(l *Limits)
		want   error
	}{
		"an extent record that adds nothing": {change: func(v []byte) {
			binary.BigEndian.PutUint64(v[data(v, "hello.txt")+88:], 9*testBlock)
			putFork(v[hfsHeaderOffset:], 192, extentsBlock, treeBlocks)
			copy(v[extentsBlock*testBlock:], headerNode())
			key := append([]byte{0, 10, hfsDataFork, 0}, be32(17, 1)...)
			copy(v[extentsBlock*testBlock+testNodeBytes:], leafNode(append(key, make([]byte, 64)...)))
		}, want: ErrBadVolume},
		"more entries than the limit": {limits: func(l *Limits) { l.MaxFiles = 5 }, want: ErrTooManyFiles},
		"a device node":               {change: func(v []byte) { binary.BigEndian.PutUint16(v[data(v, "hello.txt")+42:], 0x21a4) }, want: ErrUnsafeType},
		"an entry under a folder that does not exist": {change: func(v []byte) {
			at := recordOf(v, "hello.txt") - len(utf16be("hello.txt")) - 4
			binary.BigEndian.PutUint32(v[at:], 999)
		}, want: ErrBadVolume},
		"a compressed file larger than a file may be": {change: func(v []byte) {
			at := bytes.Index(v, []byte(hfsCompressionMagic))
			binary.LittleEndian.PutUint64(v[at+8:], 1<<40)
		}, want: ErrFileTooLarge},
		"a compressed file that states the wrong size": {change: func(v []byte) {
			at := bytes.Index(v, []byte(hfsCompressionMagic))
			binary.LittleEndian.PutUint64(v[at+8:], 999)
		}, want: ErrBadVolume},
		"a block table that disagrees with the stated size": {change: func(v []byte) {
			binary.LittleEndian.PutUint32(v[forkBlock*testBlock+260:], 9)
		}, want: ErrBadVolume},
		"a compressed block pointing outside its fork": {change: func(v []byte) {
			binary.LittleEndian.PutUint32(v[forkBlock*testBlock+264:], 1<<30)
		}, want: ErrBadVolume},
		"a file over the per-file limit": {limits: func(l *Limits) { l.MaxFileBytes = 100 }, want: ErrFileTooLarge},
		"files over the total limit":     {limits: func(l *Limits) { l.MaxTotalBytes = 2000 }, want: ErrTotalTooBig},
	}
	for name, item := range cases {
		volume := testVolume(t)
		if item.change != nil {
			item.change(volume)
		}
		limits := DefaultLimits()
		if item.limits != nil {
			item.limits(&limits)
		}
		manifest, out, err := extractImageWithin(t, imageOf(volume), limits)
		if !errors.Is(err, item.want) {
			t.Fatalf("%s: %+v %v", name, manifest, err)
		}
		if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
			t.Fatalf("%s: left files behind", name)
		}
	}
}

func TestHardLinksAreRecordedNotWrittenAndReReadingIsCapped(t *testing.T) {
	linked := testVolume(t)
	copy(linked[recordOf(linked, "hello.txt")+recordOf(linked, "hello.txt")%2+48:], hfsHardLinkType)
	manifest, out, err := extractImage(t, imageOf(linked))
	if err != nil || len(manifest.Files) != 5 || len(manifest.SkippedLinks) != 2 {
		t.Fatalf("%+v %v", manifest, err)
	}
	if _, err := os.Lstat(filepath.Join(out, "App.app", "hello.txt")); !os.IsNotExist(err) {
		t.Fatal("a hard-link placeholder is not written as an empty file")
	}
	plain := bytes.Repeat([]byte{1}, 4*udifSectorBytes)
	var fork bytes.Buffer
	table := chunkTable([]testChunk{{udifChunkZlib, zlibBytes(t, plain), len(plain)}, {udifChunkZlib, zlibBytes(t, plain), len(plain)}}, &fork)
	data := buildUDIF(map[string][]byte{"p": table}, fork.Bytes())
	image, err := openUDIF(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	partition := image.Partitions[0]
	var failure error
	for range 2 * (udifRereadAllowance/len(plain) + 8) {
		for _, offset := range []int64{0, int64(len(plain))} {
			if _, err := partition.ReadAt(make([]byte, 1), offset); err != nil {
				failure = err
			}
		}
		if failure != nil {
			break
		}
	}
	if !errors.Is(failure, ErrBadDiskImage) {
		t.Fatalf("bouncing between two compressed chunks must be stopped: %v", failure)
	}
}
