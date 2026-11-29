package main

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	cabMagic          = "MSCF"
	cabHeaderBytes    = 36
	cabFolderBytes    = 8
	cabFileBytes      = 16
	cabBlockBytes     = 8
	cabHasPrevious    = 1
	cabHasNext        = 2
	cabHasReserve     = 4
	cabStored         = 0
	cabMSZIP          = 1
	cabLZX            = 3
	cabMaxNameBytes   = 256
	cabMaxPackedBytes = lzxFrameBytes + 6144
	cabSpansCabinets  = 0xfffd
	cabMaxFolders     = 4096
)

var ErrBadCabinet = errors.New("malformed cabinet")

type cabFolder struct {
	start  int64
	blocks int
	kind   uint16
}

type cabMember struct {
	name   string
	size   int64
	offset int64
	folder int
}

type cabinet struct {
	source  io.ReaderAt
	size    int64
	reserve int
	folders []cabFolder
	files   []cabMember
}

func openCabinet(source io.ReaderAt, size int64) (*cabinet, error) {
	head := make([]byte, cabHeaderBytes+4)
	if size < int64(len(head)) {
		return nil, fmt.Errorf("%w: too short", ErrBadCabinet)
	}
	if _, err := source.ReadAt(head, 0); err != nil || string(head[:4]) != cabMagic {
		return nil, errors.Join(ErrBadCabinet, err)
	}
	c := &cabinet{source: source, size: size}
	fileTable := int64(binary.LittleEndian.Uint32(head[16:]))
	folderCount := int(binary.LittleEndian.Uint16(head[26:]))
	fileCount := int(binary.LittleEndian.Uint16(head[28:]))
	flags := binary.LittleEndian.Uint16(head[30:])
	if flags&(cabHasPrevious|cabHasNext) != 0 {
		return nil, fmt.Errorf("%w: a cabinet that is one part of a set", ErrUnsupported)
	}
	at := int64(cabHeaderBytes)
	folderReserve := 0
	if flags&cabHasReserve != 0 {
		at += 4 + int64(binary.LittleEndian.Uint16(head[36:]))
		folderReserve, c.reserve = int(head[38]), int(head[39])
	}
	if fileCount == 0 {
		return c, nil
	}
	if folderCount > cabMaxFolders || at+int64(folderCount*(cabFolderBytes+folderReserve)) > size {
		return nil, fmt.Errorf("%w: %d folders", ErrBadCabinet, folderCount)
	}
	folders := make([]byte, folderCount*(cabFolderBytes+folderReserve))
	if at+int64(len(folders)) > size || fileTable < at || fileTable > size {
		return nil, fmt.Errorf("%w: the folder or file table lies outside the cabinet", ErrBadCabinet)
	}
	if _, err := source.ReadAt(folders, at); err != nil {
		return nil, errors.Join(ErrBadCabinet, err)
	}
	for i := range folderCount {
		raw := folders[i*(cabFolderBytes+folderReserve):]
		c.folders = append(c.folders, cabFolder{start: int64(binary.LittleEndian.Uint32(raw)), blocks: int(binary.LittleEndian.Uint16(raw[4:])), kind: binary.LittleEndian.Uint16(raw[6:])})
	}
	table := make([]byte, min(size-fileTable, int64(fileCount)*(cabFileBytes+cabMaxNameBytes+1)))
	if _, err := source.ReadAt(table, fileTable); err != nil {
		return nil, errors.Join(ErrBadCabinet, err)
	}
	for range fileCount {
		if len(table) < cabFileBytes+1 {
			return nil, fmt.Errorf("%w: the file table is cut short", ErrBadCabinet)
		}
		end := bytes.IndexByte(table[cabFileBytes:min(len(table), cabFileBytes+cabMaxNameBytes+1)], 0)
		if end < 0 {
			return nil, fmt.Errorf("%w: a file name that never ends", ErrBadCabinet)
		}
		member := cabMember{size: int64(binary.LittleEndian.Uint32(table)), offset: int64(binary.LittleEndian.Uint32(table[4:])), folder: int(binary.LittleEndian.Uint16(table[8:])), name: string(table[cabFileBytes : cabFileBytes+end])}
		if !utf8.ValidString(member.name) || strings.ContainsFunc(member.name, unicode.IsControl) {
			return nil, fmt.Errorf("%w: a file name that is not text", ErrBadCabinet)
		}
		if member.folder >= cabSpansCabinets {
			return nil, fmt.Errorf("%w: a file that continues in another cabinet", ErrUnsupported)
		}
		if member.folder >= len(c.folders) {
			return nil, fmt.Errorf("%w: %q is in folder %d of %d", ErrBadCabinet, member.name, member.folder, len(c.folders))
		}
		c.files = append(c.files, member)
		table = table[cabFileBytes+end+1:]
	}
	return c, nil
}

