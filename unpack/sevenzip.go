package main

import (
	"bytes"
	"compress/bzip2"
	"compress/flate"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"unicode/utf16"

	"github.com/ulikunitz/xz/lzma"
)

const (
	FormatSevenZip      = "7z"
	sevenZipMagic       = "7z\xbc\xaf\x27\x1c"
	sevenZipHeadBytes   = 32
	sevenZipMaxHeader   = 16 << 20
	sevenZipMaxCoders   = 4
	sevenZipMaxProps    = 32
	sevenZipMaxNameUnit = 1024

	sevenZipEnd           = 0x00
	sevenZipHeader        = 0x01
	sevenZipArchiveProps  = 0x02
	sevenZipMainStreams   = 0x04
	sevenZipFiles         = 0x05
	sevenZipPackInfo      = 0x06
	sevenZipUnpackInfo    = 0x07
	sevenZipSubStreams    = 0x08
	sevenZipSizes         = 0x09
	sevenZipChecksums     = 0x0a
	sevenZipFolderList    = 0x0b
	sevenZipUnpackSizes   = 0x0c
	sevenZipStreamCounts  = 0x0d
	sevenZipEmptyStream   = 0x0e
	sevenZipEmptyFile     = 0x0f
	sevenZipNames         = 0x11
	sevenZipAttributes    = 0x15
	sevenZipEncodedHeader = 0x17
	sevenZipPadding       = 0x19

	sevenZipCopy      = "00"
	sevenZipLZMA2     = "21"
	sevenZipLZMA      = "030101"
	sevenZipX86       = "03030103"
	sevenZipARM64     = "0a"
	sevenZipDeflate   = "040108"
	sevenZipBZip2     = "040202"
	sevenZipAES       = "06f10701"
	sevenZipDirectory = 0x10
)

var ErrBadSevenZip = errors.New("malformed 7z archive")

type sevenZipCursor struct {
	data []byte
	at   int
	err  error
}

func (c *sevenZipCursor) fail(format string, args ...any) {
	if c.err == nil {
		c.err = fmt.Errorf("%w: "+format, append([]any{ErrBadSevenZip}, args...)...)
	}
}

func (c *sevenZipCursor) part(seen map[byte]bool) byte {
	kind := c.byte()
	if seen[kind] && kind != sevenZipEnd && kind != sevenZipPadding {
		c.fail("part %#x appears twice", kind)
	}
	seen[kind] = true
	return kind
}

func (c *sevenZipCursor) take(count uint64) []byte {
	if c.err != nil || count > uint64(len(c.data)-c.at) {
		c.fail("the header ends early")
		return nil
	}
	out := c.data[c.at : c.at+int(count)]
	c.at += int(count)
	return out
}

func (c *sevenZipCursor) byte() byte {
	if raw := c.take(1); raw != nil {
		return raw[0]
	}
	return 0
}

func (c *sevenZipCursor) number() uint64 {
	first := c.byte()
	value := uint64(0)
	for i, mask := uint(0), byte(0x80); i < 8; i, mask = i+1, mask>>1 {
		if first&mask == 0 {
			return value | uint64(first&(mask-1))<<(8*i)
		}
		value |= uint64(c.byte()) << (8 * i)
	}
	return value
}

func (c *sevenZipCursor) count(most int) int {
	value := c.number()
	if value > uint64(most) {
		c.fail("a count of %d where at most %d fit", value, most)
		return 0
	}
	return int(value)
}

func (c *sevenZipCursor) flags(count int) []bool {
	raw := c.take(uint64(count+7) / 8)
	out := make([]bool, count)
	for i := range out {
		out[i] = raw != nil && raw[i/8]&(0x80>>(i%8)) != 0
	}
	return out
}

func (c *sevenZipCursor) checksums(count int) []bool {
	defined := make([]bool, count)
	if c.byte() == 0 {
		defined = c.flags(count)
	} else {
		for i := range defined {
			defined[i] = true
		}
	}
	for _, present := range defined {
		if present {
			c.take(4)
		}
	}
	return defined
}

