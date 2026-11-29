package main

import (
	"bufio"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/ulikunitz/xz/lzma"
)

const (
	FormatNSIS         = "nsis"
	nsisSignature      = "\xef\xbe\xad\xdeNullsoftInst"
	nsisFirstHeader    = 28
	nsisAlignment      = 512
	nsisScanChunk      = 1 << 20
	nsisMaxHeaderBytes = 32 << 20
	nsisEntryBytes     = 28
	nsisBlockTable     = 4
	nsisEntriesBlock   = 2
	nsisStringsBlock   = 3
	nsisLanguagesBlock = 4
	nsisSetOutputPath  = 11
	nsisExtractFile    = 20
	nsisPacked         = 0x80000000
	nsisInstallFolder  = 21
	nsisLZMAProps      = 5
	nsisFoldersShown   = 8
	nsisFoldersKept    = 64
	nsisMaxNameBytes   = 1024
	nsisNameBudget     = 8 << 20
	nsisMaxDictionary  = 32 << 20
	nsisShellCode      = 2
	nsisVariableCode   = 3
	nsisSkipCode       = 4
)

var ErrBadNSIS = errors.New("malformed nsis installer")

func nsisOffset(file io.ReaderAt, size int64) int64 {
	chunk := make([]byte, nsisScanChunk+nsisFirstHeader)
	for base := int64(0); base < size; base += nsisScanChunk {
		count, _ := file.ReadAt(chunk, base)
		for at := 0; at+nsisFirstHeader <= count && at < nsisScanChunk; at += nsisAlignment {
			if string(chunk[at+4:at+4+len(nsisSignature)]) == nsisSignature {
				return base + int64(at)
			}
		}
	}
	return -1
}

type nsisFile struct {
	name   string
	offset uint32
}

type nsisHeader struct {
	files      []nsisFile
	folders    []string
	alternates int
}

type nsisStrings struct {
	raw    []byte
	wide   bool
	legacy bool
	budget int
}

func nsisLegacyCodes(raw []byte) bool {
	modern, legacy := 0, 0
	for at := 0; at+2 < len(raw); at++ {
		if raw[at+1] < 0x80 || raw[at+2] < 0x80 {
			continue
		}
		switch raw[at] {
		case 3:
			modern++
		case 0xfd:
			legacy++
		}
	}
	return legacy > modern
}

func (s *nsisStrings) unit(at int) (uint16, int, bool) {
	if s.wide {
		if at < 0 || at+2 > len(s.raw) {
			return 0, at, false
		}
		return binary.LittleEndian.Uint16(s.raw[at:]), at + 2, true
	}
	if at < 0 || at >= len(s.raw) {
		return 0, at, false
	}
	return uint16(s.raw[at]), at + 1, true
}

func (s *nsisStrings) code(unit uint16) int {
	switch {
	case s.wide || !s.legacy:
		if unit >= 1 && unit <= 4 {
			return int(unit)
		}
	case unit >= 0xfc:
		return int(0x100 - unit)
	}
	return 0
}

func (s *nsisStrings) text(offset uint32) (string, bool, error) {
	var out strings.Builder
	rooted := false
	at := int(offset)
	if s.wide {
		at *= 2
	}
	for {
		unit, next, ok := s.unit(at)
		s.budget--
		if !ok || s.budget < 0 || out.Len() > nsisMaxNameBytes {
			return "", false, fmt.Errorf("%w: a name that is too long or runs past the string table", ErrBadNSIS)
		}
		at = next
		if unit == 0 {
			return out.String(), rooted, nil
		}
		kind := s.code(unit)
		if kind == 0 {
			out.WriteRune(rune(unit))
			continue
		}
		if kind == nsisSkipCode {
			literal, after, ok := s.unit(at)
			if !ok {
				return "", false, fmt.Errorf("%w: a name cut short", ErrBadNSIS)
			}
			out.WriteRune(rune(literal))
			at = after
			continue
		}
		width := 2
		if s.wide {
			width = 1
		}
		var parameter [2]uint16
		if s.wide {
			word, after, ok := s.unit(at)
			if !ok {
				return "", false, fmt.Errorf("%w: a name cut short", ErrBadNSIS)
			}
			parameter[0], parameter[1] = word&0xff, word>>8
			at = after
		} else {
			for i := range width {
				value, after, ok := s.unit(at)
				if !ok {
					return "", false, fmt.Errorf("%w: a name cut short", ErrBadNSIS)
				}
				parameter[i] = value
				at = after
			}
		}
		if out.Len() == 0 {
			rooted = true
		}
		index := int(parameter[0]&0x7f) | int(parameter[1]&0x7f)<<7
		switch {
		case kind == nsisVariableCode && index == nsisInstallFolder:
		case kind == nsisVariableCode:
			out.WriteString("$" + strconv.Itoa(index))
		case kind == nsisShellCode:
			out.WriteString("$shell" + strconv.Itoa(int(parameter[0])))
		default:
			out.WriteString("$text")
		}
	}
}

