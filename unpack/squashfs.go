package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

const (
	FormatAppImage = "appimage"
	FormatSquashFS = "squashfs"

	squashMagic           = 0x73717368
	squashSuperBytes      = 96
	squashMetadataBytes   = 8192
	squashMaxBlockBytes   = 1 << 20
	squashMinBlockBytes   = 4096
	squashUncompressedBit = 1 << 24
	squashMetaUncompressd = 0x8000
	squashNoFragment      = 0xffffffff
	squashFragmentBytes   = 16
	squashMaxNameBytes    = 256
	squashMaxLinkBytes    = 4096

	squashGzip = 1
	squashXZ   = 4
	squashZstd = 6

	kindDir        = 1
	kindFile       = 2
	kindSymlink    = 3
	kindExtDir     = 8
	kindExtFile    = 9
	kindExtSymlink = 10

	elfClass32     = 1
	elfClass64     = 2
	elfHeaderBytes = 64
)

var ErrBadImage = errors.New("malformed filesystem image")

type squashImage struct {
	file                           io.ReaderAt
	base, size                     int64
	blockSize                      uint32
	compressor                     uint16
	inodeTable, dirTable, fragment int64
	fragments                      uint32
	root                           uint64
	visited                        map[uint32]bool
}

func (s *squashImage) read(offset int64, length int) ([]byte, error) {
	if offset < 0 || length < 0 || offset+int64(length) > s.size {
		return nil, fmt.Errorf("%w: read outside the image", ErrBadImage)
	}
	data := make([]byte, length)
	if _, err := s.file.ReadAt(data, s.base+offset); err != nil {
		return nil, fmt.Errorf("%w: truncated image", ErrBadImage)
	}
	return data, nil
}

func (s *squashImage) inflate(data []byte, limit int) ([]byte, error) {
	var reader io.Reader
	switch s.compressor {
	case squashGzip:
		inflater, err := zlib.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%w: bad compressed block", ErrBadImage)
		}
		defer func() { _ = inflater.Close() }()
		reader = inflater
	case squashXZ:
		config := xz.ReaderConfig{SingleStream: true}
		inflater, err := config.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%w: bad compressed block", ErrBadImage)
		}
		reader = inflater
	case squashZstd:
		inflater, err := zstd.NewReader(bytes.NewReader(data), zstd.WithDecoderMaxWindow(squashMaxBlockBytes), zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true))
		if err != nil {
			return nil, fmt.Errorf("%w: bad compressed block", ErrBadImage)
		}
		defer inflater.Close()
		reader = inflater
	default:
		return nil, fmt.Errorf("%w: compression method %d is not supported", ErrUnsupported, s.compressor)
	}
	out, err := io.ReadAll(io.LimitReader(reader, int64(limit)+1))
	if err != nil || len(out) > limit {
		return nil, fmt.Errorf("%w: bad compressed block", ErrBadImage)
	}
	return out, nil
}

type metaCursor struct {
	image  *squashImage
	next   int64
	block  []byte
	offset int
}

func (s *squashImage) metadataAt(position int64) ([]byte, int64, error) {
	header, err := s.read(position, 2)
	if err != nil {
		return nil, 0, err
	}
	word := binary.LittleEndian.Uint16(header)
	length := int(word &^ squashMetaUncompressd)
	if length == 0 || length > squashMetadataBytes {
		return nil, 0, fmt.Errorf("%w: bad metadata block", ErrBadImage)
	}
	raw, err := s.read(position+2, length)
	if err != nil {
		return nil, 0, err
	}
	if word&squashMetaUncompressd == 0 {
		if raw, err = s.inflate(raw, squashMetadataBytes); err != nil {
			return nil, 0, err
		}
	}
	return raw, position + 2 + int64(length), nil
}

func (s *squashImage) cursor(table int64, blockStart uint32, offset uint16) (*metaCursor, error) {
	block, next, err := s.metadataAt(table + int64(blockStart))
	if err != nil {
		return nil, err
	}
	if int(offset) > len(block) {
		return nil, fmt.Errorf("%w: reference past a metadata block", ErrBadImage)
	}
	return &metaCursor{image: s, next: next, block: block, offset: int(offset)}, nil
}

