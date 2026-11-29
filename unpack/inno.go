package main

import (
	"bytes"
	"compress/bzip2"
	"compress/zlib"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/ulikunitz/xz/lzma"
)

const (
	FormatInno           = "inno"
	innoLoaderID         = "rDlPtS\xcd\xe6\xd7\x7b\x0b\x2a"
	innoLoaderBytes      = 64
	innoLoaderVersion    = 2
	innoScanBytes        = 16 << 20
	innoIDBytes          = 64
	innoIDPrefix         = "Inno Setup Setup Data ("
	innoSupportedID      = "Inno Setup Setup Data (7.1.1)"
	innoEncryptionBytes  = 49
	innoBlockHead        = 13
	innoBlockPiece       = 4096
	innoMaxBlockBytes    = 64 << 20
	innoMaxDictionary    = 64 << 20
	innoChunkMagic       = "zlb\x1a"
	innoHeaderStrings    = 38
	innoHeaderTexts      = 4
	innoHeaderCounts     = 17
	innoHeaderFixed      = 166
	innoMethodOffset     = 147
	innoFileStrings      = 15
	innoFileFixed        = 81
	innoFileLocation     = 53
	innoFileKind         = 80
	innoLocationBytes    = 89
	innoFilesCount       = 8
	innoLocationsCount   = 9
	innoStored           = 0
	innoZlib             = 1
	innoBZip2            = 2
	innoLZMA             = 3
	innoLZMA2            = 4
	innoCallOptimized    = 1 << 2
	innoChunkEncrypted   = 1 << 3
	innoChunkCompressed  = 1 << 4
	innoCallBlock        = 0x10000
	innoMaxTextBytes     = 4096
	innoApplicationConst = "app"
	innoMaxExtent        = 1 << 40
	innoConstantRunes    = 32
)

var (
	ErrBadInno = errors.New("malformed inno setup installer")

	innoEntryShapes = [][3]int{{4, 4, 19}, {2, 0, 4}, {0, 1, 0}, {4, 0, 30}, {5, 0, 39}, {6, 0, 23}, {7, 0, 27}, {3, 0, 0}}
	innoLaterNames  = []string{"快捷方式", "INI 项", "注册表项", "安装时删除项", "卸载时删除项", "安装后运行项", "卸载时运行项"}
)

func innoTable(file io.ReaderAt, size int64) (data, files int64, found bool) {
	head := make([]byte, min(size, innoScanBytes))
	if _, err := file.ReadAt(head, 0); err != nil {
		return 0, 0, false
	}
	at := bytes.Index(head, []byte(innoLoaderID))
	if at < 0 || at+innoLoaderBytes > len(head) || binary.LittleEndian.Uint32(head[at+12:]) != innoLoaderVersion {
		return 0, 0, false
	}
	return int64(binary.LittleEndian.Uint64(head[at+40:])), int64(binary.LittleEndian.Uint64(head[at+48:])), true
}

func innoBlock(file io.ReaderAt, at, size int64) ([]byte, int64, error) {
	head := make([]byte, innoBlockHead)
	if at < 0 || at+innoBlockHead > size {
		return nil, 0, fmt.Errorf("%w: a data block outside the installer", ErrBadInno)
	}
	if _, err := file.ReadAt(head, at); err != nil {
		return nil, 0, errors.Join(ErrBadInno, err)
	}
	stored := int64(binary.LittleEndian.Uint64(head[4:]))
	at += innoBlockHead
	if stored < 0 || stored > innoMaxBlockBytes || stored > size-at {
		return nil, 0, fmt.Errorf("%w: a data block of %d bytes", ErrBadInno, stored)
	}
	framed := make([]byte, stored)
	if _, err := file.ReadAt(framed, at); err != nil {
		return nil, 0, errors.Join(ErrBadInno, err)
	}
	raw := make([]byte, 0, stored)
	for len(framed) > 4 {
		count := min(len(framed)-4, innoBlockPiece)
		raw = append(raw, framed[4:4+count]...)
		framed = framed[4+count:]
	}
	if head[12] == 0 {
		return raw, at + stored, nil
	}
	reader, err := rawLZMA(bytes.NewReader(raw), innoMaxDictionary, -1)
	if err != nil {
		return nil, 0, err
	}
	out, err := io.ReadAll(io.LimitReader(reader, innoMaxBlockBytes+1))
	if err != nil || len(out) > innoMaxBlockBytes {
		return nil, 0, errors.Join(fmt.Errorf("%w: a data block does not unpack", ErrBadInno), err)
	}
	return out, at + stored, nil
}

