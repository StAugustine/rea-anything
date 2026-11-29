package main

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

type testChunk struct {
	kind uint32
	data []byte
	size int
}

func be32(values ...uint32) []byte {
	out := make([]byte, 0, len(values)*4)
	for _, value := range values {
		out = binary.BigEndian.AppendUint32(out, value)
	}
	return out
}

func be64(values ...uint64) []byte {
	out := make([]byte, 0, len(values)*8)
	for _, value := range values {
		out = binary.BigEndian.AppendUint64(out, value)
	}
	return out
}

func zlibBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	var packed bytes.Buffer
	writer := zlib.NewWriter(&packed)
	if _, err := writer.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return packed.Bytes()
}

func chunkTable(chunks []testChunk, fork *bytes.Buffer) []byte {
	table := append([]byte(udifTableMagic), be32(1)...)
	table = append(table, make([]byte, udifTableHeadBytes-8)...)
	binary.BigEndian.PutUint32(table[200:], uint32(len(chunks)+1))
	sector := uint64(0)
	for _, chunk := range chunks {
		offset := uint64(fork.Len())
		fork.Write(chunk.data)
		sectors := uint64(chunk.size / udifSectorBytes)
		table = append(table, be32(chunk.kind, 0)...)
		table = append(table, be64(sector, sectors, offset, uint64(len(chunk.data)))...)
		sector += sectors
	}
	table = append(table, be32(udifChunkEnd, 0)...)
	return append(table, be64(sector, 0, uint64(fork.Len()), 0)...)
}

