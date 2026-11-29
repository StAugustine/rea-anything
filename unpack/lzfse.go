package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
)

const (
	lzfseBlockEnd       = 0x24787662
	lzfseBlockRaw       = 0x2d787662
	lzfseBlockTables    = 0x31787662
	lzfseBlockPacked    = 0x32787662
	lzfseBlockLZVN      = 0x6e787662
	lzfsePackedHead     = 32
	lzfseMaxLiterals    = 40000
	lzfseMaxMatches     = 10000
	lzfseLengthSymbols  = 20
	lzfseOffsetSymbols  = 64
	lzfseLiteralSymbols = 256
	lzfseLengthStates   = 64
	lzfseOffsetStates   = 256
	lzfseLiteralStates  = 1024
	lzvnEnd             = 0x06
)

var ErrBadLZFSE = errors.New("malformed lzfse stream")

var (
	lzfseFreqBits  = [32]uint8{2, 3, 2, 5, 2, 3, 2, 8, 2, 3, 2, 5, 2, 3, 2, 14, 2, 3, 2, 5, 2, 3, 2, 8, 2, 3, 2, 5, 2, 3, 2, 14}
	lzfseFreqValue = [32]int8{0, 2, 1, 4, 0, 3, 1, -1, 0, 2, 1, 5, 0, 3, 1, -1, 0, 2, 1, 6, 0, 3, 1, -1, 0, 2, 1, 7, 0, 3, 1, -1}

	lzfseLiteralExtra = [lzfseLengthSymbols]uint8{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2, 3, 5, 8}
	lzfseLiteralBase  = [lzfseLengthSymbols]int32{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 20, 28, 60}
	lzfseMatchExtra   = [lzfseLengthSymbols]uint8{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 3, 5, 8, 11}
	lzfseMatchBase    = [lzfseLengthSymbols]int32{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 24, 56, 312}
	lzfseOffsetExtra  = [lzfseOffsetSymbols]uint8{
		0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5, 6, 6, 6, 6, 7, 7, 7, 7,
		8, 8, 8, 8, 9, 9, 9, 9, 10, 10, 10, 10, 11, 11, 11, 11, 12, 12, 12, 12, 13, 13, 13, 13, 14, 14, 14, 14, 15, 15, 15, 15,
	}
	lzfseOffsetBase = [lzfseOffsetSymbols]int32{
		0, 1, 2, 3, 4, 6, 8, 10, 12, 16, 20, 24, 28, 36, 44, 52, 60, 76, 92, 108, 124, 156, 188, 220, 252, 316, 380, 444, 508, 636, 764, 892,
		1020, 1276, 1532, 1788, 2044, 2556, 3068, 3580, 4092, 5116, 6140, 7164, 8188, 10236, 12284, 14332, 16380, 20476, 24572, 28668,
		32764, 40956, 49148, 57340, 65532, 81916, 98300, 114684, 131068, 163836, 196604, 229372,
	}
)

type fseEntry struct {
	bits   uint8
	symbol uint8
	delta  int32
}

type fseValueEntry struct {
	bits  uint8
	extra uint8
	delta int32
	base  int32
}

type backwardBits struct {
	data []byte
	left int
}

func newBackwardBits(data []byte, spare int) (*backwardBits, error) {
	left := 8*len(data) + spare
	if spare > 0 || spare < -7 || left < 0 {
		return nil, fmt.Errorf("%w: bit stream of %d bytes with %d spare bits", ErrBadLZFSE, len(data), spare)
	}
	return &backwardBits{data: data, left: left}, nil
}

func (b *backwardBits) pull(count uint8) (int32, error) {
	if int(count) > b.left {
		return 0, fmt.Errorf("%w: bit stream ran out", ErrBadLZFSE)
	}
	b.left -= int(count)
	first := b.left >> 3
	var window uint64
	if first+8 <= len(b.data) {
		window = binary.LittleEndian.Uint64(b.data[first:])
	} else {
		for i, value := range b.data[first:] {
			window |= uint64(value) << (8 * i)
		}
	}
	return int32((window >> (b.left & 7)) & (1<<count - 1)), nil
}

func fseSpans(frequency uint16, states int) (bits uint8, turn int) {
	bits = uint8(bits32(uint32(frequency)) - bits32(uint32(states)))
	return bits, (2*states)>>bits - int(frequency)
}