func (c *metaCursor) take(length int) ([]byte, error) {
	out := make([]byte, 0, length)
	for len(out) < length {
		if c.offset >= len(c.block) {
			block, next, err := c.image.metadataAt(c.next)
			if err != nil {
				return nil, err
			}
			c.block, c.next, c.offset = block, next, 0
		}
		step := min(length-len(out), len(c.block)-c.offset)
		out = append(out, c.block[c.offset:c.offset+step]...)
		c.offset += step
	}
	return out, nil
}

func (c *metaCursor) u16() (uint16, error) {
	data, err := c.take(2)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(data), nil
}

func (c *metaCursor) u32() (uint32, error) {
	data, err := c.take(4)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(data), nil
}

func (c *metaCursor) u64() (uint64, error) {
	data, err := c.take(8)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint64(data), nil
}

func (c *metaCursor) fields(count int) ([]uint32, error) {
	values := make([]uint32, count)
	for i := range values {
		value, err := c.u32()
		if err != nil {
			return nil, err
		}
		values[i] = value
	}
	return values, nil
}

type squashFile struct {
	image       *squashImage
	start       int64
	size        uint64
	fragment    uint32
	fragOffset  uint32
	blockSizes  []uint32
	blockCursor int
	position    int64
	pending     []byte
	written     uint64
	tailDone    bool
}

func (f *squashFile) nextChunk() ([]byte, error) {
	remaining := f.size - f.written
	if remaining == 0 {
		return nil, io.EOF
	}
	blockSize := uint64(f.image.blockSize)
	if f.blockCursor < len(f.blockSizes) {
		word := f.blockSizes[f.blockCursor]
		f.blockCursor++
		want := int(min(blockSize, remaining))
		stored := int(word &^ squashUncompressedBit)
		if stored == 0 {
			return make([]byte, want), nil
		}
		if stored > squashMaxBlockBytes {
			return nil, fmt.Errorf("%w: oversized data block", ErrBadImage)
		}
		raw, err := f.image.read(f.position, stored)
		if err != nil {
			return nil, err
		}
		f.position += int64(stored)
		if word&squashUncompressedBit == 0 {
			if raw, err = f.image.inflate(raw, int(blockSize)); err != nil {
				return nil, err
			}
		}
		if len(raw) != want {
			return nil, fmt.Errorf("%w: data block has the wrong length", ErrBadImage)
		}
		return raw, nil
	}
	if f.tailDone || f.fragment == squashNoFragment {
		return nil, fmt.Errorf("%w: file is shorter than its inode says", ErrBadImage)
	}
	f.tailDone = true
	block, err := f.image.fragmentBlock(f.fragment)
	if err != nil {
		return nil, err
	}
	end := uint64(f.fragOffset) + remaining
	if remaining > blockSize || end > uint64(len(block)) {
		return nil, fmt.Errorf("%w: fragment reference out of range", ErrBadImage)
	}
	return block[f.fragOffset:end], nil
}

func (f *squashFile) Read(target []byte) (int, error) {
	if len(f.pending) == 0 {
		chunk, err := f.nextChunk()
		if err != nil {
			return 0, err
		}
		f.pending = chunk
		f.written += uint64(len(chunk))
	}
	copied := copy(target, f.pending)
	f.pending = f.pending[copied:]
	return copied, nil
}

func (s *squashImage) fragmentBlock(index uint32) ([]byte, error) {
	if index >= s.fragments {
		return nil, fmt.Errorf("%w: fragment index out of range", ErrBadImage)
	}
	pointer, err := s.read(s.fragment+int64(index/512)*8, 8)
	if err != nil {
		return nil, err
	}
	position := int64(binary.LittleEndian.Uint64(pointer))
	block, _, err := s.metadataAt(position)
	if err != nil {
		return nil, err
	}
	at := int(index%512) * squashFragmentBytes
	if at+squashFragmentBytes > len(block) {
		return nil, fmt.Errorf("%w: fragment table is short", ErrBadImage)
	}
	start := int64(binary.LittleEndian.Uint64(block[at:]))
	word := binary.LittleEndian.Uint32(block[at+8:])
	stored := int(word &^ squashUncompressedBit)
	if stored == 0 || stored > squashMaxBlockBytes {
		return nil, fmt.Errorf("%w: bad fragment block", ErrBadImage)
	}
	raw, err := s.read(start, stored)
	if err != nil {
		return nil, err
	}
	if word&squashUncompressedBit == 0 {
		return s.inflate(raw, int(s.blockSize))
	}
	return raw, nil
}

