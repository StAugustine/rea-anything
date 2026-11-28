package main

import (
	"errors"
	"fmt"
	"io"

	"github.com/ulikunitz/xz"
)

const (
	FormatXZ = "xz"

	xzMagic            = "\xfd7zXZ\x00"
	xzStreamHeaderSize = 12
	xzFilterLZMA2      = 0x21
	xzMaxFilters       = 4
	xzMaxDictionary    = 128 << 20
	xzHugeDictionary   = 40
)

var ErrDictionaryTooLarge = errors.New("xz stream asks for more decompression memory than allowed")

func looksLikeXZ(head []byte) bool {
	return len(head) >= len(xzMagic) && string(head[:len(xzMagic)]) == xzMagic
}

func xzVarint(data []byte) (value uint64, used int, ok bool) {
	for used < len(data) && used < 9 {
		b := data[used]
		value |= uint64(b&0x7f) << (7 * used)
		used++
		if b&0x80 == 0 {
			return value, used, true
		}
	}
	return 0, 0, false
}

func xzDictionarySize(code byte) uint64 {
	if code >= xzHugeDictionary {
		return 1 << 32
	}
	return uint64(2|(code&1)) << (uint(code)/2 + 11)
}

func firstBlockDictionary(head []byte) (uint64, error) {
	if len(head) < xzStreamHeaderSize+2 {
		return 0, fmt.Errorf("read xz: truncated header")
	}
	block := head[xzStreamHeaderSize:]
	size := (int(block[0]) + 1) * 4
	if block[0] == 0 || size > len(block) {
		return 0, fmt.Errorf("read xz: malformed block header")
	}
	block = block[:size]
	flags, at := block[1], 2
	for _, present := range []bool{flags&0x40 != 0, flags&0x80 != 0} {
		if !present {
			continue
		}
		_, used, ok := xzVarint(block[at:])
		if !ok {
			return 0, fmt.Errorf("read xz: malformed block header")
		}
		at += used
	}
	filters := int(flags&0x03) + 1
	if filters > xzMaxFilters {
		return 0, fmt.Errorf("read xz: malformed block header")
	}
	for i := 0; i < filters; i++ {
		id, used, ok := xzVarint(block[at:])
		if !ok {
			return 0, fmt.Errorf("read xz: malformed block header")
		}
		at += used
		length, used, ok := xzVarint(block[at:])
		if !ok || length > uint64(len(block)-at-used) {
			return 0, fmt.Errorf("read xz: malformed block header")
		}
		at += used
		if id == xzFilterLZMA2 {
			if length != 1 {
				return 0, fmt.Errorf("read xz: malformed block header")
			}
			return xzDictionarySize(block[at]), nil
		}
		at += int(length)
	}
	return 0, fmt.Errorf("read xz: no LZMA2 filter in the first block")
}

func xzReader(source io.Reader, head []byte) (io.Reader, error) {
	dictionary, err := firstBlockDictionary(head)
	if err != nil {
		return nil, err
	}
	if dictionary > xzMaxDictionary {
		return nil, fmt.Errorf("%w: %d bytes, limit %d", ErrDictionaryTooLarge, dictionary, xzMaxDictionary)
	}
	config := xz.ReaderConfig{SingleStream: true}
	reader, err := config.NewReader(source)
	if err != nil {
		return nil, fmt.Errorf("read xz: %w", err)
	}
	return reader, nil
}