type sevenZipCoder struct {
	id         string
	properties []byte
}

type sevenZipFolder struct {
	coders   []sevenZipCoder
	order    []int
	sizes    []uint64
	checked  bool
	contents []uint64
}

func (f sevenZipFolder) unpacked() uint64 {
	if len(f.order) == 0 || len(f.sizes) != len(f.coders) {
		return 0
	}
	return f.sizes[f.order[len(f.order)-1]]
}

func (c *sevenZipCursor) folder() sevenZipFolder {
	var folder sevenZipFolder
	count := c.count(sevenZipMaxCoders)
	for range count {
		flag := c.byte()
		coder := sevenZipCoder{id: hex.EncodeToString(c.take(uint64(flag & 0x0f)))}
		if flag&0x10 != 0 {
			inputs, outputs := c.number(), c.number()
			if (inputs != 1 || outputs != 1) && c.err == nil {
				c.err = fmt.Errorf("%w: a 7z coder with %d inputs (method %s)", ErrUnsupported, inputs, coder.id)
			}
		}
		if flag&0x20 != 0 {
			coder.properties = c.take(uint64(c.count(sevenZipMaxProps)))
		}
		folder.coders = append(folder.coders, coder)
	}
	feeds := map[int]int{}
	bound := map[int]bool{}
	for i := 1; i < count; i++ {
		input, output := c.count(count-1), c.count(count-1)
		feeds[input] = output
		bound[output] = true
	}
	last := -1
	for i := range count {
		if !bound[i] {
			last = i
		}
	}
	used := map[int]bool{}
	for at, steps := last, 0; steps < count && at >= 0 && !used[at]; steps++ {
		used[at] = true
		folder.order = append([]int{at}, folder.order...)
		next, ok := feeds[at]
		if !ok {
			break
		}
		at = next
	}
	if len(folder.order) != count || count == 0 {
		c.fail("coders that do not form one chain")
	}
	return folder
}

type sevenZipStreams struct {
	start   uint64
	packed  []uint64
	folders []sevenZipFolder
}

func (c *sevenZipCursor) packInfo(streams *sevenZipStreams, most int) {
	streams.start = c.number()
	count := c.count(most)
	seen := map[byte]bool{}
	for c.err == nil {
		switch c.part(seen) {
		case sevenZipEnd:
			return
		case sevenZipSizes:
			for range count {
				streams.packed = append(streams.packed, c.number())
			}
		case sevenZipChecksums:
			c.checksums(count)
		default:
			c.fail("an unknown part in the pack information")
		}
	}
}

func (c *sevenZipCursor) unpackInfo(streams *sevenZipStreams, most int) {
	if c.byte() != sevenZipFolderList {
		c.fail("no folder list")
	}
	count := c.count(most)
	if c.byte() != 0 {
		c.fail("folders kept outside the header")
	}
	for i := 0; i < count && c.err == nil; i++ {
		streams.folders = append(streams.folders, c.folder())
	}
	seen := map[byte]bool{}
	for c.err == nil {
		switch c.part(seen) {
		case sevenZipEnd:
			return
		case sevenZipUnpackSizes:
			for i := range streams.folders {
				for range streams.folders[i].coders {
					streams.folders[i].sizes = append(streams.folders[i].sizes, c.number())
				}
			}
		case sevenZipChecksums:
			for i, checked := range c.checksums(len(streams.folders)) {
				streams.folders[i].checked = checked
			}
		default:
			c.fail("an unknown part in the unpack information")
		}
	}
}