func (s *squashImage) fileInode(c *metaCursor, extended bool) (*squashFile, error) {
	file := &squashFile{image: s}
	if extended {
		start, err := c.u64()
		if err != nil {
			return nil, err
		}
		size, err := c.u64()
		if err != nil {
			return nil, err
		}
		if _, err := c.take(12); err != nil {
			return nil, err
		}
		rest, err := c.fields(3)
		if err != nil {
			return nil, err
		}
		file.start, file.size, file.fragment, file.fragOffset = int64(start), size, rest[0], rest[1]
	} else {
		rest, err := c.fields(4)
		if err != nil {
			return nil, err
		}
		file.start, file.fragment, file.fragOffset, file.size = int64(rest[0]), rest[1], rest[2], uint64(rest[3])
	}
	blocks := file.size / uint64(s.blockSize)
	if file.fragment == squashNoFragment && file.size%uint64(s.blockSize) != 0 {
		blocks++
	}
	if blocks > uint64(s.size)/4+1 {
		return nil, fmt.Errorf("%w: file claims more blocks than the image holds", ErrBadImage)
	}
	sizes, err := c.fields(int(blocks))
	if err != nil {
		return nil, err
	}
	file.blockSizes, file.position = sizes, file.start
	return file, nil
}

func (s *squashImage) listing(c *metaCursor, extended bool) (blockStart uint32, offset uint16, length uint32, err error) {
	if extended {
		head, err := c.fields(4)
		if err != nil {
			return 0, 0, 0, err
		}
		if _, err := c.u16(); err != nil {
			return 0, 0, 0, err
		}
		offset, err := c.u16()
		if err != nil {
			return 0, 0, 0, err
		}
		return head[2], offset, head[1], nil
	}
	head, err := c.fields(2)
	if err != nil {
		return 0, 0, 0, err
	}
	size, err := c.u16()
	if err != nil {
		return 0, 0, 0, err
	}
	offset, err = c.u16()
	if err != nil {
		return 0, 0, 0, err
	}
	return head[0], offset, uint32(size), nil
}

