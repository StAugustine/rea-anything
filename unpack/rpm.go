package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

const (
	FormatRPM  = "rpm"
	FormatCPIO = "cpio"

	rpmMagic          = "\xed\xab\xee\xdb"
	rpmLeadBytes      = 96
	rpmHeaderMagic    = "\x8e\xad\xe8\x01"
	rpmHeaderIntro    = 16
	rpmIndexBytes     = 16
	rpmMaxIndexes     = 16384
	rpmMaxStoreBytes  = 32 << 20
	rpmTypeString     = 6
	rpmTypeStringList = 8
	rpmTypeI18N       = 9
	rpmMaxListItems   = 4096

	rpmTagName      = 1000
	rpmTagVersion   = 1001
	rpmTagRelease   = 1002
	rpmTagVendor    = 1011
	rpmTagPackager  = 1015
	rpmTagArch      = 1022
	rpmTagPreIn     = 1023
	rpmTagPostIn    = 1024
	rpmTagPreUn     = 1025
	rpmTagPostUn    = 1026
	rpmTagRequires  = 1049
	rpmTagPreTrans  = 1151
	rpmTagPostTrans = 1152

	cpioMagicNew    = "070701"
	cpioMagicCRC    = "070702"
	cpioHeaderBytes = 110
	cpioTrailer     = "TRAILER!!!"
	cpioMaxName     = 4096
	cpioTypeMask    = 0o170000
	cpioDirectory   = 0o040000
	cpioRegular     = 0o100000
	cpioSymlink     = 0o120000
)

var rpmScripts = []struct {
	tag  uint32
	name string
}{
	{rpmTagPreTrans, "pretrans"}, {rpmTagPreIn, "pre"}, {rpmTagPostIn, "post"},
	{rpmTagPreUn, "preun"}, {rpmTagPostUn, "postun"}, {rpmTagPostTrans, "posttrans"},
}

type rpmEntry struct {
	kind, offset, count uint32
}

type rpmHeader struct {
	entries map[uint32]rpmEntry
	store   []byte
}

func readRPMHeader(reader io.Reader) (rpmHeader, int64, error) {
	intro := make([]byte, rpmHeaderIntro)
	if _, err := io.ReadFull(reader, intro); err != nil || string(intro[:4]) != rpmHeaderMagic {
		return rpmHeader{}, 0, fmt.Errorf("%w: bad rpm header", ErrBadPackage)
	}
	indexes, storeBytes := binary.BigEndian.Uint32(intro[8:]), binary.BigEndian.Uint32(intro[12:])
	if indexes > rpmMaxIndexes || storeBytes > rpmMaxStoreBytes {
		return rpmHeader{}, 0, fmt.Errorf("%w: rpm header is implausibly large", ErrBadPackage)
	}
	table := make([]byte, int(indexes)*rpmIndexBytes)
	store := make([]byte, storeBytes)
	if _, err := io.ReadFull(reader, table); err != nil {
		return rpmHeader{}, 0, fmt.Errorf("%w: truncated rpm header", ErrBadPackage)
	}
	if _, err := io.ReadFull(reader, store); err != nil {
		return rpmHeader{}, 0, fmt.Errorf("%w: truncated rpm header", ErrBadPackage)
	}
	header := rpmHeader{entries: make(map[uint32]rpmEntry, indexes), store: store}
	for i := 0; i < int(indexes); i++ {
		row := table[i*rpmIndexBytes:]
		header.entries[binary.BigEndian.Uint32(row)] = rpmEntry{
			kind: binary.BigEndian.Uint32(row[4:]), offset: binary.BigEndian.Uint32(row[8:]), count: binary.BigEndian.Uint32(row[12:]),
		}
	}
	return header, int64(rpmHeaderIntro + len(table) + len(store)), nil
}

func (h rpmHeader) strings(tag uint32) []string {
	entry, ok := h.entries[tag]
	if !ok || int64(entry.offset) >= int64(len(h.store)) {
		return nil
	}
	count := 1
	switch entry.kind {
	case rpmTypeString:
	case rpmTypeStringList, rpmTypeI18N:
		count = int(min(entry.count, rpmMaxListItems))
	default:
		return nil
	}
	rest := h.store[entry.offset:]
	values := make([]string, 0, count)
	for i := 0; i < count; i++ {
		end := bytes.IndexByte(rest, 0)
		if end < 0 {
			break
		}
		values = append(values, string(rest[:end]))
		rest = rest[end+1:]
	}
	return values
}

func (h rpmHeader) text(tag uint32) string {
	if values := h.strings(tag); len(values) > 0 {
		return values[0]
	}
	return ""
}

func rpmRequirements(raw []string) []string {
	seen := map[string]bool{}
	var names []string
	for _, item := range raw {
		if strings.HasPrefix(item, "rpmlib(") {
			continue
		}
		if cut := strings.IndexByte(item, '('); cut > 0 {
			item = item[:cut]
		}
		if item != "" && !seen[item] {
			seen[item] = true
			names = append(names, item)
		}
	}
	sort.Strings(names)
	return names
}

