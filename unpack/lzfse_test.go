package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

var lzfsePlain = map[string]string{
	"lzvn":   "c0ae81ecc03c4ae831777ce8fc420bfb3671d79db1882ad48bde2d48ab2069e6",
	"stored": "e5f48c55c49e92606d61e25a8e6731d796b9ba3d2c929135b81ec387203ff964",
	"packed": "0bc00d1bcf4ca9dc4398bb0e988df9b517208ee327445ccef7843a383896a87b",
}

var lzfsePlainBytes = map[string]int{"lzvn": 1500, "stored": 3000, "packed": 70000}

func lzfseStream(t *testing.T, name string) []byte {
	t.Helper()
	packed, err := os.ReadFile(filepath.Join("testdata", name+".lzfse"))
	if err != nil {
		t.Fatal(err)
	}
	return packed
}

func TestStreamsFromAppleCompressorDecodeToTheirSource(t *testing.T) {
	for name, want := range lzfsePlain {
		out, err := lzfseDecode(lzfseStream(t, name), lzfsePlainBytes[name])
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(out)) != want {
			t.Errorf("%s: %d bytes, %v", name, len(out), err)
		}
		if _, err := lzfseDecode(lzfseStream(t, name), lzfsePlainBytes[name]-1); !errors.Is(err, ErrBadLZFSE) {
			t.Errorf("%s: a stream that unpacks past the allowed size must be refused: %v", name, err)
		}
	}
}

func TestDamagedStreamsNeverPanicOrOutgrowTheLimit(t *testing.T) {
	for name := range lzfsePlain {
		packed := lzfseStream(t, name)
		most := lzfsePlainBytes[name]
		step := max(1, len(packed)/1500)
		for at := 0; at < len(packed); at += step {
			for _, flip := range []byte{0x01, 0x80, 0xff} {
				damaged := bytes.Clone(packed)
				damaged[at] ^= flip
				out, err := lzfseDecode(damaged, most)
				if len(out) > most {
					t.Fatalf("%s: byte %d: %d bytes out of a stream limited to %d", name, at, len(out), most)
				}
				if err != nil && !errors.Is(err, ErrBadLZFSE) && !errors.Is(err, ErrImageCompression) {
					t.Fatalf("%s: byte %d: %v", name, at, err)
				}
			}
			if out, err := lzfseDecode(packed[:at], most); err == nil {
				t.Fatalf("%s: a stream cut at byte %d decoded to %d bytes", name, at, len(out))
			}
		}
	}
}

func TestLZFSEChunksInADiskImageAreRead(t *testing.T) {
	packed := lzfseStream(t, "packed")
	length := (lzfsePlainBytes["packed"] + udifSectorBytes - 1) / udifSectorBytes * udifSectorBytes
	var fork bytes.Buffer
	table := chunkTable([]testChunk{{udifChunkLZFSE, packed, length}}, &fork)
	data := buildUDIF(map[string][]byte{"p": table}, fork.Bytes())
	image, err := openUDIF(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := image.Partitions[0].ReadAt(make([]byte, 16), 0); !errors.Is(err, ErrBadDiskImage) {
		t.Fatalf("a chunk that unpacks to less than a whole number of sectors is refused: %v", err)
	}
	whole := bytes.Repeat([]byte("sector of text. "), udifSectorBytes/16*8)
	stored := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, lzfseBlockRaw), uint32(len(whole)))
	stored = binary.LittleEndian.AppendUint32(append(stored, whole...), lzfseBlockEnd)
	fork.Reset()
	table = chunkTable([]testChunk{{udifChunkLZFSE, stored, len(whole)}}, &fork)
	data = buildUDIF(map[string][]byte{"p": table}, fork.Bytes())
	if image, err = openUDIF(bytes.NewReader(data), int64(len(data))); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(whole))
	if _, err := image.Partitions[0].ReadAt(got, 0); err != nil || !bytes.Equal(got, whole) {
		t.Fatalf("%v", err)
	}
}
