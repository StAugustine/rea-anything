package main

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	lzxFrameBytes        = 32768
	lzxMinMatch          = 2
	lzxLiterals          = 256
	lzxPretreeSymbols    = 20
	lzxAlignedSymbols    = 8
	lzxLengthSymbols     = 249
	lzxBlockVerbatim     = 1
	lzxBlockAligned      = 2
	lzxBlockUncompressed = 3
	lzxMaxCodeBits       = 16
	lzxMinWindowBits     = 15
	lzxMaxWindowBits     = 21
	lzxOffsetSlots       = 51
	lzxCallOpcode        = 0xe8
	lzxTranslatedFrames  = 32768
)

var ErrBadLZX = errors.New("malformed lzx stream")

type lzxBits struct {
	data  []byte
	at    int
	held  uint64
	count uint
}

func (b *lzxBits) read(width uint) (uint32, error) {
	for b.count < width {
		if b.at >= len(b.data) {
			return 0, fmt.Errorf("%w: the bit stream ran out", ErrBadLZX)
		}
		word := uint64(b.data[b.at])
		if b.at+1 < len(b.data) {
			word |= uint64(b.data[b.at+1]) << 8
		}
		b.at += 2
		b.held = b.held<<16 | word
		b.count += 16
	}
	b.count -= width
	return uint32(b.held >> b.count & (1<<width - 1)), nil
}

func (b *lzxBits) align() error {
	if b.count == 0 {
		_, err := b.read(16)
		return err
	}
	b.count = 0
	return nil
}

func (b *lzxBits) raw(count int) ([]byte, error) {
	if b.count != 0 || b.at > len(b.data) || count > len(b.data)-b.at {
		return nil, fmt.Errorf("%w: stored bytes run past the frame", ErrBadLZX)
	}
	out := b.data[b.at : b.at+count]
	b.at += count
	return out, nil
}

type lzxTree struct {
	counts  [lzxMaxCodeBits + 1]uint16
	symbols []uint16
}

func newLZXTree(lengths []uint8) (lzxTree, error) {
	var tree lzxTree
	space := 0
	for _, length := range lengths {
		if length > lzxMaxCodeBits {
			return tree, fmt.Errorf("%w: a code of %d bits", ErrBadLZX, length)
		}
		if length > 0 {
			tree.counts[length]++
			space += 1 << (lzxMaxCodeBits - length)
		}
	}
	if space > 1<<lzxMaxCodeBits {
		return tree, fmt.Errorf("%w: a code table that cannot exist", ErrBadLZX)
	}
	for width := uint8(1); width <= lzxMaxCodeBits; width++ {
		for symbol, length := range lengths {
			if length == width {
				tree.symbols = append(tree.symbols, uint16(symbol))
			}
		}
	}
	return tree, nil
}

func (t *lzxTree) decode(bits *lzxBits) (int, error) {
	code, first, index := 0, 0, 0
	for width := 1; width <= lzxMaxCodeBits; width++ {
		bit, err := bits.read(1)
		if err != nil {
			return 0, err
		}
		code |= int(bit)
		count := int(t.counts[width])
		if code-first < count {
			return int(t.symbols[index+code-first]), nil
		}
		index += count
		first = (first + count) << 1
		code <<= 1
	}
	return 0, fmt.Errorf("%w: a code that is in no table", ErrBadLZX)
}

type lzxDecoder struct {
	window     []byte
	at         int
	written    int64
	recent     [3]uint32
	slots      int
	extra      [lzxOffsetSlots]uint8
	base       [lzxOffsetSlots]uint32
	mainSizes  []uint8
	sizeSizes  [lzxLengthSymbols]uint8
	main       lzxTree
	lengths    lzxTree
	aligned    lzxTree
	kind       uint32
	blockBytes int
	blockLeft  int
	started    bool
	calls      bool
	imageBytes int32
}

