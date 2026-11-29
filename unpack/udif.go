package main

import (
	"bytes"
	"compress/bzip2"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sort"
)

const (
	FormatDMG           = "dmg"
	udifTrailerBytes    = 512
	udifTrailerMagic    = "koly"
	udifTableMagic      = "mish"
	udifSectorBytes     = 512
	udifTableHeadBytes  = 204
	udifChunkEntryBytes = 40
	udifMaxPlistBytes   = plistMaxBytes
	udifMaxPartitions   = 64
	udifMaxChunks       = 1 << 20
	udifMaxChunkBytes   = 8 << 20
	udifMaxImageBytes   = 4 << 30
	udifRereadFactor    = 3
	udifRereadAllowance = 64 << 20
	udifXZHeadBytes     = 128
	udifChunkZero       = 0x00000000
	udifChunkRaw        = 0x00000001
	udifChunkIgnore     = 0x00000002
	udifChunkADC        = 0x80000004
	udifChunkZlib       = 0x80000005
	udifChunkBzip2      = 0x80000006
	udifChunkLZFSE      = 0x80000007
	udifChunkLZMA       = 0x80000008
	udifChunkComment    = 0x7ffffffe
	udifChunkEnd        = 0xffffffff
)

var (
	ErrBadDiskImage     = errors.New("malformed disk image")
	ErrImageCompression = errors.New("the disk image uses a compression this reader does not support")
)

type udifChunk struct {
	kind   uint32
	start  int64
	length int64
	offset int64
	stored int64
}

type udifPartition struct {
	Name   string
	chunks []udifChunk
	size   int64
	stored int64
	source io.ReaderAt
	cached int
	buffer []byte
	worked int64
}

type udifImage struct {
	Partitions []*udifPartition
}

func looksLikeUDIF(file io.ReaderAt, size int64) bool {
	if size < udifTrailerBytes {
		return false
	}
	magic := make([]byte, len(udifTrailerMagic))
	_, err := file.ReadAt(magic, size-udifTrailerBytes)
	return err == nil && string(magic) == udifTrailerMagic
}

func readChunkTable(name string, table []byte, dataFork, forkBytes int64, source io.ReaderAt) (*udifPartition, error) {
	if len(table) < udifTableHeadBytes || string(table[:4]) != udifTableMagic {
		return nil, fmt.Errorf("%w: chunk table of %q", ErrBadDiskImage, name)
	}
	dataOffset := binary.BigEndian.Uint64(table[24:])
	count := binary.BigEndian.Uint32(table[200:])
	if int64(count) > udifMaxChunks || udifTableHeadBytes+int64(count)*udifChunkEntryBytes > int64(len(table)) {
		return nil, fmt.Errorf("%w: %d chunks in %q", ErrBadDiskImage, count, name)
	}
	partition := &udifPartition{Name: name, source: source, cached: -1}
	for i := range int(count) {
		entry := table[udifTableHeadBytes+i*udifChunkEntryBytes:]
		kind := binary.BigEndian.Uint32(entry)
		sector := binary.BigEndian.Uint64(entry[8:])
		sectors := binary.BigEndian.Uint64(entry[16:])
		offset := binary.BigEndian.Uint64(entry[24:])
		stored := binary.BigEndian.Uint64(entry[32:])
		if kind == udifChunkEnd {
			break
		}
		if kind == udifChunkComment {
			continue
		}
		if sector > udifMaxImageBytes/udifSectorBytes || sectors > udifMaxImageBytes/udifSectorBytes || offset > uint64(forkBytes) || stored > uint64(forkBytes)-offset || dataOffset > uint64(forkBytes) {
			return nil, fmt.Errorf("%w: chunk %d of %q is out of range", ErrBadDiskImage, i, name)
		}
		chunk := udifChunk{kind: kind, start: int64(sector) * udifSectorBytes, length: int64(sectors) * udifSectorBytes, offset: dataFork + int64(dataOffset) + int64(offset), stored: int64(stored)}
		if chunk.length == 0 {
			continue
		}
		compressed := kind != udifChunkZero && kind != udifChunkIgnore && kind != udifChunkRaw
		if compressed && chunk.length > udifMaxChunkBytes {
			return nil, fmt.Errorf("%w: chunk %d of %q unpacks to %d bytes", ErrBadDiskImage, i, name, chunk.length)
		}
		if chunk.start != partition.size {
			return nil, fmt.Errorf("%w: chunks of %q are not contiguous", ErrBadDiskImage, name)
		}
		partition.size += chunk.length
		if kind != udifChunkZero && kind != udifChunkIgnore {
			partition.stored += chunk.length
		}
		if partition.size > udifMaxImageBytes {
			return nil, fmt.Errorf("%w: %q is larger than this reader accepts", ErrBadDiskImage, name)
		}
		partition.chunks = append(partition.chunks, chunk)
	}
	return partition, nil
}

