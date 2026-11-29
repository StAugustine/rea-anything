package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
)

const (
	plistMaxBytes   = 1 << 20
	plistMaxNodes   = 20_000
	plistMaxDepth   = 16
	plistTrailer    = 32
	plistMagic      = "bplist00"
	plistLongCount  = 0x0f
	plistMaxRefSize = 8
)

var ErrBadPlist = errors.New("malformed property list")

type plistBudget struct {
	nodes int
}

func (b *plistBudget) spend(depth int) error {
	b.nodes++
	if b.nodes > plistMaxNodes || depth > plistMaxDepth {
		return fmt.Errorf("%w: too large or too deeply nested", ErrBadPlist)
	}
	return nil
}

type binaryPlist struct {
	data       []byte
	offsets    []uint64
	refSize    int
	objectsEnd uint64
	budget     plistBudget
}

func bigEndian(raw []byte) uint64 {
	var value uint64
	for _, b := range raw {
		value = value<<8 | uint64(b)
	}
	return value
}

func (p *binaryPlist) slice(start, length uint64) ([]byte, error) {
	if start > p.objectsEnd || length > p.objectsEnd-start {
		return nil, fmt.Errorf("%w: object runs past the object area", ErrBadPlist)
	}
	return p.data[start : start+length], nil
}

func (p *binaryPlist) count(at uint64, info byte) (count, next uint64, err error) {
	if info != plistLongCount {
		return uint64(info), at + 1, nil
	}
	marker, err := p.slice(at+1, 1)
	if err != nil {
		return 0, 0, err
	}
	if marker[0]>>4 != 0x1 || marker[0]&0x0f > 3 {
		return 0, 0, fmt.Errorf("%w: bad length", ErrBadPlist)
	}
	width := uint64(1) << (marker[0] & 0x0f)
	raw, err := p.slice(at+2, width)
	if err != nil {
		return 0, 0, err
	}
	return bigEndian(raw), at + 2 + width, nil
}

func (p *binaryPlist) references(at, count uint64) ([]uint64, error) {
	if count > plistMaxNodes {
		return nil, fmt.Errorf("%w: too many entries", ErrBadPlist)
	}
	raw, err := p.slice(at, count*uint64(p.refSize))
	if err != nil {
		return nil, err
	}
	refs := make([]uint64, count)
	for i := range refs {
		refs[i] = bigEndian(raw[i*p.refSize : (i+1)*p.refSize])
	}
	return refs, nil
}