func newLZX(windowBits int) (*lzxDecoder, error) {
	if windowBits < lzxMinWindowBits || windowBits > lzxMaxWindowBits {
		return nil, fmt.Errorf("%w: a window of 2^%d bytes", ErrBadLZX, windowBits)
	}
	d := &lzxDecoder{window: make([]byte, 1<<windowBits), recent: [3]uint32{1, 1, 1}, slots: windowBits * 2}
	switch windowBits {
	case 20:
		d.slots = 42
	case 21:
		d.slots = 50
	}
	d.mainSizes = make([]uint8, lzxLiterals+d.slots*8)
	width, start := uint8(0), uint32(0)
	for slot := range lzxOffsetSlots {
		d.extra[slot], d.base[slot] = width, start
		start += 1 << width
		if slot%2 == 1 && slot > 1 && width < 17 {
			width++
		}
	}
	return d, nil
}

func (d *lzxDecoder) sizes(bits *lzxBits, sizes []uint8, first, last int) error {
	var short [lzxPretreeSymbols]uint8
	for i := range short {
		value, err := bits.read(4)
		if err != nil {
			return err
		}
		short[i] = uint8(value)
	}
	tree, err := newLZXTree(short[:])
	if err != nil {
		return err
	}
	for at := first; at < last; {
		symbol, err := tree.decode(bits)
		if err != nil {
			return err
		}
		run, value := 1, uint8(0)
		switch symbol {
		case 17, 18:
			width, least := uint(4), 4
			if symbol == 18 {
				width, least = 5, 20
			}
			more, err := bits.read(width)
			if err != nil {
				return err
			}
			run = int(more) + least
		case 19:
			more, err := bits.read(1)
			if err != nil {
				return err
			}
			run = int(more) + 4
			if symbol, err = tree.decode(bits); err != nil {
				return err
			}
			if symbol > 16 {
				return fmt.Errorf("%w: a repeat of a repeat", ErrBadLZX)
			}
			value = uint8((int(sizes[at]) + 17 - symbol) % 17)
		default:
			value = uint8((int(sizes[at]) + 17 - symbol) % 17)
		}
		if run > last-at {
			return fmt.Errorf("%w: code lengths run past their table", ErrBadLZX)
		}
		for range run {
			sizes[at] = value
			at++
		}
	}
	return nil
}

func (d *lzxDecoder) header(bits *lzxBits) error {
	kind, err := bits.read(3)
	if err != nil {
		return err
	}
	high, err := bits.read(16)
	if err != nil {
		return err
	}
	low, err := bits.read(8)
	if err != nil {
		return err
	}
	d.kind, d.blockBytes = kind, int(high<<8|low)
	d.blockLeft = d.blockBytes
	if d.blockBytes == 0 {
		return fmt.Errorf("%w: an empty block", ErrBadLZX)
	}
	switch kind {
	case lzxBlockUncompressed:
		d.calls = true
		if err := bits.align(); err != nil {
			return err
		}
		raw, err := bits.raw(12)
		if err != nil {
			return err
		}
		for i := range d.recent {
			d.recent[i] = binary.LittleEndian.Uint32(raw[4*i:])
		}
		return nil
	case lzxBlockAligned:
		var short [lzxAlignedSymbols]uint8
		for i := range short {
			value, err := bits.read(3)
			if err != nil {
				return err
			}
			short[i] = uint8(value)
		}
		if d.aligned, err = newLZXTree(short[:]); err != nil {
			return err
		}
	case lzxBlockVerbatim:
	default:
		return fmt.Errorf("%w: block type %d", ErrBadLZX, kind)
	}
	if err := d.sizes(bits, d.mainSizes, 0, lzxLiterals); err != nil {
		return err
	}
	if err := d.sizes(bits, d.mainSizes, lzxLiterals, len(d.mainSizes)); err != nil {
		return err
	}
	if d.main, err = newLZXTree(d.mainSizes); err != nil {
		return err
	}
	if d.mainSizes[lzxCallOpcode] != 0 {
		d.calls = true
	}
	if err := d.sizes(bits, d.sizeSizes[:], 0, lzxLengthSymbols); err != nil {
		return err
	}
	d.lengths, err = newLZXTree(d.sizeSizes[:])
	return err
}