func (c *sevenZipCursor) subStreams(streams *sevenZipStreams, most int) {
	counts := make([]int, len(streams.folders))
	for i := range counts {
		counts[i] = 1
	}
	sized := false
	finish := func() {
		if sized {
			return
		}
		sized = true
		for i, folder := range streams.folders {
			if counts[i] == 1 {
				streams.folders[i].contents = []uint64{folder.unpacked()}
			}
		}
	}
	seen := map[byte]bool{}
	for c.err == nil {
		switch c.part(seen) {
		case sevenZipEnd:
			finish()
			return
		case sevenZipStreamCounts:
			total := 0
			for i := range counts {
				counts[i] = c.count(most)
				if total += counts[i]; total > most {
					c.fail("more files than the limit allows")
				}
			}
		case sevenZipSizes:
			sized = true
			for i, folder := range streams.folders {
				left := folder.unpacked()
				for item := 0; item < counts[i]; item++ {
					size := left
					if item < counts[i]-1 {
						size = c.number()
					}
					if size > left {
						c.fail("files larger than the folder that holds them")
						return
					}
					left -= size
					streams.folders[i].contents = append(streams.folders[i].contents, size)
				}
			}
		case sevenZipChecksums:
			finish()
			unchecked := 0
			for i, folder := range streams.folders {
				if counts[i] != 1 || !folder.checked {
					unchecked += counts[i]
				}
			}
			c.checksums(unchecked)
		default:
			c.fail("an unknown part in the file sizes")
		}
	}
}

func (c *sevenZipCursor) streams(most int) sevenZipStreams {
	var streams sevenZipStreams
	described := false
	seen := map[byte]bool{}
	for c.err == nil {
		switch c.part(seen) {
		case sevenZipEnd:
			if !described {
				for i, folder := range streams.folders {
					streams.folders[i].contents = []uint64{folder.unpacked()}
				}
			}
			for _, folder := range streams.folders {
				if len(folder.sizes) != len(folder.coders) {
					c.fail("a folder without its sizes")
				}
			}
			if len(streams.packed) != len(streams.folders) {
				c.fail("%d packed streams for %d folders", len(streams.packed), len(streams.folders))
			}
			return streams
		case sevenZipPackInfo:
			c.packInfo(&streams, most)
		case sevenZipUnpackInfo:
			c.unpackInfo(&streams, most)
		case sevenZipSubStreams:
			described = true
			c.subStreams(&streams, most)
		default:
			c.fail("an unknown part in the stream information")
		}
	}
	return streams
}

type sevenZipEntry struct {
	name   string
	stream bool
	folder bool
}

func (c *sevenZipCursor) files(most int) []sevenZipEntry {
	stated := c.number()
	if c.err == nil && stated > uint64(most) {
		c.err = fmt.Errorf("%w: more than %d", ErrTooManyFiles, most)
		return nil
	}
	count := int(stated)
	seen := map[byte]bool{}
	entries := make([]sevenZipEntry, count)
	for i := range entries {
		entries[i].stream = true
	}
	empty := 0
	for c.err == nil {
		kind := c.part(seen)
		if kind == sevenZipEnd {
			break
		}
		part := &sevenZipCursor{data: c.take(c.number())}
		switch kind {
		case sevenZipEmptyStream:
			for i, without := range part.flags(count) {
				entries[i].stream = !without
				entries[i].folder = without
				if without {
					empty++
				}
			}
		case sevenZipEmptyFile:
			marked := part.flags(empty)
			at := 0
			for i := range entries {
				if !entries[i].stream {
					entries[i].folder = !marked[at]
					at++
				}
			}
		case sevenZipNames:
			if part.byte() != 0 {
				part.fail("names kept outside the header")
			}
			for i := range entries {
				units := []uint16{}
				for part.err == nil {
					unit := uint16(part.byte()) | uint16(part.byte())<<8
					if unit == 0 {
						break
					}
					if units = append(units, unit); len(units) > sevenZipMaxNameUnit {
						part.fail("a name that never ends")
					}
				}
				entries[i].name = strings.ReplaceAll(string(utf16.Decode(units)), "\\", "/")
			}
		case sevenZipAttributes:
			defined := part.checksumFlags(count)
			if part.byte() != 0 {
				part.fail("attributes kept outside the header")
			}
			for i, present := range defined {
				if !present {
					continue
				}
				low := part.byte()
				part.take(3)
				if low&sevenZipDirectory != 0 && !entries[i].stream {
					entries[i].folder = true
				}
			}
		}
		if part.err != nil && c.err == nil {
			c.err = part.err
		}
	}
	return entries
}