func rawLZMA(packed io.Reader, most uint32, size int64) (io.Reader, error) {
	props := make([]byte, nsisLZMAProps, nsisLZMAProps+8)
	if _, err := io.ReadFull(packed, props); err != nil {
		return nil, errors.Join(ErrBadInno, err)
	}
	if dictionary := binary.LittleEndian.Uint32(props[1:]); dictionary > most {
		return nil, fmt.Errorf("%w: %d bytes, limit %d", ErrDictionaryTooLarge, dictionary, most)
	}
	props = binary.LittleEndian.AppendUint64(props, uint64(size))
	reader, err := lzma.ReaderConfig{DictCap: int(most)}.NewReader(io.MultiReader(bytes.NewReader(props), packed))
	return reader, errors.Join(err)
}

type innoCursor struct {
	data []byte
	at   int
	err  error
}

func (c *innoCursor) take(count int) []byte {
	if c.err != nil || count < 0 || count > len(c.data)-c.at {
		if c.err == nil {
			c.err = fmt.Errorf("%w: the setup data ends early", ErrBadInno)
		}
		return nil
	}
	out := c.data[c.at : c.at+count]
	c.at += count
	return out
}

func (c *innoCursor) length() int {
	raw := c.take(4)
	if raw == nil {
		return 0
	}
	return int(binary.LittleEndian.Uint32(raw) & 0x7fffffff)
}

func (c *innoCursor) text() string {
	raw := c.take(c.length())
	if len(raw) > 2*innoMaxTextBytes {
		raw = raw[:2*innoMaxTextBytes]
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(raw[2*i:])
	}
	return string(utf16.Decode(units))
}

func (c *innoCursor) skip(count, texts, blobs, fixed int) {
	for i := 0; i < count && c.err == nil; i++ {
		for range texts + blobs {
			c.take(c.length())
		}
		c.take(fixed)
	}
}

func innoPath(destination string) string {
	var out strings.Builder
	rest := strings.ReplaceAll(destination, "\\", "/")
	for rest != "" {
		open := strings.IndexByte(rest, '{')
		if open < 0 {
			out.WriteString(rest)
			break
		}
		out.WriteString(rest[:open])
		rest = rest[open+1:]
		if strings.HasPrefix(rest, "{") {
			out.WriteByte('{')
			rest = rest[1:]
			continue
		}
		end := strings.IndexByte(rest, '}')
		if end < 0 {
			end = len(rest)
		}
		name := rest[:end]
		rest = strings.TrimPrefix(rest[end:], "}")
		if name == innoApplicationConst {
			continue
		}
		out.WriteByte('$')
		for i, letter := range []rune(name) {
			if i == innoConstantRunes {
				break
			}
			if letter < '0' || (letter > '9' && letter < 'A') || (letter > 'Z' && letter < 'a') || letter > 'z' {
				letter = '_'
			}
			out.WriteRune(letter)
		}
	}
	return strings.Trim(out.String(), "/")
}

type innoMember struct {
	name   string
	start  int64
	inside int64
	size   int64
	packed int64
	flags  byte
	sum    [sha256.Size]byte
}

type innoSetup struct {
	strings  []string
	counts   []int
	method   byte
	members  []innoMember
	copies   int
	variants int
}