func (d *lzxDecoder) distance(bits *lzxBits, slot int) (uint32, error) {
	switch slot {
	case 0:
		return d.recent[0], nil
	case 1:
		d.recent[0], d.recent[1] = d.recent[1], d.recent[0]
		return d.recent[0], nil
	case 2:
		d.recent[0], d.recent[2] = d.recent[2], d.recent[0]
		return d.recent[0], nil
	}
	width := uint(d.extra[slot])
	distance := d.base[slot] - 2
	switch {
	case slot == 3:
		distance = 1
	case d.kind == lzxBlockAligned && width >= 3:
		if width > 3 {
			more, err := bits.read(width - 3)
			if err != nil {
				return 0, err
			}
			distance += more << 3
		}
		low, err := d.aligned.decode(bits)
		if err != nil {
			return 0, err
		}
		distance += uint32(low)
	default:
		more, err := bits.read(width)
		if err != nil {
			return 0, err
		}
		distance += more
	}
	d.recent[0], d.recent[1], d.recent[2] = distance, d.recent[0], d.recent[1]
	return distance, nil
}

func (d *lzxDecoder) packed(bits *lzxBits, end int) error {
	for d.at < end {
		symbol, err := d.main.decode(bits)
		if err != nil {
			return err
		}
		if symbol < lzxLiterals {
			d.window[d.at] = byte(symbol)
			d.at++
			d.written++
			continue
		}
		symbol -= lzxLiterals
		length := symbol & 7
		if length == 7 {
			more, err := d.lengths.decode(bits)
			if err != nil {
				return err
			}
			length += more
		}
		length += lzxMinMatch
		if symbol>>3 >= d.slots {
			return fmt.Errorf("%w: a match further back than the window", ErrBadLZX)
		}
		distance, err := d.distance(bits, symbol>>3)
		if err != nil {
			return err
		}
		if distance == 0 || int64(distance) > d.written || int(distance) > len(d.window) || length > end-d.at {
			return fmt.Errorf("%w: a match of %d bytes from %d back", ErrBadLZX, length, distance)
		}
		from := d.at - int(distance)
		if from < 0 {
			from += len(d.window)
		}
		for range length {
			d.window[d.at] = d.window[from]
			d.at++
			from++
			if from == len(d.window) {
				from = 0
			}
		}
		d.written += int64(length)
	}
	return nil
}

func (d *lzxDecoder) translate(frame []byte, position int64) {
	if !d.calls || d.imageBytes == 0 || position/lzxFrameBytes >= lzxTranslatedFrames || len(frame) <= 10 {
		return
	}
	place := int32(position)
	for at := 0; at < len(frame)-10; {
		if frame[at] != lzxCallOpcode {
			at++
			place++
			continue
		}
		absolute := int32(binary.LittleEndian.Uint32(frame[at+1:]))
		if absolute >= -place && absolute < d.imageBytes {
			relative := absolute - place
			if absolute < 0 {
				relative = absolute + d.imageBytes
			}
			binary.LittleEndian.PutUint32(frame[at+1:], uint32(relative))
		}
		at += 5
		place += 5
	}
}

func (d *lzxDecoder) frame(packed []byte, size int) ([]byte, error) {
	if size <= 0 || size > lzxFrameBytes {
		return nil, fmt.Errorf("%w: a frame of %d bytes", ErrBadLZX, size)
	}
	bits := &lzxBits{data: packed}
	if !d.started {
		d.started = true
		present, err := bits.read(1)
		if err != nil {
			return nil, err
		}
		if present == 1 {
			high, err := bits.read(16)
			if err != nil {
				return nil, err
			}
			low, err := bits.read(16)
			if err != nil {
				return nil, err
			}
			d.imageBytes = int32(high<<16 | low)
		}
	}
	if d.at+size > len(d.window) {
		d.at = 0
	}
	start, position := d.at, d.written
	for left := size; left > 0; {
		if d.blockLeft == 0 {
			if err := d.header(bits); err != nil {
				return nil, err
			}
		}
		run := min(d.blockLeft, left)
		if d.kind == lzxBlockUncompressed {
			raw, err := bits.raw(run)
			if err != nil {
				return nil, err
			}
			copy(d.window[d.at:], raw)
			d.at += run
			d.written += int64(run)
			if run == d.blockLeft && d.blockBytes%2 == 1 && bits.at < len(bits.data) {
				bits.at++
			}
		} else if err := d.packed(bits, d.at+run); err != nil {
			return nil, err
		}
		left -= run
		d.blockLeft -= run
	}
	out := make([]byte, size)
	copy(out, d.window[start:start+size])
	d.translate(out, position)
	return out, nil
}