func (h rpmHeader) describe() (*Package, error) {
	pkg := &Package{
		Format: FormatRPM, Name: h.text(rpmTagName), Architecture: h.text(rpmTagArch), Maintainer: h.text(rpmTagPackager),
		Depends: rpmRequirements(h.strings(rpmTagRequires)), Scripts: []Script{}, Findings: []Finding{},
	}
	if pkg.Name == "" {
		return nil, fmt.Errorf("%w: rpm header names no package", ErrBadPackage)
	}
	pkg.Version = h.text(rpmTagVersion)
	if release := h.text(rpmTagRelease); release != "" {
		pkg.Version += "-" + release
	}
	if pkg.Maintainer == "" {
		pkg.Maintainer = h.text(rpmTagVendor)
	}
	if pkg.Depends == nil {
		pkg.Depends = []string{}
	}
	for _, script := range rpmScripts {
		if body := h.text(script.tag); body != "" {
			pkg.Scripts = append(pkg.Scripts, Script{Name: script.name, Size: int64(len(body)), Signals: signalsIn([]byte(body))})
		}
	}
	pkg.describe("rpm header")
	return pkg, nil
}

func (e *extractor) rpmArchive(file *os.File) error {
	reader := bufio.NewReaderSize(file, 64<<10)
	if _, err := reader.Discard(rpmLeadBytes); err != nil {
		return fmt.Errorf("%w: truncated rpm", ErrBadPackage)
	}
	_, signatureBytes, err := readRPMHeader(reader)
	if err != nil {
		return err
	}
	if padding := (8 - signatureBytes%8) % 8; padding > 0 {
		if _, err := reader.Discard(int(padding)); err != nil {
			return fmt.Errorf("%w: truncated rpm", ErrBadPackage)
		}
	}
	header, _, err := readRPMHeader(reader)
	if err != nil {
		return err
	}
	pkg, err := header.describe()
	if err != nil {
		return err
	}
	e.prefix, e.packaged = debDataDir, true
	if err := e.stream(reader, 0); err != nil {
		return err
	}
	e.prefix = ""
	e.manifest.Package = pkg
	return nil
}

func looksLikeCpio(head []byte) bool {
	return len(head) >= len(cpioMagicNew) && (string(head[:len(cpioMagicNew)]) == cpioMagicNew || string(head[:len(cpioMagicCRC)]) == cpioMagicCRC)
}

func cpioField(header []byte, index int) (int64, error) {
	start := len(cpioMagicNew) + index*8
	value, err := strconv.ParseUint(string(header[start:start+8]), 16, 32)
	if err != nil {
		return 0, fmt.Errorf("%w: bad cpio header", ErrBadPackage)
	}
	return int64(value), nil
}

func skipPadding(reader io.Reader, consumed int64) error {
	if padding := (4 - consumed%4) % 4; padding > 0 {
		if _, err := io.CopyN(io.Discard, reader, padding); err != nil {
			return fmt.Errorf("%w: truncated cpio", ErrBadPackage)
		}
	}
	return nil
}

func (e *extractor) cpioEntry(reader io.Reader, name string, mode, size int64) error {
	body := io.LimitReader(reader, size)
	var err error
	switch mode & cpioTypeMask {
	case cpioDirectory:
		err = e.directory(strings.TrimSuffix(name, "/"))
	case cpioRegular:
		err = e.file(name, body)
	case cpioSymlink:
		target, readErr := io.ReadAll(io.LimitReader(body, cpioMaxName))
		if readErr != nil {
			return readErr
		}
		err = e.link(name, string(target), false)
	default:
		err = fmt.Errorf("%w: %q", ErrUnsafeType, name)
	}
	if err != nil {
		return err
	}
	if _, err := io.Copy(io.Discard, body); err != nil {
		return err
	}
	return skipPadding(reader, size)
}

func (e *extractor) cpioArchive(reader io.Reader) error {
	header := make([]byte, cpioHeaderBytes)
	for {
		if _, err := io.ReadFull(reader, header); err != nil {
			return fmt.Errorf("%w: truncated cpio", ErrBadPackage)
		}
		if !looksLikeCpio(header) {
			return fmt.Errorf("%w: bad cpio header", ErrBadPackage)
		}
		mode, err := cpioField(header, 1)
		if err != nil {
			return err
		}
		size, err := cpioField(header, 6)
		if err != nil {
			return err
		}
		nameBytes, err := cpioField(header, 11)
		if err != nil {
			return err
		}
		if nameBytes < 1 || nameBytes > cpioMaxName {
			return fmt.Errorf("%w: bad cpio name length", ErrBadPackage)
		}
		rawName := make([]byte, nameBytes)
		if _, err := io.ReadFull(reader, rawName); err != nil {
			return fmt.Errorf("%w: truncated cpio", ErrBadPackage)
		}
		if err := skipPadding(reader, cpioHeaderBytes+nameBytes); err != nil {
			return err
		}
		name := string(bytes.TrimRight(rawName, "\x00"))
		if name == cpioTrailer {
			return nil
		}
		if err := e.cpioEntry(reader, name, mode, size); err != nil {
			return err
		}
	}
}