func innoParse(first, second []byte, most int) (innoSetup, error) {
	var setup innoSetup
	cursor := &innoCursor{data: first}
	for range innoHeaderStrings {
		setup.strings = append(setup.strings, cursor.text())
	}
	for range innoHeaderTexts {
		cursor.take(cursor.length())
	}
	fixed := cursor.take(innoHeaderFixed)
	if cursor.err != nil {
		return setup, cursor.err
	}
	for i := range innoHeaderCounts {
		count := int(int32(binary.LittleEndian.Uint32(fixed[4*i:])))
		if count < 0 {
			return setup, fmt.Errorf("%w: a negative entry count", ErrBadInno)
		}
		setup.counts = append(setup.counts, count)
	}
	setup.method = fixed[innoMethodOffset]
	files, locations := setup.counts[innoFilesCount], setup.counts[innoLocationsCount]
	if files > most || locations > most {
		return setup, fmt.Errorf("%w: more than %d", ErrTooManyFiles, most)
	}
	if locations*innoLocationBytes > len(second) {
		return setup, fmt.Errorf("%w: %d file locations do not fit their table", ErrBadInno, locations)
	}
	for i, shape := range innoEntryShapes {
		cursor.skip(setup.counts[i], shape[0], shape[1], shape[2])
	}
	taken := map[int]bool{}
	named := map[string]int{}
	for i := 0; i < files && cursor.err == nil; i++ {
		cursor.take(cursor.length())
		destination := cursor.text()
		for range innoFileStrings - 2 + 1 {
			cursor.take(cursor.length())
		}
		record := cursor.take(innoFileFixed)
		if record == nil {
			break
		}
		location := int(int32(binary.LittleEndian.Uint32(record[innoFileLocation:])))
		name := innoPath(destination)
		if record[innoFileKind] != 0 || location < 0 || name == "" {
			continue
		}
		if location >= locations {
			return setup, fmt.Errorf("%w: %q points at file location %d of %d", ErrBadInno, name, location, locations)
		}
		if len(destination) >= innoMaxTextBytes || strings.ContainsFunc(name, unicode.IsControl) {
			return setup, fmt.Errorf("%w: a destination that is not a plain path", ErrUnsafePath)
		}
		if taken[location] {
			setup.copies++
			continue
		}
		folded := strings.ToLower(name)
		named[folded]++
		if named[folded] > 1 {
			name = fmt.Sprintf("$alternative%d/%s", named[folded], name)
			setup.variants++
		}
		taken[location] = true
		entry := second[location*innoLocationBytes:]
		if binary.LittleEndian.Uint32(entry) != 0 || binary.LittleEndian.Uint32(entry[4:]) != 0 {
			return setup, fmt.Errorf("%w: an inno setup installer split over several disk files", ErrUnsupported)
		}
		member := innoMember{name: name, start: int64(binary.LittleEndian.Uint64(entry[8:])), inside: int64(binary.LittleEndian.Uint64(entry[16:])),
			size: int64(binary.LittleEndian.Uint64(entry[24:])), packed: int64(binary.LittleEndian.Uint64(entry[32:])), flags: entry[88]}
		copy(member.sum[:], entry[40:])
		if member.start < 0 || member.inside < 0 || member.size < 0 || member.packed < 0 {
			return setup, fmt.Errorf("%w: %q has a negative size or position", ErrBadInno, name)
		}
		if member.flags&innoChunkEncrypted != 0 {
			return setup, fmt.Errorf("%w: the inno setup installer's files are encrypted", ErrUnsupported)
		}
		setup.members = append(setup.members, member)
	}
	if cursor.err != nil {
		return setup, cursor.err
	}
	sort.SliceStable(setup.members, func(a, b int) bool {
		if setup.members[a].start != setup.members[b].start {
			return setup.members[a].start < setup.members[b].start
		}
		return setup.members[a].inside < setup.members[b].inside
	})
	return setup, nil
}