func openUDIF(file io.ReaderAt, size int64) (*udifImage, error) {
	if !looksLikeUDIF(file, size) {
		return nil, fmt.Errorf("%w: no trailer", ErrBadDiskImage)
	}
	trailer := make([]byte, udifTrailerBytes)
	if _, err := file.ReadAt(trailer, size-udifTrailerBytes); err != nil {
		return nil, errors.Join(ErrBadDiskImage, err)
	}
	dataFork := binary.BigEndian.Uint64(trailer[24:])
	forkBytes := binary.BigEndian.Uint64(trailer[32:])
	plistOffset := binary.BigEndian.Uint64(trailer[216:])
	plistBytes := binary.BigEndian.Uint64(trailer[224:])
	limit := uint64(size - udifTrailerBytes)
	if forkBytes == 0 {
		forkBytes = limit - min(dataFork, limit)
	}
	if dataFork > limit || forkBytes > limit-dataFork || plistBytes == 0 || plistBytes > udifMaxPlistBytes || plistOffset > limit || plistBytes > limit-plistOffset {
		return nil, fmt.Errorf("%w: trailer points outside the file", ErrBadDiskImage)
	}
	raw := make([]byte, plistBytes)
	if _, err := file.ReadAt(raw, int64(plistOffset)); err != nil {
		return nil, errors.Join(ErrBadDiskImage, err)
	}
	described, err := parsePlist(raw)
	if err != nil {
		return nil, errors.Join(ErrBadDiskImage, err)
	}
	fork, _ := described["resource-fork"].(map[string]any)
	tables, _ := fork["blkx"].([]any)
	if len(tables) == 0 || len(tables) > udifMaxPartitions {
		return nil, fmt.Errorf("%w: %d partitions", ErrBadDiskImage, len(tables))
	}
	image := &udifImage{}
	for _, item := range tables {
		entry, _ := item.(map[string]any)
		table, _ := entry["Data"].([]byte)
		name, _ := entry["Name"].(string)
		partition, err := readChunkTable(plain(name), table, int64(dataFork), int64(forkBytes), file)
		if err != nil {
			return nil, err
		}
		image.Partitions = append(image.Partitions, partition)
	}
	return image, nil
}

func (p *udifPartition) Size() int64 {
	return p.size
}

func (p *udifPartition) unpackLZFSE(chunk udifChunk) ([]byte, error) {
	if chunk.stored > 2*chunk.length+udifSectorBytes {
		return nil, fmt.Errorf("%w: a chunk stores %d bytes to hold %d", ErrBadDiskImage, chunk.stored, chunk.length)
	}
	if err := p.account(chunk); err != nil {
		return nil, err
	}
	packed := make([]byte, chunk.stored)
	if _, err := p.source.ReadAt(packed, chunk.offset); err != nil {
		return nil, errors.Join(ErrBadDiskImage, err)
	}
	out, err := lzfseDecode(packed, int(chunk.length))
	if err != nil {
		return nil, errors.Join(ErrBadDiskImage, err)
	}
	if int64(len(out)) != chunk.length {
		return nil, fmt.Errorf("%w: a chunk unpacks to %d bytes where it states %d", ErrBadDiskImage, len(out), chunk.length)
	}
	return out, nil
}