func bits32(value uint32) int {
	return bits.LeadingZeros32(value)
}

func fseTable(frequencies []uint16, states int) ([]fseEntry, error) {
	table := make([]fseEntry, states)
	filled := 0
	for symbol, frequency := range frequencies {
		if frequency == 0 {
			continue
		}
		if filled+int(frequency) > states {
			return nil, fmt.Errorf("%w: frequencies add up to more than %d states", ErrBadLZFSE, states)
		}
		width, turn := fseSpans(frequency, states)
		for j := range int(frequency) {
			entry := fseEntry{symbol: uint8(symbol)}
			if j < turn {
				entry.bits = width
				entry.delta = int32((int(frequency)+j)<<width - states)
			} else {
				entry.bits = width - 1
				entry.delta = int32((j - turn) << (width - 1))
			}
			table[filled] = entry
			filled++
		}
	}
	return table, nil
}

func fseValueTable(frequencies []uint16, states int, extra []uint8, base []int32) ([]fseValueEntry, error) {
	plain, err := fseTable(frequencies, states)
	if err != nil {
		return nil, err
	}
	table := make([]fseValueEntry, states)
	for i, entry := range plain {
		table[i] = fseValueEntry{bits: entry.bits + extra[entry.symbol], extra: extra[entry.symbol], delta: entry.delta, base: base[entry.symbol]}
	}
	return table, nil
}

func fseValue(state *int32, table []fseValueEntry, stream *backwardBits) (int, error) {
	if int(*state) >= len(table) {
		return 0, fmt.Errorf("%w: state %d", ErrBadLZFSE, *state)
	}
	entry := table[*state]
	pulled, err := stream.pull(entry.bits)
	if err != nil {
		return 0, err
	}
	*state = entry.delta + pulled>>entry.extra
	return int(entry.base + pulled&(1<<entry.extra-1)), nil
}

func lzfseFrequencies(packed []byte) ([]uint16, error) {
	total := 2*lzfseLengthSymbols + lzfseOffsetSymbols + lzfseLiteralSymbols
	frequencies := make([]uint16, total)
	if len(packed) == 0 {
		return frequencies, nil
	}
	var window uint32
	held := 0
	at := 0
	for i := range frequencies {
		for held+8 <= 32 && at < len(packed) {
			window |= uint32(packed[at]) << held
			held += 8
			at++
		}
		width := int(lzfseFreqBits[window&31])
		if width > held {
			return nil, fmt.Errorf("%w: frequency table ends early", ErrBadLZFSE)
		}
		switch width {
		case 8:
			frequencies[i] = uint16(8 + (window>>4)&0xf)
		case 14:
			frequencies[i] = uint16(24 + (window>>4)&0x3ff)
		default:
			frequencies[i] = uint16(lzfseFreqValue[window&31])
		}
		window >>= width
		held -= width
	}
	return frequencies, nil
}

func appendMatch(out []byte, distance, length int) ([]byte, error) {
	if distance <= 0 || distance > len(out) {
		return nil, fmt.Errorf("%w: a match reaches %d bytes back with %d written", ErrBadLZFSE, distance, len(out))
	}
	for range length {
		out = append(out, out[len(out)-distance])
	}
	return out, nil
}