func innoChunk(file io.ReaderAt, at, size int64, member innoMember, method byte, extent int64) (io.Reader, error) {
	magic := make([]byte, len(innoChunkMagic))
	if at < 0 || member.packed > size || at > size-member.packed-int64(len(magic)) {
		return nil, fmt.Errorf("%w: a file chunk outside the installer", ErrBadInno)
	}
	if _, err := file.ReadAt(magic, at); err != nil || string(magic) != innoChunkMagic {
		return nil, errors.Join(fmt.Errorf("%w: no file chunk where one is listed", ErrBadInno), err)
	}
	packed := io.NewSectionReader(file, at+int64(len(magic)), member.packed)
	if member.flags&innoChunkCompressed == 0 {
		return packed, nil
	}
	switch method {
	case innoStored:
		return packed, nil
	case innoZlib:
		reader, err := zlib.NewReader(packed)
		return reader, errors.Join(err)
	case innoBZip2:
		return bzip2.NewReader(packed), nil
	case innoLZMA:
		return rawLZMA(packed, innoMaxDictionary, extent)
	case innoLZMA2:
		code := make([]byte, 1)
		if _, err := io.ReadFull(packed, code); err != nil || code[0] > 40 {
			return nil, errors.Join(fmt.Errorf("%w: lzma2 properties", ErrBadInno), err)
		}
		dictionary := (2 | uint64(code[0])&1) << (code[0]/2 + 11)
		if dictionary > innoMaxDictionary {
			return nil, fmt.Errorf("%w: %d bytes, limit %d", ErrDictionaryTooLarge, dictionary, innoMaxDictionary)
		}
		reader, err := lzma.Reader2Config{DictCap: int(max(min(dictionary, uint64(extent)), lzma.MinDictCap))}.NewReader2(packed)
		return reader, errors.Join(err)
	}
	return nil, fmt.Errorf("%w: inno setup compression method %d", ErrUnsupported, method)
}

type innoCalls struct {
	source  io.Reader
	place   uint32
	address [4]byte
	held    int
	waiting bool
	input   []byte
	output  []byte
	ready   []byte
	ended   error
}

func (c *innoCalls) restored() [4]byte {
	if c.address[3] != 0x00 && c.address[3] != 0xff {
		return c.address
	}
	relative := uint32(c.address[0]) | uint32(c.address[1])<<8 | uint32(c.address[2])<<16
	relative -= c.place & 0xffffff
	out := [4]byte{byte(relative), byte(relative >> 8), byte(relative >> 16), c.address[3]}
	if relative&0x800000 != 0 {
		out[3] = ^out[3]
	}
	return out
}

func (c *innoCalls) Read(target []byte) (int, error) {
	for len(c.ready) == 0 {
		if c.ended != nil {
			return 0, c.ended
		}
		if c.input == nil {
			c.input = make([]byte, 32<<10)
		}
		count, err := c.source.Read(c.input)
		c.ready = c.output[:0]
		for _, value := range c.input[:count] {
			c.place++
			if !c.waiting {
				c.ready = append(c.ready, value)
				if (value == 0xe8 || value == 0xe9) && innoCallBlock-(c.place-1)%innoCallBlock > 4 {
					c.waiting, c.held = true, 0
				}
				continue
			}
			c.address[c.held] = value
			c.held++
			if c.held == 4 {
				c.waiting = false
				address := c.restored()
				c.ready = append(c.ready, address[:]...)
			}
		}
		if err != nil {
			if c.waiting {
				c.ready = append(c.ready, c.address[:c.held]...)
				c.waiting = false
			}
			c.ended = err
		}
		c.output = c.ready
	}
	count := copy(target, c.ready)
	c.ready = c.ready[count:]
	return count, nil
}

func (e *extractor) innoFiles(file io.ReaderAt, size, base int64, setup innoSetup) error {
	var stream io.Reader
	var chunk innoMember
	at := int64(0)
	extents := map[int64]int64{}
	for _, member := range setup.members {
		if member.inside > innoMaxExtent-member.size {
			return fmt.Errorf("%w: %q lies absurdly deep in its chunk", ErrBadInno, member.name)
		}
		extents[member.start] = max(extents[member.start], member.inside+member.size)
	}
	for index, member := range setup.members {
		if index == 0 || member.start != chunk.start {
			reader, err := innoChunk(file, base+member.start, size, member, setup.method, extents[member.start])
			if err != nil {
				return err
			}
			stream, chunk, at = reader, member, 0
		}
		if member.packed != chunk.packed || member.flags&innoChunkCompressed != chunk.flags&innoChunkCompressed || member.inside < at {
			return fmt.Errorf("%w: %q does not fit the chunk it shares", ErrBadInno, member.name)
		}
		if err := e.skip(stream, member.inside-at); err != nil {
			return errors.Join(ErrBadInno, err)
		}
		content := io.LimitReader(stream, member.size)
		if member.flags&innoCallOptimized != 0 {
			content = &innoCalls{source: content}
		}
		digest := sha256.New()
		before := e.manifest.TotalBytes
		if err := e.file(member.name, io.TeeReader(content, digest)); err != nil {
			return damaged(err, ErrBadInno)
		}
		if e.manifest.TotalBytes-before != member.size || !bytes.Equal(digest.Sum(nil), member.sum[:]) {
			return fmt.Errorf("%w: %q does not match the checksum the installer records for it", ErrBadInno, member.name)
		}
		at = member.inside + member.size
	}
	return nil
}