func (p *udifPartition) account(chunk udifChunk) error {
	p.worked += chunk.length + chunk.stored
	if p.worked > udifRereadFactor*p.stored+udifRereadAllowance {
		return fmt.Errorf("%w: the image is laid out so that the same chunks must be unpacked over and over", ErrBadDiskImage)
	}
	return nil
}

func (p *udifPartition) unpack(chunk udifChunk) ([]byte, error) {
	if chunk.kind == udifChunkLZFSE {
		return p.unpackLZFSE(chunk)
	}
	stored := io.NewSectionReader(p.source, chunk.offset, chunk.stored)
	var plainReader io.Reader
	switch chunk.kind {
	case udifChunkZlib:
		reader, err := zlib.NewReader(stored)
		if err != nil {
			return nil, errors.Join(ErrBadDiskImage, err)
		}
		plainReader = reader
	case udifChunkBzip2:
		plainReader = bzip2.NewReader(stored)
	case udifChunkLZMA:
		head := make([]byte, min(chunk.stored, udifXZHeadBytes))
		if _, err := p.source.ReadAt(head, chunk.offset); err != nil {
			return nil, errors.Join(ErrBadDiskImage, err)
		}
		reader, err := xzReader(stored, head)
		if err != nil {
			return nil, errors.Join(ErrBadDiskImage, err)
		}
		plainReader = reader
	case udifChunkADC:
		return nil, fmt.Errorf("%w: ADC", ErrImageCompression)
	default:
		return nil, fmt.Errorf("%w: chunk type %#x", ErrImageCompression, chunk.kind)
	}
	if err := p.account(chunk); err != nil {
		return nil, err
	}
	out := make([]byte, chunk.length)
	if _, err := io.ReadFull(plainReader, out); err != nil {
		return nil, errors.Join(ErrBadDiskImage, err)
	}
	return out, nil
}

func (p *udifPartition) ReadAt(target []byte, offset int64) (int, error) {
	if offset < 0 {
		return 0, ErrBadDiskImage
	}
	read := 0
	for read < len(target) {
		at := offset + int64(read)
		if at >= p.size {
			return read, io.EOF
		}
		index := sort.Search(len(p.chunks), func(i int) bool { return p.chunks[i].start+p.chunks[i].length > at })
		chunk := p.chunks[index]
		within := at - chunk.start
		want := min(int64(len(target)-read), chunk.length-within)
		piece := target[read : read+int(want)]
		switch chunk.kind {
		case udifChunkZero, udifChunkIgnore:
			clear(piece)
		case udifChunkRaw:
			if within+want > chunk.stored {
				return read, fmt.Errorf("%w: a stored chunk is shorter than it claims", ErrBadDiskImage)
			}
			if _, err := p.source.ReadAt(piece, chunk.offset+within); err != nil {
				return read, errors.Join(ErrBadDiskImage, err)
			}
		default:
			if p.cached != index {
				unpacked, err := p.unpack(chunk)
				if err != nil {
					return read, err
				}
				p.buffer, p.cached = unpacked, index
			}
			copy(piece, p.buffer[within:within+want])
		}
		read += int(want)
	}
	return read, nil
}

func (image *udifImage) volume() (*udifPartition, string, error) {
	var apfs *udifPartition
	for _, partition := range image.Partitions {
		head := make([]byte, 2048)
		if partition.size < int64(len(head)) {
			continue
		}
		if _, err := partition.ReadAt(head, 0); err != nil {
			if errors.Is(err, ErrImageCompression) {
				return nil, "", err
			}
			continue
		}
		if signature := string(head[1024:1026]); signature == "H+" || signature == "HX" {
			return partition, "hfs", nil
		}
		if bytes.Equal(head[32:36], []byte("NXSB")) {
			apfs = partition
		}
	}
	if apfs != nil {
		return apfs, "apfs", nil
	}
	return nil, "", fmt.Errorf("%w: no HFS+ or APFS volume inside", ErrBadDiskImage)
}