func (s *squashImage) walkDirectory(e *extractor, parent string, blockStart uint32, offset uint16, length uint32) error {
	if length < 3 {
		return fmt.Errorf("%w: bad directory size", ErrBadImage)
	}
	c, err := s.cursor(s.dirTable, blockStart, offset)
	if err != nil {
		return err
	}
	remaining := int64(length) - 3
	for remaining > 0 {
		head, err := c.fields(3)
		if err != nil {
			return err
		}
		remaining -= 12
		for entries := int64(head[0]) + 1; entries > 0; entries-- {
			entryOffset, err := c.u16()
			if err != nil {
				return err
			}
			if _, err := c.take(4); err != nil {
				return err
			}
			nameSize, err := c.u16()
			if err != nil {
				return err
			}
			if int(nameSize)+1 > squashMaxNameBytes {
				return fmt.Errorf("%w: bad entry name length", ErrBadImage)
			}
			name, err := c.take(int(nameSize) + 1)
			if err != nil {
				return err
			}
			remaining -= 8 + int64(nameSize) + 1
			if remaining < 0 {
				return fmt.Errorf("%w: directory listing overruns its size", ErrBadImage)
			}
			if bytes.ContainsAny(name, "/\x00") || string(name) == "." || string(name) == ".." {
				return fmt.Errorf("%w: %q", ErrUnsafePath, name)
			}
			if err := s.walkInode(e, path.Join(parent, string(name)), head[1], entryOffset); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *squashImage) walkInode(e *extractor, name string, blockStart uint32, offset uint16) error {
	c, err := s.cursor(s.inodeTable, blockStart, offset)
	if err != nil {
		return err
	}
	kind, err := c.u16()
	if err != nil {
		return err
	}
	if _, err := c.take(10); err != nil {
		return err
	}
	number, err := c.u32()
	if err != nil {
		return err
	}
	switch kind {
	case kindDir, kindExtDir:
		if s.visited[number] {
			return fmt.Errorf("%w: directory appears twice", ErrBadImage)
		}
		s.visited[number] = true
		listingStart, listingOffset, length, err := s.listing(c, kind == kindExtDir)
		if err != nil {
			return err
		}
		if name != "" {
			if err := e.directory(name); err != nil {
				return err
			}
		}
		return s.walkDirectory(e, name, listingStart, listingOffset, length)
	case kindFile, kindExtFile:
		file, err := s.fileInode(c, kind == kindExtFile)
		if err != nil {
			return err
		}
		return e.file(name, file)
	case kindSymlink, kindExtSymlink:
		head, err := c.fields(2)
		if err != nil {
			return err
		}
		if head[1] == 0 || head[1] > squashMaxLinkBytes {
			return fmt.Errorf("%w: bad link target length", ErrBadImage)
		}
		target, err := c.take(int(head[1]))
		if err != nil {
			return err
		}
		return e.link(name, string(target), false)
	}
	return fmt.Errorf("%w: %q", ErrUnsafeType, name)
}

func (e *extractor) squashFS(file io.ReaderAt, base, available int64) error {
	super := make([]byte, squashSuperBytes)
	if available < squashSuperBytes {
		return fmt.Errorf("%w: no filesystem image", ErrBadImage)
	}
	if _, err := file.ReadAt(super, base); err != nil || binary.LittleEndian.Uint32(super) != squashMagic {
		return fmt.Errorf("%w: no filesystem image", ErrBadImage)
	}
	image := &squashImage{
		file: file, base: base, blockSize: binary.LittleEndian.Uint32(super[12:]), fragments: binary.LittleEndian.Uint32(super[16:]),
		compressor: binary.LittleEndian.Uint16(super[20:]), root: binary.LittleEndian.Uint64(super[32:]),
		size: int64(binary.LittleEndian.Uint64(super[40:])), inodeTable: int64(binary.LittleEndian.Uint64(super[64:])),
		dirTable: int64(binary.LittleEndian.Uint64(super[72:])), fragment: int64(binary.LittleEndian.Uint64(super[80:])),
		visited: map[uint32]bool{},
	}
	major := binary.LittleEndian.Uint16(super[28:])
	switch {
	case major != 4:
		return fmt.Errorf("%w: filesystem image version %d", ErrUnsupported, major)
	case image.size < squashSuperBytes || image.size > available:
		return fmt.Errorf("%w: image size does not fit the file", ErrBadImage)
	case image.blockSize < squashMinBlockBytes || image.blockSize > squashMaxBlockBytes || image.blockSize&(image.blockSize-1) != 0:
		return fmt.Errorf("%w: bad block size", ErrBadImage)
	case image.inodeTable <= 0 || image.dirTable <= 0 || image.inodeTable >= image.size || image.dirTable >= image.size:
		return fmt.Errorf("%w: table outside the image", ErrBadImage)
	}
	return image.walkInode(e, "", uint32(image.root>>16), uint16(image.root))
}

func elfEnd(file io.ReaderAt) (int64, error) {
	header := make([]byte, elfHeaderBytes)
	if _, err := file.ReadAt(header, 0); err != nil {
		return 0, fmt.Errorf("%w: truncated program header", ErrBadImage)
	}
	var order binary.ByteOrder = binary.LittleEndian
	if header[5] == 2 {
		order = binary.BigEndian
	}
	switch header[4] {
	case elfClass64:
		return int64(order.Uint64(header[0x28:])) + int64(order.Uint16(header[0x3a:]))*int64(order.Uint16(header[0x3c:])), nil
	case elfClass32:
		return int64(order.Uint32(header[0x20:])) + int64(order.Uint16(header[0x2e:]))*int64(order.Uint16(header[0x30:])), nil
	}
	return 0, fmt.Errorf("%w: unknown program class", ErrBadImage)
}

func (e *extractor) appImage(file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	end, err := elfEnd(file)
	if err != nil {
		return err
	}
	if end <= 0 || end >= info.Size() {
		return fmt.Errorf("%w: nothing follows the launcher program", ErrBadImage)
	}
	e.manifest.Layers = append(e.manifest.Layers, FormatSquashFS)
	return e.squashFS(file, end, info.Size()-end)
}