func (c *sevenZipCursor) checksumFlags(count int) []bool {
	if c.byte() == 0 {
		return c.flags(count)
	}
	defined := make([]bool, count)
	for i := range defined {
		defined[i] = true
	}
	return defined
}

func sevenZipDecoder(coder sevenZipCoder, packed io.Reader, unpacked uint64) (io.Reader, error) {
	switch coder.id {
	case sevenZipCopy:
		return packed, nil
	case sevenZipLZMA2:
		if len(coder.properties) != 1 || coder.properties[0] > 40 {
			return nil, fmt.Errorf("%w: lzma2 properties", ErrBadSevenZip)
		}
		code := uint64(coder.properties[0])
		dictionary := (2 | code&1) << (code/2 + 11)
		if dictionary > xzMaxDictionary {
			return nil, fmt.Errorf("%w: %d bytes, limit %d", ErrDictionaryTooLarge, dictionary, xzMaxDictionary)
		}
		dictionary = max(min(dictionary, unpacked), lzma.MinDictCap)
		reader, err := lzma.Reader2Config{DictCap: int(dictionary)}.NewReader2(packed)
		return reader, errors.Join(err)
	case sevenZipLZMA:
		if len(coder.properties) != 5 {
			return nil, fmt.Errorf("%w: lzma properties", ErrBadSevenZip)
		}
		if dictionary := binary.LittleEndian.Uint32(coder.properties[1:]); dictionary > xzMaxDictionary {
			return nil, fmt.Errorf("%w: %d bytes, limit %d", ErrDictionaryTooLarge, dictionary, xzMaxDictionary)
		}
		head := binary.LittleEndian.AppendUint64(bytes.Clone(coder.properties), unpacked)
		reader, err := lzma.ReaderConfig{DictCap: xzMaxDictionary}.NewReader(io.MultiReader(bytes.NewReader(head), packed))
		return reader, errors.Join(err)
	case sevenZipX86:
		return &filterReader{source: packed, convert: (&x86Filter{}).convert}, nil
	case sevenZipARM64:
		if len(coder.properties) != 0 {
			return nil, fmt.Errorf("%w: an arm64 filter with a start offset", ErrUnsupported)
		}
		return &filterReader{source: packed, convert: arm64Convert}, nil
	case sevenZipDeflate:
		return flate.NewReader(packed), nil
	case sevenZipBZip2:
		return bzip2.NewReader(packed), nil
	case sevenZipAES:
		return nil, fmt.Errorf("%w: the 7z archive is encrypted", ErrUnsupported)
	}
	return nil, fmt.Errorf("%w: 7z compression method %s", ErrUnsupported, coder.id)
}

func sevenZipUnpack(source io.ReaderAt, size int64, streams sevenZipStreams, index int) (io.Reader, error) {
	if index >= len(streams.packed) {
		return nil, fmt.Errorf("%w: a folder without packed data", ErrBadSevenZip)
	}
	offset := uint64(sevenZipHeadBytes) + streams.start
	for _, earlier := range streams.packed[:index] {
		if offset += earlier; offset > uint64(size) {
			break
		}
	}
	if offset > uint64(size) || streams.packed[index] > uint64(size)-offset {
		return nil, fmt.Errorf("%w: packed data outside the archive", ErrBadSevenZip)
	}
	folder := streams.folders[index]
	for _, at := range folder.order {
		if folder.sizes[at] > max(folder.unpacked(), streams.packed[index]) {
			return nil, fmt.Errorf("%w: a coder chain that swells and shrinks again", ErrUnsupported)
		}
	}
	var reader io.Reader = io.NewSectionReader(source, int64(offset), int64(streams.packed[index]))
	for _, at := range folder.order {
		next, err := sevenZipDecoder(folder.coders[at], reader, folder.sizes[at])
		if err != nil {
			return nil, err
		}
		reader = io.LimitReader(next, int64(min(folder.sizes[at], 1<<62)))
	}
	return reader, nil
}