func (e *extractor) innoInstaller(file *os.File, data, files int64) error {
	size := fileSize(file)
	head := make([]byte, innoIDBytes+4+innoEncryptionBytes)
	if data < 0 || data > size-int64(len(head)) {
		return fmt.Errorf("%w: the setup data lies outside the installer", ErrBadInno)
	}
	if _, err := file.ReadAt(head, data); err != nil {
		return errors.Join(ErrBadInno, err)
	}
	id := cString(head[:innoIDBytes])
	if !strings.HasPrefix(id, innoIDPrefix) {
		return fmt.Errorf("%w: a program that mentions inno setup but carries no setup data", ErrUnsupported)
	}
	if id != innoSupportedID {
		version := strings.Map(func(letter rune) rune {
			if (letter >= '0' && letter <= '9') || letter == '.' {
				return letter
			}
			return -1
		}, strings.TrimPrefix(id, innoIDPrefix))
		return fmt.Errorf("%w: this installer was made with inno setup %s; only the 7.1.1 layout is read here", ErrUnsupported, version)
	}
	if head[innoIDBytes+4] != 0 {
		return fmt.Errorf("%w: the inno setup installer is encrypted", ErrUnsupported)
	}
	if files <= 0 {
		return fmt.Errorf("%w: an inno setup installer whose files are in separate disk files", ErrUnsupported)
	}
	first, next, err := innoBlock(file, data+int64(len(head)), size)
	if err != nil {
		return err
	}
	second, _, err := innoBlock(file, next, size)
	if err != nil {
		return err
	}
	setup, err := innoParse(first, second, e.limits.MaxFiles)
	if err != nil {
		return err
	}
	e.packaged = true
	if err := e.innoFiles(file, size, files, setup); err != nil {
		return err
	}
	if len(e.manifest.Files) == 0 {
		return fmt.Errorf("%w: the inno setup installer carries no files of its own", ErrUnsupported)
	}
	later := []string{}
	for i, name := range innoLaterNames {
		if count := setup.counts[innoLocationsCount+1+i]; count > 0 {
			later = append(later, fmt.Sprintf("%d 个%s", count, name))
		}
	}
	summary := fmt.Sprintf("这是一个 Inno Setup 7.1.1 的安装器，登记了 %d 个要安装的文件，每一个解出来都与安装器里记的 SHA-256 一致（这个值是安装器自己记的，只说明没有解错）。另有 %d 个登记项指向已取出的同一份内容，没有重复取；同一路径下登记了不同内容的，后面的放在 $alternative 开头的目录里。以 $ 开头的目录是安装器的常量（比如 $tmp、$sys），不是固定位置。", len(e.manifest.Files), setup.copies)
	if len(later) > 0 {
		summary += "安装脚本里还登记了 " + strings.Join(later, "、") + "；这里只数了数量，没有解读，也没有执行。"
	}
	e.manifest.Package = &Package{Format: FormatInno, Name: clip(setup.strings[0], msiPropertyRunes), Version: clip(setup.strings[9], msiPropertyRunes), Maintainer: clip(setup.strings[4], msiPropertyRunes),
		Architecture: "Windows", Depends: []string{}, Scripts: []Script{}, Findings: []Finding{{
			Category: "behavior", Label: "Inno Setup 安装器里的文件", Confidence: "observed", Summary: clip(summary, summaryRunes),
			Evidence: []Evidence{{Source: "安装数据的文件表", Detail: clip("默认安装目录："+setup.strings[10], summaryRunes)}},
		}}}
	return nil
}