func lzfsePackedBlock(out, block []byte, most int) ([]byte, int, error) {
	if len(block) < lzfsePackedHead {
		return nil, 0, fmt.Errorf("%w: block header cut short", ErrBadLZFSE)
	}
	raw := int(binary.LittleEndian.Uint32(block[4:]))
	first := binary.LittleEndian.Uint64(block[8:])
	second := binary.LittleEndian.Uint64(block[16:])
	third := binary.LittleEndian.Uint64(block[24:])
	literalCount := int(first & 0xfffff)
	literalBytes := int(first >> 20 & 0xfffff)
	matchCount := int(first >> 40 & 0xfffff)
	literalSpare := int(first>>60&7) - 7
	matchBytes := int(second >> 40 & 0xfffff)
	matchSpare := int(second>>60&7) - 7
	headBytes := int(third & 0xffffffff)
	states := [3]int32{int32(third >> 32 & 0x3ff), int32(third >> 42 & 0x3ff), int32(third >> 52 & 0x3ff)}
	var literalStates [4]int32
	for i := range literalStates {
		literalStates[i] = int32(second >> (10 * i) & 0x3ff)
	}
	used := headBytes + literalBytes + matchBytes
	if headBytes < lzfsePackedHead || used > len(block) || literalCount > lzfseMaxLiterals || literalCount%4 != 0 || matchCount > lzfseMaxMatches ||
		states[0] >= lzfseLengthStates || states[1] >= lzfseLengthStates || states[2] >= lzfseOffsetStates || raw > most-len(out) ||
		raw == 0 || literalCount > raw+3 || matchCount > raw {
		return nil, 0, fmt.Errorf("%w: block header out of range", ErrBadLZFSE)
	}
	frequencies, err := lzfseFrequencies(block[lzfsePackedHead:headBytes])
	if err != nil {
		return nil, 0, err
	}
	lengths, err := fseValueTable(frequencies[:lzfseLengthSymbols], lzfseLengthStates, lzfseLiteralExtra[:], lzfseLiteralBase[:])
	if err != nil {
		return nil, 0, err
	}
	matches, err := fseValueTable(frequencies[lzfseLengthSymbols:2*lzfseLengthSymbols], lzfseLengthStates, lzfseMatchExtra[:], lzfseMatchBase[:])
	if err != nil {
		return nil, 0, err
	}
	offsets, err := fseValueTable(frequencies[2*lzfseLengthSymbols:2*lzfseLengthSymbols+lzfseOffsetSymbols], lzfseOffsetStates, lzfseOffsetExtra[:], lzfseOffsetBase[:])
	if err != nil {
		return nil, 0, err
	}
	symbols, err := fseTable(frequencies[2*lzfseLengthSymbols+lzfseOffsetSymbols:], lzfseLiteralStates)
	if err != nil {
		return nil, 0, err
	}
	stream, err := newBackwardBits(block[headBytes:headBytes+literalBytes], literalSpare)
	if err != nil {
		return nil, 0, err
	}
	literals := make([]byte, literalCount)
	for i := range literals {
		entry := symbols[literalStates[i%4]]
		pulled, err := stream.pull(entry.bits)
		if err != nil {
			return nil, 0, err
		}
		literalStates[i%4] = entry.delta + pulled
		if literalStates[i%4] >= lzfseLiteralStates {
			return nil, 0, fmt.Errorf("%w: literal state out of range", ErrBadLZFSE)
		}
		literals[i] = entry.symbol
	}
	stream, err = newBackwardBits(block[headBytes+literalBytes:used], matchSpare)
	if err != nil {
		return nil, 0, err
	}
	end := len(out) + raw
	distance := 0
	for range matchCount {
		literal, err := fseValue(&states[0], lengths, stream)
		if err != nil {
			return nil, 0, err
		}
		match, err := fseValue(&states[1], matches, stream)
		if err != nil {
			return nil, 0, err
		}
		fresh, err := fseValue(&states[2], offsets, stream)
		if err != nil {
			return nil, 0, err
		}
		if fresh != 0 {
			distance = fresh
		}
		if literal > len(literals) || len(out)+literal+match > end {
			return nil, 0, fmt.Errorf("%w: a block unpacks to more than it states", ErrBadLZFSE)
		}
		out = append(out, literals[:literal]...)
		literals = literals[literal:]
		if match > 0 {
			if out, err = appendMatch(out, distance, match); err != nil {
				return nil, 0, err
			}
		}
	}
	if len(out) != end {
		return nil, 0, fmt.Errorf("%w: a block unpacks to less than it states", ErrBadLZFSE)
	}
	return out, used, nil
}