type cabStream struct {
	cabinet  *cabinet
	kind     uint16
	next     int64
	left     int
	lzx      *lzxDecoder
	previous []byte
	pending  []byte
}

func (c *cabinet) open(folder int) (*cabStream, error) {
	f := c.folders[folder]
	stream := &cabStream{cabinet: c, kind: f.kind & 0xf, next: f.start, left: f.blocks}
	switch stream.kind {
	case cabStored, cabMSZIP:
	case cabLZX:
		decoder, err := newLZX(int(f.kind >> 8 & 0x1f))
		if err != nil {
			return nil, errors.Join(ErrBadCabinet, err)
		}
		stream.lzx = decoder
	default:
		return nil, fmt.Errorf("%w: cabinet compression type %d", ErrUnsupported, stream.kind)
	}
	return stream, nil
}

func (s *cabStream) block() error {
	if s.left == 0 {
		return io.EOF
	}
	s.left--
	head := make([]byte, cabBlockBytes+s.cabinet.reserve)
	if s.next < 0 || s.next+int64(len(head)) > s.cabinet.size {
		return fmt.Errorf("%w: a data block outside the cabinet", ErrBadCabinet)
	}
	if _, err := s.cabinet.source.ReadAt(head, s.next); err != nil {
		return errors.Join(ErrBadCabinet, err)
	}
	stored, plain := int(binary.LittleEndian.Uint16(head[4:])), int(binary.LittleEndian.Uint16(head[6:]))
	s.next += int64(len(head))
	if plain == 0 || plain > lzxFrameBytes || (plain != lzxFrameBytes && s.left > 0) || stored > cabMaxPackedBytes || s.next+int64(stored) > s.cabinet.size {
		return fmt.Errorf("%w: a data block of %d bytes holding %d", ErrBadCabinet, stored, plain)
	}
	packed := make([]byte, stored)
	if _, err := s.cabinet.source.ReadAt(packed, s.next); err != nil {
		return errors.Join(ErrBadCabinet, err)
	}
	s.next += int64(stored)
	var out []byte
	var err error
	switch s.kind {
	case cabStored:
		out = packed
	case cabMSZIP:
		if len(packed) < 2 || string(packed[:2]) != "CK" {
			return fmt.Errorf("%w: a compressed block without its signature", ErrBadCabinet)
		}
		out, err = io.ReadAll(io.LimitReader(flate.NewReaderDict(bytes.NewReader(packed[2:]), s.previous), int64(plain)+1))
		s.previous = out
	case cabLZX:
		out, err = s.lzx.frame(packed, plain)
	}
	if err != nil || len(out) != plain {
		return errors.Join(fmt.Errorf("%w: a data block unpacks to %d bytes where it states %d", ErrBadCabinet, len(out), plain), err)
	}
	s.pending = out
	return nil
}

func (s *cabStream) Read(target []byte) (int, error) {
	for len(s.pending) == 0 {
		if err := s.block(); err != nil {
			return 0, err
		}
	}
	count := copy(target, s.pending)
	s.pending = s.pending[count:]
	return count, nil
}