func nsisParse(header []byte, most int) (nsisHeader, error) {
	var parsed nsisHeader
	block := func(index int) (uint32, uint32, bool) {
		at := nsisBlockTable + 8*index
		if at+8 > len(header) {
			return 0, 0, false
		}
		return binary.LittleEndian.Uint32(header[at:]), binary.LittleEndian.Uint32(header[at+4:]), true
	}
	entries, count, ok := block(nsisEntriesBlock)
	texts, _, okTexts := block(nsisStringsBlock)
	languages, _, okLanguages := block(nsisLanguagesBlock)
	if !ok || !okTexts || !okLanguages || uint64(entries)+uint64(count)*nsisEntryBytes > uint64(len(header)) || texts > languages || int(languages) > len(header) {
		return parsed, fmt.Errorf("%w: the header's tables lie outside it", ErrBadNSIS)
	}
	table := &nsisStrings{raw: header[texts:languages], budget: nsisNameBudget}
	table.wide = len(table.raw) >= 2 && table.raw[0] == 0 && table.raw[1] == 0
	table.legacy = !table.wide && nsisLegacyCodes(table.raw)
	folder := ""
	listed := map[string]bool{}
	taken := map[uint32]bool{}
	named := map[string]bool{}
	for index := range count {
		entry := header[entries+index*nsisEntryBytes:]
		first, second, third := binary.LittleEndian.Uint32(entry[4:]), binary.LittleEndian.Uint32(entry[8:]), binary.LittleEndian.Uint32(entry[12:])
		switch binary.LittleEndian.Uint32(entry) {
		case nsisSetOutputPath:
			if second == 0 {
				continue
			}
			name, _, err := table.text(first)
			if err != nil {
				return parsed, err
			}
			folder = strings.Trim(strings.ReplaceAll(name, "\\", "/"), "/")
			if !listed[folder] && len(listed) < nsisFoldersKept {
				listed[folder] = true
				parsed.folders = append(parsed.folders, folder)
			}
		case nsisExtractFile:
			if taken[third] {
				continue
			}
			name, rooted, err := table.text(second)
			if err != nil {
				return parsed, err
			}
			name = strings.Trim(strings.ReplaceAll(name, "\\", "/"), "/")
			if name == "" {
				continue
			}
			if !rooted && folder != "" {
				name = folder + "/" + name
			}
			name = path.Clean(name)
			taken[third] = true
			plain := name
			for other := 2; named[strings.ToLower(name)]; other++ {
				if other > most {
					return parsed, fmt.Errorf("%w: more than %d", ErrTooManyFiles, most)
				}
				name = "$alternative" + strconv.Itoa(other) + "/" + plain
			}
			if name != plain {
				parsed.alternates++
			}
			named[strings.ToLower(name)] = true
			parsed.files = append(parsed.files, nsisFile{name: name, offset: third})
			if len(parsed.files) > most {
				return parsed, fmt.Errorf("%w: more than %d", ErrTooManyFiles, most)
			}
		}
	}
	sort.SliceStable(parsed.files, func(a, b int) bool { return parsed.files[a].offset < parsed.files[b].offset })
	return parsed, nil
}