func lzvnDecode(out, packed []byte, raw int) ([]byte, error) {
	end := len(out) + raw
	at := 0
	distance := 0
	for {
		if at >= len(packed) {
			if len(out) == end {
				return out, nil
			}
			return nil, fmt.Errorf("%w: lzvn stream ends early", ErrBadLZFSE)
		}
		code := packed[at]
		rest := packed[at+1:]
		literal, match, size := 0, 0, 1
		switch {
		case code == lzvnEnd:
			if len(out) != end {
				return nil, fmt.Errorf("%w: lzvn stream unpacks to less than it states", ErrBadLZFSE)
			}
			return out, nil
		case code == 0x0e || code == 0x16:
			at++
			continue
		case code >= 0xe0:
			length := int(code & 0x0f)
			if length == 0 {
				if len(rest) < 1 {
					return nil, fmt.Errorf("%w: lzvn code cut short", ErrBadLZFSE)
				}
				length, size = int(rest[0])+16, 2
			}
			if code >= 0xf0 {
				match = length
			} else {
				literal = length
			}
		case code >= 0xa0 && code <= 0xbf:
			if len(rest) < 2 {
				return nil, fmt.Errorf("%w: lzvn code cut short", ErrBadLZFSE)
			}
			pair := int(binary.LittleEndian.Uint16(rest))
			literal, match, distance, size = int(code>>3)&3, (int(code&7)<<2|pair&3)+3, pair>>2, 3
		case code>>4 == 0x7 || code>>4 == 0xd || (code&7 == 6 && code < 0x40):
			return nil, fmt.Errorf("%w: lzvn code %#x", ErrBadLZFSE, code)
		case code&7 == 7:
			if len(rest) < 2 {
				return nil, fmt.Errorf("%w: lzvn code cut short", ErrBadLZFSE)
			}
			literal, match, distance, size = int(code>>6), (int(code>>3)&7)+3, int(binary.LittleEndian.Uint16(rest)), 3
		case code&7 == 6:
			literal, match = int(code>>6), (int(code>>3)&7)+3
		default:
			if len(rest) < 1 {
				return nil, fmt.Errorf("%w: lzvn code cut short", ErrBadLZFSE)
			}
			literal, match, distance, size = int(code>>6), (int(code>>3)&7)+3, int(code&7)<<8|int(rest[0]), 2
		}
		at += size
		if literal > len(packed)-at || len(out)+literal+match > end {
			return nil, fmt.Errorf("%w: lzvn stream unpacks to more than it states", ErrBadLZFSE)
		}
		out = append(out, packed[at:at+literal]...)
		at += literal
		if match > 0 {
			var err error
			if out, err = appendMatch(out, distance, match); err != nil {
				return nil, err
			}
		}
	}
}

func lzfseDecode(packed []byte, most int) ([]byte, error) {
	out := make([]byte, 0, min(most, 4*len(packed)+64))
	for at := 0; ; {
		if len(packed)-at < 4 {
			return nil, fmt.Errorf("%w: no end marker", ErrBadLZFSE)
		}
		block := packed[at:]
		switch binary.LittleEndian.Uint32(block) {
		case lzfseBlockEnd:
			return out, nil
		case lzfseBlockRaw:
			if len(block) < 8 {
				return nil, fmt.Errorf("%w: block header cut short", ErrBadLZFSE)
			}
			raw := int(binary.LittleEndian.Uint32(block[4:]))
			if raw == 0 || raw > len(block)-8 || raw > most-len(out) {
				return nil, fmt.Errorf("%w: stored block of %d bytes", ErrBadLZFSE, raw)
			}
			out = append(out, block[8:8+raw]...)
			at += 8 + raw
		case lzfseBlockLZVN:
			if len(block) < 12 {
				return nil, fmt.Errorf("%w: block header cut short", ErrBadLZFSE)
			}
			raw := int(binary.LittleEndian.Uint32(block[4:]))
			stored := int(binary.LittleEndian.Uint32(block[8:]))
			if raw == 0 || stored > len(block)-12 || raw > most-len(out) {
				return nil, fmt.Errorf("%w: lzvn block of %d bytes", ErrBadLZFSE, stored)
			}
			var err error
			if out, err = lzvnDecode(out, block[12:12+stored], raw); err != nil {
				return nil, err
			}
			at += 12 + stored
		case lzfseBlockPacked:
			grown, used, err := lzfsePackedBlock(out, block, most)
			if err != nil {
				return nil, err
			}
			out = grown
			at += used
		case lzfseBlockTables:
			return nil, fmt.Errorf("%w: lzfse block with unpacked tables", ErrImageCompression)
		default:
			return nil, fmt.Errorf("%w: unknown block", ErrBadLZFSE)
		}
	}
}