func sevenZipHeaderBytes(file io.ReaderAt, size int64, most int) (*sevenZipCursor, error) {
	head := make([]byte, sevenZipHeadBytes)
	if _, err := file.ReadAt(head, 0); err != nil || string(head[:len(sevenZipMagic)]) != sevenZipMagic {
		return nil, errors.Join(ErrBadSevenZip, err)
	}
	offset, length := binary.LittleEndian.Uint64(head[12:]), binary.LittleEndian.Uint64(head[20:])
	if length > sevenZipMaxHeader || offset > uint64(size) || length > uint64(size)-offset || sevenZipHeadBytes+offset+length > uint64(size) {
		return nil, fmt.Errorf("%w: a header of %d bytes at %d", ErrBadSevenZip, length, offset)
	}
	raw := make([]byte, length)
	if _, err := file.ReadAt(raw, int64(sevenZipHeadBytes+offset)); err != nil {
		return nil, errors.Join(ErrBadSevenZip, err)
	}
	cursor := &sevenZipCursor{data: raw}
	for wraps := 0; len(raw) > 0 && raw[0] == sevenZipEncodedHeader; wraps++ {
		cursor.byte()
		streams := cursor.streams(most)
		if cursor.err != nil {
			return nil, cursor.err
		}
		if wraps > 0 || len(streams.folders) != 1 || streams.folders[0].unpacked() > sevenZipMaxHeader {
			return nil, fmt.Errorf("%w: a packed header this reader will not follow", ErrBadSevenZip)
		}
		reader, err := sevenZipUnpack(file, size, streams, 0)
		if err != nil {
			return nil, err
		}
		if raw, err = io.ReadAll(reader); err != nil || uint64(len(raw)) != streams.folders[0].unpacked() {
			return nil, errors.Join(fmt.Errorf("%w: the packed header does not unpack", ErrBadSevenZip), err)
		}
		cursor = &sevenZipCursor{data: raw}
	}
	return cursor, nil
}

func (e *extractor) sevenZipArchive(file *os.File) error {
	size := fileSize(file)
	most := e.limits.MaxFiles
	cursor, err := sevenZipHeaderBytes(file, size, most)
	if err != nil {
		return err
	}
	var streams sevenZipStreams
	var entries []sevenZipEntry
	if len(cursor.data) > 0 && cursor.byte() != sevenZipHeader {
		cursor.fail("no header")
	}
	seen := map[byte]bool{}
	for cursor.err == nil && cursor.at < len(cursor.data) {
		switch cursor.part(seen) {
		case sevenZipEnd:
			cursor.at = len(cursor.data)
		case sevenZipArchiveProps:
			for cursor.err == nil && cursor.byte() != sevenZipEnd {
				cursor.take(cursor.number())
			}
		case sevenZipMainStreams:
			streams = cursor.streams(most)
		case sevenZipFiles:
			entries = cursor.files(most)
		default:
			cursor.fail("an unknown part in the header")
		}
	}
	if cursor.err != nil {
		return cursor.err
	}
	at := 0
	next := func() (sevenZipEntry, bool) {
		for at < len(entries) {
			entry := entries[at]
			at++
			if entry.stream {
				return entry, true
			}
			if entry.folder && path.Clean(entry.name) == "." {
				continue
			}
			if entry.folder {
				if err = e.directory(entry.name); err != nil {
					return entry, false
				}
			} else if err = e.file(entry.name, bytes.NewReader(nil)); err != nil {
				return entry, false
			}
		}
		return sevenZipEntry{}, false
	}
	for index, folder := range streams.folders {
		if len(folder.contents) == 0 {
			continue
		}
		reader, openErr := sevenZipUnpack(file, size, streams, index)
		if openErr != nil {
			return openErr
		}
		for _, length := range folder.contents {
			entry, ok := next()
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("%w: more data than files", ErrBadSevenZip)
			}
			before := e.manifest.TotalBytes
			if err := e.file(entry.name, io.LimitReader(reader, int64(min(length, 1<<62)))); err != nil {
				return damaged(err, ErrBadSevenZip)
			}
			if uint64(e.manifest.TotalBytes-before) != length {
				return fmt.Errorf("%w: %q is shorter than the archive states", ErrBadSevenZip, entry.name)
			}
		}
	}
	if _, more := next(); more {
		return fmt.Errorf("%w: more files than data", ErrBadSevenZip)
	}
	return err
}

