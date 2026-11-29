package main

import (
	"encoding/binary"
	"errors"
	"math"
	"regexp"
	"strconv"
	"unicode/utf16"
)

const (
	axmlFileType       = 0x0003
	axmlStringPoolType = 0x0001
	axmlResourceMap    = 0x0180
	axmlStartElement   = 0x0102
	axmlUTF8Flag       = 1 << 8
	axmlNoIndex        = 0xffffffff
	axmlTypeString     = 0x03
	axmlTypeDecimal    = 0x10
	axmlTypeHex        = 0x11
	axmlAttributeBytes = 20
	axmlMaxBytes       = 8 << 20
	axmlMaxStrings     = 200000
	axmlMaxStringBytes = 1024
	versionCodeID      = 0x0101021b
	versionNameID      = 0x0101021c
	packageNameBytes   = 255
	versionNameRunes   = 64
)

var ErrBadManifest = errors.New("malformed Android manifest")

var packageName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)

type AndroidManifest struct {
	Package     string `json:"package"`
	VersionName string `json:"version_name"`
	VersionCode int64  `json:"version_code"`
}

type stringPool struct {
	data    []byte
	offsets []uint32
	start   int
	utf8    bool
}

func (p stringPool) at(index uint32) string {
	if int64(index) >= int64(len(p.offsets)) {
		return ""
	}
	at := p.start + int(p.offsets[index])
	if at < 0 || at+2 > len(p.data) {
		return ""
	}
	if p.utf8 {
		skip := func() bool {
			if at >= len(p.data) {
				return false
			}
			if p.data[at]&0x80 != 0 {
				at++
			}
			at++
			return at <= len(p.data)
		}
		if !skip() || at >= len(p.data) {
			return ""
		}
		size := int(p.data[at])
		if size&0x80 != 0 {
			if at+1 >= len(p.data) {
				return ""
			}
			size = (size&0x7f)<<8 | int(p.data[at+1])
			at++
		}
		at++
		if size > axmlMaxStringBytes || at+size > len(p.data) {
			return ""
		}
		return string(p.data[at : at+size])
	}
	size := int(binary.LittleEndian.Uint16(p.data[at:]))
	at += 2
	if size&0x8000 != 0 {
		if at+2 > len(p.data) {
			return ""
		}
		size = (size&0x7fff)<<16 | int(binary.LittleEndian.Uint16(p.data[at:]))
		at += 2
	}
	if size > axmlMaxStringBytes || at+size*2 > len(p.data) {
		return ""
	}
	units := make([]uint16, size)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(p.data[at+i*2:])
	}
	return string(utf16.Decode(units))
}

func readStringPool(chunk []byte) (stringPool, error) {
	if len(chunk) < 28 {
		return stringPool{}, ErrBadManifest
	}
	count := binary.LittleEndian.Uint32(chunk[8:])
	flags := binary.LittleEndian.Uint32(chunk[16:])
	start := binary.LittleEndian.Uint32(chunk[20:])
	headerBytes := int(binary.LittleEndian.Uint16(chunk[2:]))
	if count > axmlMaxStrings || headerBytes < 28 || int64(headerBytes)+int64(count)*4 > int64(len(chunk)) || int64(start) > int64(len(chunk)) {
		return stringPool{}, ErrBadManifest
	}
	offsets := make([]uint32, count)
	for i := range offsets {
		offsets[i] = binary.LittleEndian.Uint32(chunk[headerBytes+i*4:])
	}
	return stringPool{data: chunk, offsets: offsets, start: int(start), utf8: flags&axmlUTF8Flag != 0}, nil
}

func ParseAndroidManifest(data []byte) (AndroidManifest, error) {
	if len(data) < 8 || len(data) > axmlMaxBytes || binary.LittleEndian.Uint16(data) != axmlFileType {
		return AndroidManifest{}, ErrBadManifest
	}
	var pool stringPool
	var resources []uint32
	havePool := false
	for at := int(binary.LittleEndian.Uint16(data[2:])); at+8 <= len(data); {
		kind := binary.LittleEndian.Uint16(data[at:])
		headerBytes := int(binary.LittleEndian.Uint16(data[at+2:]))
		size := int64(binary.LittleEndian.Uint32(data[at+4:]))
		if size < 8 || int64(headerBytes) > size || int64(at)+size > int64(len(data)) {
			return AndroidManifest{}, ErrBadManifest
		}
		chunk := data[at : at+int(size)]
		switch kind {
		case axmlStringPoolType:
			found, err := readStringPool(chunk)
			if err != nil {
				return AndroidManifest{}, err
			}
			pool, havePool = found, true
		case axmlResourceMap:
			for offset := headerBytes; offset+4 <= len(chunk); offset += 4 {
				resources = append(resources, binary.LittleEndian.Uint32(chunk[offset:]))
			}
		case axmlStartElement:
			if !havePool {
				return AndroidManifest{}, ErrBadManifest
			}
			return readManifestElement(chunk, headerBytes, pool, resources)
		}
		at += int(size)
	}
	return AndroidManifest{}, ErrBadManifest
}

func readManifestElement(chunk []byte, headerBytes int, pool stringPool, resources []uint32) (AndroidManifest, error) {
	if headerBytes+20 > len(chunk) {
		return AndroidManifest{}, ErrBadManifest
	}
	body := chunk[headerBytes:]
	if pool.at(binary.LittleEndian.Uint32(body[4:])) != "manifest" {
		return AndroidManifest{}, ErrBadManifest
	}
	first := int(binary.LittleEndian.Uint16(body[8:]))
	each := int(binary.LittleEndian.Uint16(body[10:]))
	count := int(binary.LittleEndian.Uint16(body[12:]))
	if each < axmlAttributeBytes || first+each*count > len(body) {
		return AndroidManifest{}, ErrBadManifest
	}
	var found AndroidManifest
	seen := map[string]bool{}
	for i := range count {
		attribute := body[first+i*each:]
		namespace := binary.LittleEndian.Uint32(attribute)
		name := binary.LittleEndian.Uint32(attribute[4:])
		raw := binary.LittleEndian.Uint32(attribute[8:])
		kind := attribute[15]
		value := binary.LittleEndian.Uint32(attribute[16:])
		text := func() string {
			if kind == axmlTypeString {
				return pool.at(value)
			}
			if raw != axmlNoIndex {
				return pool.at(raw)
			}
			return ""
		}
		resource := uint32(0)
		if int64(name) < int64(len(resources)) {
			resource = resources[name]
		}
		switch {
		case namespace == axmlNoIndex && pool.at(name) == "package":
			if !seen["package"] {
				found.Package, seen["package"] = text(), true
			}
		case resource == versionNameID:
			if !seen["name"] {
				found.VersionName, seen["name"] = clip(plain(text()), versionNameRunes), true
			}
		case resource == versionCodeID:
			if seen["code"] {
				continue
			}
			seen["code"] = true
			if kind == axmlTypeDecimal || kind == axmlTypeHex {
				if value <= math.MaxInt32 {
					found.VersionCode = int64(value)
				}
			} else if parsed, err := strconv.ParseInt(text(), 10, 32); err == nil && parsed >= 0 {
				found.VersionCode = parsed
			}
		}
	}
	if len(found.Package) > packageNameBytes || !packageName.MatchString(found.Package) {
		return AndroidManifest{}, ErrBadManifest
	}
	return found, nil
}