func buildUDIF(tables map[string][]byte, fork []byte) []byte {
	plist := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>resource-fork</key><dict><key>blkx</key><array>`
	for name, table := range tables {
		plist += fmt.Sprintf(`<dict><key>Name</key><string>%s</string><key>Data</key><data>%s</data></dict>`, name, base64.StdEncoding.EncodeToString(table))
	}
	plist += `</array></dict></dict></plist>`
	trailer := make([]byte, udifTrailerBytes)
	copy(trailer, udifTrailerMagic)
	binary.BigEndian.PutUint64(trailer[24:], 0)
	binary.BigEndian.PutUint64(trailer[32:], uint64(len(fork)))
	binary.BigEndian.PutUint64(trailer[216:], uint64(len(fork)))
	binary.BigEndian.PutUint64(trailer[224:], uint64(len(plist)))
	return append(append(append([]byte{}, fork...), plist...), trailer...)
}

func TestDiskImagePartitionsReadBackAcrossChunkKinds(t *testing.T) {
	first := bytes.Repeat([]byte("zlib-chunk-"), 512*4/11+1)[:512*4]
	second := bytes.Repeat([]byte("raw!"), 512*2/4)
	var fork bytes.Buffer
	table := chunkTable([]testChunk{
		{udifChunkZlib, zlibBytes(t, first), len(first)},
		{udifChunkZero, nil, 512 * 3},
		{udifChunkRaw, second, len(second)},
		{udifChunkIgnore, nil, 512},
	}, &fork)
	data := buildUDIF(map[string][]byte{"disk image (Apple_HFS : 0)": table}, fork.Bytes())
	image, err := openUDIF(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	partition := image.Partitions[0]
	want := append(append(append(append([]byte{}, first...), make([]byte, 512*3)...), second...), make([]byte, 512)...)
	if partition.Size() != int64(len(want)) || partition.Name != "disk image (Apple_HFS : 0)" {
		t.Fatalf("%d %q", partition.Size(), partition.Name)
	}
	got := make([]byte, len(want))
	if _, err := partition.ReadAt(got, 0); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("whole read: %v", err)
	}
	for _, span := range [][2]int{{0, 1}, {2040, 20}, {2047, 2}, {3583, 600}, {len(want) - 5, 5}, {1000, 3000}} {
		piece := make([]byte, span[1])
		if _, err := partition.ReadAt(piece, int64(span[0])); err != nil || !bytes.Equal(piece, want[span[0]:span[0]+span[1]]) {
			t.Fatalf("read %v: %v", span, err)
		}
	}
	if n, err := partition.ReadAt(make([]byte, 10), int64(len(want)-4)); n != 4 || !errors.Is(err, io.EOF) {
		t.Fatalf("a read past the end stops there: %d %v", n, err)
	}
}

func TestDiskImagesThatCannotBeTrustedAreRefused(t *testing.T) {
	content := bytes.Repeat([]byte{7}, 512)
	build := func(change func(table []byte, fork *bytes.Buffer) []byte) []byte {
		var fork bytes.Buffer
		table := chunkTable([]testChunk{{udifChunkZlib, zlibBytes(t, content), 512}}, &fork)
		if change != nil {
			table = change(table, &fork)
		}
		return buildUDIF(map[string][]byte{"p": table}, fork.Bytes())
	}
	open := func(data []byte) (*udifImage, error) { return openUDIF(bytes.NewReader(data), int64(len(data))) }
	cases := map[string][]byte{
		"empty":             nil,
		"no trailer":        bytes.Repeat([]byte{1}, 2048),
		"truncated table":   build(func(table []byte, _ *bytes.Buffer) []byte { return table[:100] }),
		"wrong table magic": build(func(table []byte, _ *bytes.Buffer) []byte { copy(table, "nope"); return table }),
		"huge chunk count": build(func(table []byte, _ *bytes.Buffer) []byte {
			binary.BigEndian.PutUint32(table[200:], 0x7fffffff)
			return table
		}),
		"chunk beyond the data": build(func(table []byte, _ *bytes.Buffer) []byte {
			binary.BigEndian.PutUint64(table[udifTableHeadBytes+24:], 1<<40)
			return table
		}),
		"chunk that unpacks to gigabytes": build(func(table []byte, _ *bytes.Buffer) []byte {
			binary.BigEndian.PutUint64(table[udifTableHeadBytes+16:], 1<<30)
			return table
		}),
		"gap between chunks": build(func(table []byte, _ *bytes.Buffer) []byte {
			binary.BigEndian.PutUint64(table[udifTableHeadBytes+8:], 99)
			return table
		}),
	}
	for name, data := range cases {
		if image, err := open(data); !errors.Is(err, ErrBadDiskImage) {
			t.Fatalf("%s: %+v %v", name, image, err)
		}
	}
	trailerOutside := build(nil)
	binary.BigEndian.PutUint64(trailerOutside[len(trailerOutside)-udifTrailerBytes+216:], 1<<50)
	if _, err := open(trailerOutside); !errors.Is(err, ErrBadDiskImage) {
		t.Fatalf("a property list offset outside the file: %v", err)
	}
	lying := build(func(table []byte, _ *bytes.Buffer) []byte {
		binary.BigEndian.PutUint64(table[udifTableHeadBytes+16:], 8)
		return table
	})
	image, err := open(lying)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := image.Partitions[0].ReadAt(make([]byte, 4096), 0); !errors.Is(err, ErrBadDiskImage) {
		t.Fatalf("a chunk that unpacks to less than it claims: %v", err)
	}
	for kind, name := range map[uint32]string{udifChunkLZFSE: "lzfse", udifChunkADC: "adc", 0x80000099: "unknown"} {
		data := build(func(table []byte, _ *bytes.Buffer) []byte {
			binary.BigEndian.PutUint32(table[udifTableHeadBytes:], kind)
			return table
		})
		image, err := open(data)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := image.Partitions[0].ReadAt(make([]byte, 512), 0); !errors.Is(err, ErrImageCompression) {
			t.Fatalf("%s must be named as unsupported compression: %v", name, err)
		}
	}
}

func TestRealDiskImageHoldsAnHFSVolume(t *testing.T) {
	path := filepath.Join("..", "samples", "dmg", "Cicada-1.10.1-macOS-AppleSilicon.dmg")
	file, err := os.Open(path)
	if err != nil {
		t.Skip("sample not downloaded; run tools/fetch-samples.sh --only dmg")
	}
	info, err := file.Stat()
	if err != nil {
		t.Fatal(err)
	}
	image, err := openUDIF(file, info.Size())
	if err != nil {
		t.Fatal(err)
	}
	volume, kind, err := image.volume()
	if err != nil || kind != "hfs" {
		t.Fatalf("%v %q", err, kind)
	}
	head := make([]byte, 1536)
	if _, err := volume.ReadAt(head, 0); err != nil {
		t.Fatal(err)
	}
	blockSize := binary.BigEndian.Uint32(head[1024+40:])
	blocks := binary.BigEndian.Uint32(head[1024+44:])
	if blockSize == 0 || int64(blockSize)*int64(blocks) > volume.Size() {
		t.Fatalf("volume header does not fit the partition: %d x %d in %d", blockSize, blocks, volume.Size())
	}
	t.Logf("%d partitions; HFS+ volume %q of %d MB, block size %d", len(image.Partitions), volume.Name, volume.Size()>>20, blockSize)
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}