func nsisLZMA(packed io.Reader) (io.Reader, error) {
	props := make([]byte, nsisLZMAProps)
	if _, err := io.ReadFull(packed, props); err != nil {
		return nil, errors.Join(ErrBadNSIS, err)
	}
	if dictionary := binary.LittleEndian.Uint32(props[1:]); dictionary > nsisMaxDictionary {
		return nil, fmt.Errorf("%w: %d bytes, limit %d", ErrDictionaryTooLarge, dictionary, nsisMaxDictionary)
	}
	props = append(props, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff)
	reader, err := lzma.ReaderConfig{DictCap: nsisMaxDictionary}.NewReader(io.MultiReader(bytes.NewReader(props), packed))
	return reader, errors.Join(err)
}

func nsisUnpacker(lead []byte) (func(io.Reader) (io.Reader, error), string, error) {
	switch {
	case len(lead) >= 3 && lead[0] == 0x5d && lead[1] == 0 && lead[2] == 0:
		return nsisLZMA, "LZMA", nil
	case len(lead) >= 1 && lead[0] == 0x31:
		return nil, "", fmt.Errorf("%w: an nsis installer packed with bzip2", ErrUnsupported)
	}
	return func(packed io.Reader) (io.Reader, error) { return flate.NewReader(packed), nil }, "zlib", nil
}

func (e *extractor) nsisSolid(stream io.Reader, stated uint32) (nsisHeader, error) {
	var none nsisHeader
	reader := bufio.NewReaderSize(stream, 1<<16)
	lead := make([]byte, 4)
	if _, err := io.ReadFull(reader, lead); err != nil {
		return none, errors.Join(ErrBadNSIS, err)
	}
	length := binary.LittleEndian.Uint32(lead)
	if length != stated || length > nsisMaxHeaderBytes {
		return none, fmt.Errorf("%w: a header of %d bytes where %d were stated", ErrBadNSIS, length, stated)
	}
	header := make([]byte, length)
	if _, err := io.ReadFull(reader, header); err != nil {
		return none, errors.Join(ErrBadNSIS, err)
	}
	parsed, err := nsisParse(header, e.limits.MaxFiles)
	if err != nil {
		return none, err
	}
	at := int64(0)
	for _, file := range parsed.files {
		if int64(file.offset) < at {
			return none, fmt.Errorf("%w: %q overlaps the file before it", ErrBadNSIS, file.name)
		}
		if err := e.skip(reader, int64(file.offset)-at); err != nil {
			return none, errors.Join(ErrBadNSIS, err)
		}
		if _, err := io.ReadFull(reader, lead); err != nil {
			return none, errors.Join(ErrBadNSIS, err)
		}
		size := int64(binary.LittleEndian.Uint32(lead) &^ nsisPacked)
		before := e.manifest.TotalBytes
		if err := e.file(file.name, io.LimitReader(reader, size)); err != nil {
			return none, err
		}
		if e.manifest.TotalBytes-before != size {
			return none, fmt.Errorf("%w: %q is shorter than the installer states", ErrBadNSIS, file.name)
		}
		at = int64(file.offset) + 4 + size
	}
	return parsed, nil
}

func (e *extractor) nsisSeparate(file io.ReaderAt, start, end int64, stated uint32, unpack func(io.Reader) (io.Reader, error)) (nsisHeader, error) {
	var none nsisHeader
	piece := func(at int64) (io.Reader, int64, error) {
		lead := make([]byte, 4)
		if at < start || at+4 > end {
			return nil, 0, fmt.Errorf("%w: data outside the installer", ErrBadNSIS)
		}
		if _, err := file.ReadAt(lead, at); err != nil {
			return nil, 0, errors.Join(ErrBadNSIS, err)
		}
		word := binary.LittleEndian.Uint32(lead)
		length := int64(word &^ nsisPacked)
		if length > end-at-4 {
			return nil, 0, fmt.Errorf("%w: a block of %d bytes runs past the installer", ErrBadNSIS, length)
		}
		var reader io.Reader = io.NewSectionReader(file, at+4, length)
		if word&nsisPacked != 0 {
			unpacked, err := unpack(reader)
			if err != nil {
				return nil, 0, err
			}
			reader = unpacked
		}
		return reader, at + 4 + length, nil
	}
	if stated > nsisMaxHeaderBytes {
		return none, fmt.Errorf("%w: a header of %d bytes", ErrBadNSIS, stated)
	}
	reader, data, err := piece(start)
	if err != nil {
		return none, err
	}
	header, err := io.ReadAll(io.LimitReader(reader, int64(stated)+1))
	if err != nil || len(header) != int(stated) {
		return none, errors.Join(fmt.Errorf("%w: the header does not unpack to the %d bytes stated", ErrBadNSIS, stated), err)
	}
	parsed, err := nsisParse(header, e.limits.MaxFiles)
	if err != nil {
		return none, err
	}
	for _, item := range parsed.files {
		content, _, err := piece(data + int64(item.offset))
		if err != nil {
			return none, err
		}
		if err := e.file(item.name, content); err != nil {
			return none, err
		}
	}
	return parsed, nil
}

