package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"unicode/utf16"
)

const (
	cfbHeaderBytes   = 512
	cfbEntryBytes    = 128
	cfbMiniShift     = 6
	cfbEndOfChain    = 0xfffffffe
	cfbHeaderSlots   = 109
	cfbMaxEntries    = 1 << 16
	cfbStreamEntry   = 2
	cfbRootEntry     = 5
	cfbMaxNameBytes  = 64
	cfbDefaultCutoff = 4096
)

var (
	cfbMagic       = []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1}
	ErrBadCompound = errors.New("malformed compound document")
)

type cfbEntry struct {
	name  []uint16
	kind  uint8
	start uint32
	size  int64
}

type cfbFile struct {
	source  io.ReaderAt
	shift   uint
	sectors int64
	cutoff  int64
	table   []uint32
	small   []uint32
	root    []uint32
	rootLen int64
	entries []cfbEntry
}

func (c *cfbFile) sector(index uint32) ([]byte, error) {
	if int64(index) >= c.sectors {
		return nil, fmt.Errorf("%w: sector %d of %d", ErrBadCompound, index, c.sectors)
	}
	block := make([]byte, 1<<c.shift)
	if _, err := c.source.ReadAt(block, (int64(index)+1)<<c.shift); err != nil {
		return nil, errors.Join(ErrBadCompound, err)
	}
	return block, nil
}

func follow(table []uint32, start uint32, most int64) ([]uint32, error) {
	chain := []uint32{}
	for at := start; at != cfbEndOfChain; at = table[at] {
		if int64(at) >= int64(len(table)) || int64(len(chain)) >= most {
			return nil, fmt.Errorf("%w: a sector chain leaves the table or never ends", ErrBadCompound)
		}
		chain = append(chain, at)
	}
	return chain, nil
}

func (c *cfbFile) words(chain []uint32) ([]uint32, error) {
	out := make([]uint32, 0, len(chain)<<(c.shift-2))
	for _, index := range chain {
		block, err := c.sector(index)
		if err != nil {
			return nil, err
		}
		for at := 0; at < len(block); at += 4 {
			out = append(out, binary.LittleEndian.Uint32(block[at:]))
		}
	}
	return out, nil
}

func (c *cfbFile) allocation(header []byte) error {
	count := int64(binary.LittleEndian.Uint32(header[44:]))
	if count > c.sectors>>(c.shift-2)+1 {
		return fmt.Errorf("%w: %d allocation sectors in a file of %d", ErrBadCompound, count, c.sectors)
	}
	listed := make([]uint32, 0, count)
	for slot := 0; slot < cfbHeaderSlots && int64(len(listed)) < count; slot++ {
		listed = append(listed, binary.LittleEndian.Uint32(header[76+4*slot:]))
	}
	next := binary.LittleEndian.Uint32(header[68:])
	for hops := int64(0); int64(len(listed)) < count; hops++ {
		if hops > c.sectors {
			return fmt.Errorf("%w: the allocation index never ends", ErrBadCompound)
		}
		block, err := c.sector(next)
		if err != nil {
			return err
		}
		last := len(block) - 4
		for at := 0; at < last && int64(len(listed)) < count; at += 4 {
			listed = append(listed, binary.LittleEndian.Uint32(block[at:]))
		}
		next = binary.LittleEndian.Uint32(block[last:])
	}
	table, err := c.words(listed)
	c.table = table
	return err
}