func (p *binaryPlist) object(ref uint64, depth int) (any, error) {
	if err := p.budget.spend(depth); err != nil {
		return nil, err
	}
	if ref >= uint64(len(p.offsets)) {
		return nil, fmt.Errorf("%w: reference to a missing object", ErrBadPlist)
	}
	at := p.offsets[ref]
	head, err := p.slice(at, 1)
	if err != nil {
		return nil, err
	}
	kind, info := head[0]>>4, head[0]&0x0f
	switch kind {
	case 0x0:
		return info == 0x09, nil
	case 0x1:
		if info > 3 {
			return nil, fmt.Errorf("%w: oversized integer", ErrBadPlist)
		}
		raw, err := p.slice(at+1, uint64(1)<<info)
		if err != nil {
			return nil, err
		}
		return int64(bigEndian(raw)), nil
	case 0x2:
		raw, err := p.slice(at+1, uint64(1)<<info)
		if err != nil {
			return nil, err
		}
		switch len(raw) {
		case 4:
			return float64(math.Float32frombits(binary.BigEndian.Uint32(raw))), nil
		case 8:
			return math.Float64frombits(binary.BigEndian.Uint64(raw)), nil
		}
		return nil, fmt.Errorf("%w: odd real size", ErrBadPlist)
	case 0x3, 0x8:
		return nil, nil
	case 0x4, 0x5, 0x6:
		count, next, err := p.count(at, info)
		if err != nil {
			return nil, err
		}
		if kind == 0x6 {
			count *= 2
		}
		raw, err := p.slice(next, count)
		if err != nil {
			return nil, err
		}
		switch kind {
		case 0x4:
			return append([]byte(nil), raw...), nil
		case 0x5:
			return string(raw), nil
		}
		units := make([]uint16, len(raw)/2)
		for i := range units {
			units[i] = binary.BigEndian.Uint16(raw[2*i:])
		}
		return string(utf16.Decode(units)), nil
	case 0xa:
		count, next, err := p.count(at, info)
		if err != nil {
			return nil, err
		}
		refs, err := p.references(next, count)
		if err != nil {
			return nil, err
		}
		items := make([]any, 0, len(refs))
		for _, ref := range refs {
			item, err := p.object(ref, depth+1)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		return items, nil
	case 0xd:
		count, next, err := p.count(at, info)
		if err != nil {
			return nil, err
		}
		refs, err := p.references(next, count*2)
		if err != nil {
			return nil, err
		}
		entries := make(map[string]any, count)
		for i := uint64(0); i < count; i++ {
			key, err := p.object(refs[i], depth+1)
			if err != nil {
				return nil, err
			}
			name, isText := key.(string)
			if !isText {
				return nil, fmt.Errorf("%w: dictionary key is not a string", ErrBadPlist)
			}
			value, err := p.object(refs[count+i], depth+1)
			if err != nil {
				return nil, err
			}
			entries[name] = value
		}
		return entries, nil
	}
	return nil, fmt.Errorf("%w: unknown object type %#x", ErrBadPlist, kind)
}

func parseBinaryPlist(data []byte) (any, error) {
	if len(data) < len(plistMagic)+plistTrailer {
		return nil, fmt.Errorf("%w: truncated", ErrBadPlist)
	}
	trailer := data[len(data)-plistTrailer:]
	offsetSize, refSize := int(trailer[6]), int(trailer[7])
	objects, top, table := binary.BigEndian.Uint64(trailer[8:]), binary.BigEndian.Uint64(trailer[16:]), binary.BigEndian.Uint64(trailer[24:])
	body := uint64(len(data) - plistTrailer)
	if offsetSize < 1 || offsetSize > plistMaxRefSize || refSize < 1 || refSize > plistMaxRefSize || objects == 0 || objects > plistMaxNodes ||
		table < uint64(len(plistMagic)) || table > body || objects*uint64(offsetSize) > body-table || top >= objects {
		return nil, fmt.Errorf("%w: bad trailer", ErrBadPlist)
	}
	parser := &binaryPlist{data: data, refSize: refSize, objectsEnd: table, offsets: make([]uint64, objects)}
	for i := range parser.offsets {
		start := table + uint64(i*offsetSize)
		parser.offsets[i] = bigEndian(data[start : start+uint64(offsetSize)])
	}
	return parser.object(top, 0)
}

type xmlPlist struct {
	decoder *xml.Decoder
	budget  plistBudget
}

func (p *xmlPlist) text() (string, error) {
	var text strings.Builder
	for {
		token, err := p.decoder.Token()
		if err != nil {
			return "", errors.Join(ErrBadPlist, err)
		}
		switch typed := token.(type) {
		case xml.CharData:
			text.Write(typed)
		case xml.EndElement:
			return text.String(), nil
		case xml.StartElement:
			return "", fmt.Errorf("%w: element inside a scalar", ErrBadPlist)
		}
	}
}

func (p *xmlPlist) next() (xml.Token, error) {
	for {
		token, err := p.decoder.Token()
		if err != nil {
			return nil, errors.Join(ErrBadPlist, err)
		}
		switch token.(type) {
		case xml.StartElement, xml.EndElement:
			return token, nil
		}
	}
}

func (p *xmlPlist) value(start xml.StartElement, depth int) (any, error) {
	if err := p.budget.spend(depth); err != nil {
		return nil, err
	}
	switch start.Name.Local {
	case "dict":
		entries := map[string]any{}
		for {
			token, err := p.next()
			if err != nil {
				return nil, err
			}
			keyStart, isStart := token.(xml.StartElement)
			if !isStart {
				return entries, nil
			}
			if keyStart.Name.Local != "key" {
				return nil, fmt.Errorf("%w: dictionary entry without a key", ErrBadPlist)
			}
			key, err := p.text()
			if err != nil {
				return nil, err
			}
			token, err = p.next()
			if err != nil {
				return nil, err
			}
			valueStart, isStart := token.(xml.StartElement)
			if !isStart {
				return nil, fmt.Errorf("%w: key without a value", ErrBadPlist)
			}
			entries[key], err = p.value(valueStart, depth+1)
			if err != nil {
				return nil, err
			}
		}
	case "array":
		items := []any{}
		for {
			token, err := p.next()
			if err != nil {
				return nil, err
			}
			itemStart, isStart := token.(xml.StartElement)
			if !isStart {
				return items, nil
			}
			item, err := p.value(itemStart, depth+1)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
	case "true", "false":
		if _, err := p.text(); err != nil {
			return nil, err
		}
		return start.Name.Local == "true", nil
	}
	text, err := p.text()
	if err != nil {
		return nil, err
	}
	switch start.Name.Local {
	case "string":
		return text, nil
	case "data":
		raw, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(text), ""))
		if err != nil {
			return nil, fmt.Errorf("%w: bad data", ErrBadPlist)
		}
		return raw, nil
	case "integer":
		number, err := strconv.ParseInt(strings.TrimSpace(text), 0, 64)
		if err != nil {
			return nil, fmt.Errorf("%w: bad integer", ErrBadPlist)
		}
		return number, nil
	case "real":
		number, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err != nil {
			return nil, fmt.Errorf("%w: bad real", ErrBadPlist)
		}
		return number, nil
	}
	return nil, nil
}

func parseXMLPlist(data []byte) (any, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.Strict = false
	decoder.Entity = map[string]string{}
	decoder.CharsetReader = func(string, io.Reader) (io.Reader, error) {
		return nil, fmt.Errorf("%w: only UTF-8 is read", ErrBadPlist)
	}
	parser := &xmlPlist{decoder: decoder}
	for {
		token, err := parser.next()
		if err != nil {
			return nil, err
		}
		start, isStart := token.(xml.StartElement)
		if !isStart {
			return nil, fmt.Errorf("%w: no value", ErrBadPlist)
		}
		if start.Name.Local == "plist" {
			continue
		}
		return parser.value(start, 0)
	}
}

func parsePlist(data []byte) (map[string]any, error) {
	if len(data) > plistMaxBytes {
		return nil, fmt.Errorf("%w: larger than %d bytes", ErrBadPlist, plistMaxBytes)
	}
	var root any
	var err error
	if bytes.HasPrefix(data, []byte(plistMagic)) {
		root, err = parseBinaryPlist(data)
	} else {
		root, err = parseXMLPlist(data)
	}
	if err != nil {
		return nil, err
	}
	entries, isDictionary := root.(map[string]any)
	if !isDictionary {
		return nil, fmt.Errorf("%w: the top level is not a dictionary", ErrBadPlist)
	}
	return entries, nil
}