type filterReader struct {
	source  io.Reader
	convert func(data []byte, place uint32) int
	held    []byte
	ready   int
	place   uint32
	drained bool
}

func (r *filterReader) Read(target []byte) (int, error) {
	for r.ready == 0 {
		if r.drained {
			if len(r.held) == 0 {
				return 0, io.EOF
			}
			r.ready = len(r.held)
			break
		}
		chunk := make([]byte, 64<<10)
		count, err := io.ReadFull(r.source, chunk)
		r.held = append(r.held, chunk[:count]...)
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			r.drained = true
		} else if err != nil {
			return 0, err
		}
		r.ready = r.convert(r.held, r.place)
		r.place += uint32(r.ready)
	}
	count := copy(target, r.held[:r.ready])
	r.held = r.held[count:]
	r.ready -= count
	return count, nil
}

func arm64Convert(data []byte, place uint32) int {
	at := 0
	for ; at+4 <= len(data); at += 4 {
		counter := place + uint32(at)
		word := binary.LittleEndian.Uint32(data[at:])
		switch {
		case word>>26 == 0x25:
			word = 0x94000000 | (word-counter>>2)&0x03ffffff
		case word&0x9f000000 == 0x90000000:
			source := word>>29&3 | word>>3&0x001ffffc
			if (source+0x00020000)&0x001c0000 != 0 {
				continue
			}
			target := source - counter>>12
			word = word&0x9000001f | target&3<<29 | target&0x0003fffc<<3 | -(target&0x00020000)&0x00e00000
		default:
			continue
		}
		binary.LittleEndian.PutUint32(data[at:], word)
	}
	return at
}

type x86Filter struct {
	mask uint32
}

var (
	x86Allowed = [8]bool{true, true, true, false, true, false, false, false}
	x86Shift   = [8]uint32{0, 1, 2, 2, 3, 3, 3, 3}
)

func x86Edge(value byte) bool {
	return value == 0x00 || value == 0xff
}

func (r *x86Filter) convert(data []byte, place uint32) int {
	if len(data) <= 4 {
		return 0
	}
	limit := len(data) - 4
	previous := -1
	mask := r.mask
	at := 0
	for ; at < limit; at++ {
		if data[at]&0xfe != 0xe8 {
			continue
		}
		gap := at - previous
		if gap > 3 {
			mask = 0
		} else {
			mask = mask << (gap - 1) & 7
			if mask != 0 {
				if !x86Allowed[mask] || x86Edge(data[at+4-int(x86Shift[mask])]) {
					previous = at
					mask = mask<<1 | 1
					continue
				}
			}
		}
		previous = at
		if !x86Edge(data[at+4]) {
			mask = mask<<1 | 1
			continue
		}
		source := binary.LittleEndian.Uint32(data[at+1:])
		var target uint32
		for {
			target = source - (place + uint32(at) + 5)
			if mask == 0 {
				break
			}
			shift := x86Shift[mask] * 8
			if !x86Edge(byte(target >> (24 - shift))) {
				break
			}
			source = target ^ (uint32(1)<<(32-shift) - 1)
		}
		target &= 0x01ffffff
		target |= -(target & 0x01000000)
		binary.LittleEndian.PutUint32(data[at+1:], target)
		at += 4
	}
	gap := at - previous
	if gap > 3 {
		r.mask = 0
	} else {
		r.mask = mask << (gap - 1)
	}
	return at
}