func openCFB(source io.ReaderAt, size int64) (*cfbFile, error) {
	header := make([]byte, cfbHeaderBytes)
	if _, err := source.ReadAt(header, 0); err != nil || string(header[:8]) != string(cfbMagic) {
		return nil, errors.Join(ErrBadCompound, err)
	}
	shift := uint(binary.LittleEndian.Uint16(header[30:]))
	if (shift != 9 && shift != 12) || binary.LittleEndian.Uint16(header[32:]) != cfbMiniShift {
		return nil, fmt.Errorf("%w: sector size 2^%d", ErrBadCompound, shift)
	}
	c := &cfbFile{source: source, shift: shift, sectors: size>>shift - 1, cutoff: int64(binary.LittleEndian.Uint32(header[56:]))}
	if c.sectors < 1 || c.cutoff != cfbDefaultCutoff {
		return nil, fmt.Errorf("%w: no room for a directory", ErrBadCompound)
	}
	if err := c.allocation(header); err != nil {
		return nil, err
	}
	directory, err := follow(c.table, binary.LittleEndian.Uint32(header[48:]), c.sectors)
	if err != nil {
		return nil, err
	}
	for _, index := range directory {
		block, err := c.sector(index)
		if err != nil {
			return nil, err
		}
		for at := 0; at+cfbEntryBytes <= len(block); at += cfbEntryBytes {
			raw := block[at : at+cfbEntryBytes]
			if raw[66] == 0 {
				c.entries = append(c.entries, cfbEntry{})
				continue
			}
			length := int(binary.LittleEndian.Uint16(raw[64:]))
			if length > cfbMaxNameBytes || length%2 != 0 {
				return nil, fmt.Errorf("%w: a directory entry with a %d-byte name", ErrBadCompound, length)
			}
			entry := cfbEntry{kind: raw[66], start: binary.LittleEndian.Uint32(raw[116:]), size: int64(binary.LittleEndian.Uint64(raw[120:]))}
			if shift == 9 {
				entry.size &= 0xffffffff
			}
			for unit := 0; unit+2 < length; unit += 2 {
				entry.name = append(entry.name, binary.LittleEndian.Uint16(raw[unit:]))
			}
			if entry.size < 0 || entry.size > size {
				return nil, fmt.Errorf("%w: a stream larger than the file", ErrBadCompound)
			}
			c.entries = append(c.entries, entry)
			if len(c.entries) > cfbMaxEntries {
				return nil, fmt.Errorf("%w: more than %d directory entries", ErrBadCompound, cfbMaxEntries)
			}
		}
	}
	if len(c.entries) == 0 || c.entries[0].kind != cfbRootEntry {
		return nil, fmt.Errorf("%w: no root entry", ErrBadCompound)
	}
	smallChain, err := follow(c.table, binary.LittleEndian.Uint32(header[60:]), c.sectors)
	if err != nil {
		return nil, err
	}
	if c.small, err = c.words(smallChain); err != nil {
		return nil, err
	}
	c.rootLen = c.entries[0].size
	if c.rootLen > 0 {
		if c.root, err = follow(c.table, c.entries[0].start, c.sectors); err != nil {
			return nil, err
		}
	}
	return c, nil
}

func (e cfbEntry) text() string {
	return string(utf16.Decode(e.name))
}

type cfbReader struct {
	file   *cfbFile
	chain  []uint32
	small  bool
	at     int64
	length int64
}

func (c *cfbFile) open(entry cfbEntry) (*cfbReader, error) {
	reader := &cfbReader{file: c, length: entry.size, small: entry.size < c.cutoff}
	if entry.kind != cfbStreamEntry {
		return nil, fmt.Errorf("%w: %q is not a stream", ErrBadCompound, entry.text())
	}
	if entry.size == 0 {
		return reader, nil
	}
	table, unit := c.table, int64(1)<<c.shift
	if reader.small {
		table, unit = c.small, 1<<cfbMiniShift
	}
	chain, err := follow(table, entry.start, (entry.size+unit-1)/unit+1)
	if err != nil {
		return nil, err
	}
	if int64(len(chain))*unit < entry.size || (reader.small && entry.size > c.rootLen) {
		return nil, fmt.Errorf("%w: %q is longer than its sector chain", ErrBadCompound, entry.text())
	}
	reader.chain = chain
	return reader, nil
}

func (r *cfbReader) Read(target []byte) (int, error) {
	count, err := r.ReadAt(target, r.at)
	r.at += int64(count)
	if count > 0 {
		return count, nil
	}
	return 0, err
}

func (r *cfbReader) ReadAt(target []byte, offset int64) (int, error) {
	done := 0
	for done < len(target) {
		count, err := r.piece(target[done:], offset+int64(done))
		done += count
		if err != nil {
			return done, err
		}
	}
	return done, nil
}

func (r *cfbReader) piece(target []byte, offset int64) (int, error) {
	if offset < 0 || offset >= r.length {
		return 0, io.EOF
	}
	c := r.file
	unit := int64(1) << c.shift
	if r.small {
		unit = 1 << cfbMiniShift
	}
	inside := offset % unit
	count := min(int64(len(target)), unit-inside, r.length-offset)
	place := (int64(r.chain[offset/unit])+1)<<c.shift + inside
	if r.small {
		within := int64(r.chain[offset/unit])<<cfbMiniShift + inside
		if within+count > int64(len(c.root))<<c.shift {
			return 0, fmt.Errorf("%w: a small stream lies outside the root stream", ErrBadCompound)
		}
		place = (int64(c.root[within>>c.shift])+1)<<c.shift + within&(int64(1)<<c.shift-1)
	} else if int64(r.chain[offset/unit]) >= c.sectors {
		return 0, fmt.Errorf("%w: a stream lies outside the file", ErrBadCompound)
	}
	if _, err := c.source.ReadAt(target[:count], place); err != nil {
		return 0, errors.Join(ErrBadCompound, err)
	}
	return int(count), nil
}

func (c *cfbFile) bytesOf(entry cfbEntry, most int64) ([]byte, error) {
	if entry.size > most {
		return nil, fmt.Errorf("%w: %q holds %d bytes, more than the %d this reader keeps in memory", ErrBadCompound, entry.text(), entry.size, most)
	}
	reader, err := c.open(entry)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(reader)
}