func (e *extractor) nsisInstaller(file *os.File, at int64) error {
	size := fileSize(file)
	head := make([]byte, nsisFirstHeader+8)
	if _, err := file.ReadAt(head, at); err != nil {
		return errors.Join(ErrBadNSIS, err)
	}
	stated, following := binary.LittleEndian.Uint32(head[20:]), int64(binary.LittleEndian.Uint32(head[24:]))
	start, end := at+nsisFirstHeader, min(at+following, size)
	if end <= start+4 {
		return fmt.Errorf("%w: nothing follows the installer's header", ErrBadNSIS)
	}
	lead := head[nsisFirstHeader:]
	word := binary.LittleEndian.Uint32(lead)
	separate := word == stated || (word&nsisPacked != 0 && int64(word&^nsisPacked) < following)
	solidLZMA := lead[0] == 0x5d && lead[1] == 0 && lead[2] == 0
	e.packaged = true
	var parsed nsisHeader
	var method string
	var err error
	switch {
	case separate && !solidLZMA:
		var unpack func(io.Reader) (io.Reader, error)
		if unpack, method, err = nsisUnpacker(lead[4:]); err != nil {
			return err
		}
		parsed, err = e.nsisSeparate(file, start, end, stated, unpack)
		if !errors.Is(err, ErrBadNSIS) || e.entries != 0 || word == stated {
			break
		}
		fallthrough
	default:
		var unpack func(io.Reader) (io.Reader, error)
		if unpack, method, err = nsisUnpacker(lead); err != nil {
			return err
		}
		stream, openErr := unpack(io.NewSectionReader(file, start, end-start))
		if openErr != nil {
			return openErr
		}
		method += "，整体压缩"
		parsed, err = e.nsisSolid(stream, stated)
	}
	if err != nil {
		return err
	}
	if len(e.manifest.Files) == 0 {
		return fmt.Errorf("%w: no files were found in the nsis installer; it may come from a build this reader does not know", ErrUnsupported)
	}
	shown := parsed.folders
	if len(shown) > nsisFoldersShown {
		shown = shown[:nsisFoldersShown]
	}
	e.manifest.Package = &Package{Format: FormatNSIS, Architecture: "Windows", Depends: []string{}, Scripts: []Script{}, Findings: []Finding{{
		Category: "behavior", Label: "NSIS 安装器里的文件", Confidence: "observed",
		Summary:  clip(fmt.Sprintf("这是一个 NSIS 安装器（%s），安装脚本里登记了 %d 个要释放的文件。这里只读出了文件与它们的目标目录，没有执行安装脚本，也没有解读其中的注册表、快捷方式等其它指令。以 $ 加数字开头的目录是安装器的内部变量（比如临时的插件目录），不是安装位置。另有 %d 个文件与已取出的文件装到同一路径（脚本按条件选其一），放在 $alternative 开头的目录里。", method, len(e.manifest.Files), parsed.alternates), summaryRunes),
		Evidence: []Evidence{{Source: "安装脚本的释放文件指令", Detail: clip("目标目录："+strings.Join(shown, "、"), summaryRunes)}},
	}}}
	return nil
}
