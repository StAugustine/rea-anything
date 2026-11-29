package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode/utf16"
)

const (
	hfsHeaderOffset     = 1024
	hfsHeaderBytes      = 512
	hfsForkBytes        = 80
	hfsInlineExtents    = 8
	hfsNodeDescriptor   = 14
	hfsLeafNode         = -1
	hfsHeaderNode       = 1
	hfsRootParent       = 1
	hfsRootFolder       = 2
	hfsFolderRecord     = 1
	hfsFileRecord       = 2
	hfsFolderBytes      = 88
	hfsFileBytes        = 248
	hfsDataFork         = 0x00
	hfsResourceFork     = 0xff
	hfsCompressedFlag   = 0x20
	hfsModeTypeMask     = 0xf000
	hfsModeSymlink      = 0xa000
	hfsModeRegular      = 0x8000
	hfsModeFolder       = 0x4000
	hfsInlineAttribute  = 0x10
	hfsMaxNodeBytes     = 32 << 10
	hfsMinNodeBytes     = 512
	hfsMaxCatalogBytes  = 32 << 20
	hfsMaxExtentsBytes  = 8 << 20
	hfsMaxAttrTreeBytes = 32 << 20
	hfsMaxSpans         = 1 << 16
	hfsMaxPackedBlock   = hfsCompressedBlock + 4096
	hfsMaxInlineBytes   = 1 << 20
	hfsHardLinkType     = "hlnkhfs+"
	hfsMaxNameUnits     = 255
	hfsMaxExtentRecords = 1 << 16
	hfsMaxLinkBytes     = 4096
	hfsMaxAttrBytes     = 64 << 10
	hfsCompressionAttr  = "com.apple.decmpfs"
	hfsCompressionMagic = "fpmc"
	hfsCompressedHead   = 16
	hfsStoredInline     = 1
	hfsZlibInline       = 3
	hfsZlibInFork       = 4
	hfsLZVNInline       = 7
	hfsLZVNInFork       = 8
	hfsCompressedBlock  = 64 << 10
	hfsMaxBlockTable    = 1 << 20
)

var ErrBadVolume = errors.New("malformed volume in the disk image")

type hfsExtent struct {
	start uint32
	count uint32
}

type hfsFork struct {
	size    int64
	blocks  uint32
	extents []hfsExtent
}

type hfsEntry struct {
	id         uint32
	parent     uint32
	name       string
	folder     bool
	mode       uint16
	compressed bool
	hardLink   bool
	data       hfsFork
	resource   hfsFork
}

type hfsOverflowKey struct {
	file uint32
	fork uint8
}

type hfsVolume struct {
	limits    Limits
	source    io.ReaderAt
	size      int64
	blockSize int64
	blocks    int64
	overflow  map[hfsOverflowKey][]hfsOverflow
	packed    map[uint32][]byte
}

type hfsOverflow struct {
	start   uint32
	extents []hfsExtent
}

func readFork(raw []byte) hfsFork {
	fork := hfsFork{size: int64(binary.BigEndian.Uint64(raw)), blocks: binary.BigEndian.Uint32(raw[12:])}
	for i := range hfsInlineExtents {
		extent := hfsExtent{start: binary.BigEndian.Uint32(raw[16+i*8:]), count: binary.BigEndian.Uint32(raw[20+i*8:])}
		if extent.count > 0 {
			fork.extents = append(fork.extents, extent)
		}
	}
	return fork
}

func (v *hfsVolume) spans(fork hfsFork, file uint32, kind uint8) ([]hfsExtent, error) {
	if fork.size < 0 || fork.size > v.size {
		return nil, fmt.Errorf("%w: a fork of %d bytes in a %d byte volume", ErrBadVolume, fork.size, v.size)
	}
	needed := (fork.size + v.blockSize - 1) / v.blockSize
	spans := append([]hfsExtent{}, fork.extents...)
	covered := int64(0)
	for _, extent := range spans {
		covered += int64(extent.count)
	}
	more := v.overflow[hfsOverflowKey{file: file, fork: kind}]
	for covered < needed {
		at := sort.Search(len(more), func(i int) bool { return int64(more[i].start) >= covered })
		if at == len(more) || int64(more[at].start) != covered {
			return nil, fmt.Errorf("%w: file %d is missing extents after block %d", ErrBadVolume, file, covered)
		}
		if len(more[at].extents) == 0 || len(spans) > hfsMaxSpans {
			return nil, fmt.Errorf("%w: file %d has an extent record that adds nothing", ErrBadVolume, file)
		}
		for _, extent := range more[at].extents {
			spans = append(spans, extent)
			covered += int64(extent.count)
		}
	}
	for _, extent := range spans {
		if int64(extent.start)+int64(extent.count) > v.blocks {
			return nil, fmt.Errorf("%w: file %d has an extent outside the volume", ErrBadVolume, file)
		}
	}
	return spans, nil
}

type hfsReader struct {
	volume *hfsVolume
	spans  []hfsExtent
	left   int64
	within int64
}

func (r *hfsReader) Read(target []byte) (int, error) {
	if r.left == 0 {
		return 0, io.EOF
	}
	for len(r.spans) > 0 && r.within >= int64(r.spans[0].count)*r.volume.blockSize {
		r.spans, r.within = r.spans[1:], 0
	}
	if len(r.spans) == 0 {
		return 0, fmt.Errorf("%w: a file ends before its stated size", ErrBadVolume)
	}
	span := r.spans[0]
	want := min(int64(len(target)), r.left, int64(span.count)*r.volume.blockSize-r.within)
	read, err := r.volume.source.ReadAt(target[:want], int64(span.start)*r.volume.blockSize+r.within)
	r.within += int64(read)
	r.left -= int64(read)
	if err != nil && (!errors.Is(err, io.EOF) || int64(read) < want) {
		return read, errors.Join(ErrBadVolume, err)
	}
	return read, nil
}

func (v *hfsVolume) open(fork hfsFork, file uint32, kind uint8) (io.Reader, error) {
	spans, err := v.spans(fork, file, kind)
	if err != nil {
		return nil, err
	}
	return &hfsReader{volume: v, spans: spans, left: fork.size}, nil
}

func (v *hfsVolume) readAll(fork hfsFork, file uint32, kind uint8, most int64) ([]byte, error) {
	if fork.size > most {
		return nil, fmt.Errorf("%w: a %d byte structure where at most %d are accepted", ErrBadVolume, fork.size, most)
	}
	reader, err := v.open(fork, file, kind)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(reader)
}

type hfsForkAt struct {
	volume *hfsVolume
	spans  []hfsExtent
	size   int64
}

func (f *hfsForkAt) read(target []byte, offset int64) error {
	if offset < 0 || offset+int64(len(target)) > f.size {
		return fmt.Errorf("%w: a read outside a fork", ErrBadVolume)
	}
	read := 0
	skip := offset
	for _, span := range f.spans {
		length := int64(span.count) * f.volume.blockSize
		if skip >= length {
			skip -= length
			continue
		}
		want := min(int64(len(target)-read), length-skip)
		if _, err := f.volume.source.ReadAt(target[read:read+int(want)], int64(span.start)*f.volume.blockSize+skip); err != nil {
			return errors.Join(ErrBadVolume, err)
		}
		read += int(want)
		skip = 0
		if read == len(target) {
			return nil
		}
	}
	if read == len(target) {
		return nil
	}
	return fmt.Errorf("%w: a fork ends before its stated size", ErrBadVolume)
}

type hfsTree struct {
	data     []byte
	nodeSize int64
	first    uint32
	nodes    int64
}

func (v *hfsVolume) tree(fork hfsFork, file uint32, most int64) (*hfsTree, error) {
	if fork.size == 0 {
		return nil, nil
	}
	data, err := v.readAll(fork, file, hfsDataFork, most)
	if err != nil {
		return nil, err
	}
	if len(data) < hfsMinNodeBytes || int8(data[8]) != hfsHeaderNode {
		return nil, fmt.Errorf("%w: a tree without a header node", ErrBadVolume)
	}
	tree := &hfsTree{data: data, first: binary.BigEndian.Uint32(data[hfsNodeDescriptor+10:]), nodeSize: int64(binary.BigEndian.Uint16(data[hfsNodeDescriptor+18:]))}
	if tree.nodeSize < hfsMinNodeBytes || tree.nodeSize > hfsMaxNodeBytes || tree.nodeSize&(tree.nodeSize-1) != 0 {
		return nil, fmt.Errorf("%w: node size %d", ErrBadVolume, tree.nodeSize)
	}
	tree.nodes = int64(len(data)) / tree.nodeSize
	return tree, nil
}

func (t *hfsTree) leaves(visit func(record []byte) error) error {
	if t == nil {
		return nil
	}
	visited := make([]bool, t.nodes)
	for index := t.first; index != 0; {
		if int64(index) >= t.nodes {
			return fmt.Errorf("%w: node %d of %d", ErrBadVolume, index, t.nodes)
		}
		if visited[index] {
			return fmt.Errorf("%w: the leaf chain loops", ErrBadVolume)
		}
		visited[index] = true
		node := t.data[int64(index)*t.nodeSize : int64(index+1)*t.nodeSize]
		if int8(node[8]) != hfsLeafNode {
			return fmt.Errorf("%w: node %d in the leaf chain is not a leaf", ErrBadVolume, index)
		}
		records := int(binary.BigEndian.Uint16(node[10:]))
		if int64(records+1)*2 > t.nodeSize-hfsNodeDescriptor {
			return fmt.Errorf("%w: node %d claims %d records", ErrBadVolume, index, records)
		}
		for i := range records {
			start := int64(binary.BigEndian.Uint16(node[t.nodeSize-int64(i+1)*2:]))
			end := int64(binary.BigEndian.Uint16(node[t.nodeSize-int64(i+2)*2:]))
			if start < hfsNodeDescriptor || end < start || end > t.nodeSize-int64(records+1)*2 {
				return fmt.Errorf("%w: record %d of node %d is out of bounds", ErrBadVolume, i, index)
			}
			if err := visit(node[start:end]); err != nil {
				return err
			}
		}
		index = binary.BigEndian.Uint32(node)
	}
	return nil
}

func keyed(record []byte, minimum int) (key, data []byte, ok bool) {
	if len(record) < 2 {
		return nil, nil, false
	}
	length := int(binary.BigEndian.Uint16(record))
	if length < minimum || 2+length > len(record) {
		return nil, nil, false
	}
	next := 2 + length
	next += next % 2
	if next > len(record) {
		return nil, nil, false
	}
	return record[2 : 2+length], record[next:], true
}

func hfsName(raw []byte) (string, bool) {
	if len(raw) < 2 {
		return "", false
	}
	units := int(binary.BigEndian.Uint16(raw))
	if units > hfsMaxNameUnits || 2+units*2 > len(raw) {
		return "", false
	}
	decoded := make([]uint16, units)
	for i := range decoded {
		decoded[i] = binary.BigEndian.Uint16(raw[2+i*2:])
	}
	return strings.ReplaceAll(string(utf16.Decode(decoded)), "/", "_"), true
}

func openHFS(source io.ReaderAt, size int64, limits Limits) (*hfsVolume, []hfsEntry, error) {
	header := make([]byte, hfsHeaderBytes)
	if size < hfsHeaderOffset+hfsHeaderBytes {
		return nil, nil, fmt.Errorf("%w: too small", ErrBadVolume)
	}
	if _, err := source.ReadAt(header, hfsHeaderOffset); err != nil {
		return nil, nil, errors.Join(ErrBadVolume, err)
	}
	if signature := string(header[:2]); signature != "H+" && signature != "HX" {
		return nil, nil, fmt.Errorf("%w: no volume signature", ErrBadVolume)
	}
	volume := &hfsVolume{limits: limits, source: source, size: size, blockSize: int64(binary.BigEndian.Uint32(header[40:])), blocks: int64(binary.BigEndian.Uint32(header[44:])), overflow: map[hfsOverflowKey][]hfsOverflow{}, packed: map[uint32][]byte{}}
	if volume.blockSize < 512 || volume.blockSize > 1<<20 || volume.blockSize&(volume.blockSize-1) != 0 || volume.blocks*volume.blockSize > size {
		return nil, nil, fmt.Errorf("%w: %d blocks of %d bytes in %d", ErrBadVolume, volume.blocks, volume.blockSize, size)
	}
	if err := volume.readOverflow(readFork(header[192:])); err != nil {
		return nil, nil, err
	}
	if err := volume.readAttributes(readFork(header[352:])); err != nil {
		return nil, nil, err
	}
	entries, err := volume.readCatalog(readFork(header[272:]))
	return volume, entries, err
}

func (v *hfsVolume) readOverflow(fork hfsFork) error {
	tree, err := v.tree(fork, 3, hfsMaxExtentsBytes)
	if err != nil {
		return err
	}
	records := 0
	err = tree.leaves(func(record []byte) error {
		key, data, ok := keyed(record, 10)
		if !ok || len(data) < hfsInlineExtents*8 {
			return fmt.Errorf("%w: extent record", ErrBadVolume)
		}
		records++
		if records > hfsMaxExtentRecords {
			return fmt.Errorf("%w: more than %d extent records", ErrBadVolume, hfsMaxExtentRecords)
		}
		entry := hfsOverflow{start: binary.BigEndian.Uint32(key[6:])}
		for i := range hfsInlineExtents {
			extent := hfsExtent{start: binary.BigEndian.Uint32(data[i*8:]), count: binary.BigEndian.Uint32(data[i*8+4:])}
			if extent.count > 0 {
				entry.extents = append(entry.extents, extent)
			}
		}
		id := hfsOverflowKey{file: binary.BigEndian.Uint32(key[2:]), fork: key[0]}
		v.overflow[id] = append(v.overflow[id], entry)
		return nil
	})
	for id := range v.overflow {
		sort.Slice(v.overflow[id], func(a, b int) bool { return v.overflow[id][a].start < v.overflow[id][b].start })
	}
	return err
}

func (v *hfsVolume) readAttributes(fork hfsFork) error {
	tree, err := v.tree(fork, 8, hfsMaxAttrTreeBytes)
	if err != nil {
		return err
	}
	kept := 0
	return tree.leaves(func(record []byte) error {
		key, data, ok := keyed(record, 12)
		if !ok {
			return fmt.Errorf("%w: attribute record", ErrBadVolume)
		}
		name, named := hfsName(key[10:])
		if !named || name != hfsCompressionAttr || len(data) < 16 || binary.BigEndian.Uint32(data) != hfsInlineAttribute {
			return nil
		}
		length := int64(binary.BigEndian.Uint32(data[12:]))
		if length > hfsMaxAttrBytes || 16+length > int64(len(data)) {
			return fmt.Errorf("%w: compression attribute of %d bytes", ErrBadVolume, length)
		}
		kept++
		if kept > v.limits.MaxFiles {
			return fmt.Errorf("%w: more than %d compressed files", ErrTooManyFiles, v.limits.MaxFiles)
		}
		v.packed[binary.BigEndian.Uint32(key[2:])] = bytes.Clone(data[16 : 16+length])
		return nil
	})
}

func (v *hfsVolume) readCatalog(fork hfsFork) ([]hfsEntry, error) {
	tree, err := v.tree(fork, 4, hfsMaxCatalogBytes)
	if err != nil {
		return nil, err
	}
	if tree == nil {
		return nil, fmt.Errorf("%w: no catalog", ErrBadVolume)
	}
	var entries []hfsEntry
	err = tree.leaves(func(record []byte) error {
		key, data, ok := keyed(record, 6)
		if !ok || len(data) < 2 {
			return fmt.Errorf("%w: catalog record", ErrBadVolume)
		}
		kind := int16(binary.BigEndian.Uint16(data))
		if kind != hfsFolderRecord && kind != hfsFileRecord {
			return nil
		}
		name, named := hfsName(key[4:])
		if !named {
			return fmt.Errorf("%w: catalog name", ErrBadVolume)
		}
		entry := hfsEntry{parent: binary.BigEndian.Uint32(key), name: name, folder: kind == hfsFolderRecord}
		switch {
		case entry.folder && len(data) >= hfsFolderBytes:
			entry.id, entry.mode = binary.BigEndian.Uint32(data[8:]), binary.BigEndian.Uint16(data[42:])
		case !entry.folder && len(data) >= hfsFileBytes:
			entry.id, entry.mode = binary.BigEndian.Uint32(data[8:]), binary.BigEndian.Uint16(data[42:])
			entry.compressed = data[41]&hfsCompressedFlag != 0
			entry.hardLink = string(data[48:56]) == hfsHardLinkType
			entry.data, entry.resource = readFork(data[88:]), readFork(data[168:])
		default:
			return fmt.Errorf("%w: short catalog record", ErrBadVolume)
		}
		entries = append(entries, entry)
		if len(entries) > v.limits.MaxFiles+1 {
			return fmt.Errorf("%w: more than %d", ErrTooManyFiles, v.limits.MaxFiles)
		}
		return nil
	})
	return entries, err
}

func inflateBlock(block []byte, most int64) ([]byte, error) {
	if len(block) > 0 && block[0]&0x0f == 0x0f {
		return block[1:], nil
	}
	reader, err := zlib.NewReader(bytes.NewReader(block))
	if err != nil {
		return nil, errors.Join(ErrBadVolume, err)
	}
	out, err := io.ReadAll(io.LimitReader(reader, most+1))
	if err != nil || int64(len(out)) > most {
		return nil, errors.Join(ErrBadVolume, err)
	}
	return out, nil
}

func (v *hfsVolume) content(entry hfsEntry) (io.Reader, error) {
	if !entry.compressed {
		return v.open(entry.data, entry.id, hfsDataFork)
	}
	return unpackFile(entry.name, v.packed[entry.id], v.limits.MaxFileBytes, func() (packedFork, error) {
		spans, err := v.spans(entry.resource, entry.id, hfsResourceFork)
		if err != nil {
			return nil, err
		}
		return &hfsForkAt{volume: v, spans: spans, size: entry.resource.size}, nil
	})
}

type packedFork interface {
	read(target []byte, offset int64) error
	length() int64
}

func (f *hfsForkAt) length() int64 {
	return f.size
}

func unpackFile(name string, header []byte, most int64, fork func() (packedFork, error)) (io.Reader, error) {
	if len(header) < hfsCompressedHead || string(header[:4]) != hfsCompressionMagic {
		return nil, fmt.Errorf("%w: %q is marked compressed without a compression header", ErrBadVolume, name)
	}
	kind := binary.LittleEndian.Uint32(header[4:])
	stated := binary.LittleEndian.Uint64(header[8:])
	if stated > uint64(most) {
		return nil, fmt.Errorf("%w: %q unpacks to %d bytes", ErrFileTooLarge, name, stated)
	}
	size := int64(stated)
	body := header[hfsCompressedHead:]
	inline := func(unpack func(block []byte, most int64) ([]byte, error)) (io.Reader, error) {
		if size > hfsMaxInlineBytes {
			return nil, fmt.Errorf("%w: %q states %d bytes inside an attribute", ErrBadVolume, name, size)
		}
		out, err := unpack(body, size)
		if err != nil || int64(len(out)) != size {
			return nil, errors.Join(fmt.Errorf("%w: %q does not unpack to the %d bytes it states", ErrBadVolume, name, size), err)
		}
		return bytes.NewReader(out), nil
	}
	switch kind {
	case hfsStoredInline:
		return inline(func(block []byte, _ int64) ([]byte, error) { return block, nil })
	case hfsZlibInline:
		return inline(inflateBlock)
	case hfsLZVNInline:
		return inline(lzvnBlock)
	case hfsZlibInFork, hfsLZVNInFork:
		source, err := fork()
		if err != nil {
			return nil, err
		}
		if kind == hfsZlibInFork {
			return forkBlocks(name, source, size)
		}
		return forkOffsets(name, source, size)
	}
	return nil, fmt.Errorf("%w: file compression type %d", ErrImageCompression, kind)
}

func lzvnBlock(block []byte, most int64) ([]byte, error) {
	if len(block) > 0 && block[0] == lzvnEnd {
		return block[1:], nil
	}
	out, err := lzvnDecode(make([]byte, 0, most), block, int(most))
	if err != nil {
		return nil, errors.Join(ErrBadVolume, err)
	}
	return out, nil
}

func forkBlocks(name string, fork packedFork, size int64) (io.Reader, error) {
	head := make([]byte, 4)
	if err := fork.read(head, 0); err != nil {
		return nil, err
	}
	base := int64(binary.BigEndian.Uint32(head)) + 4
	count := (size + hfsCompressedBlock - 1) / hfsCompressedBlock
	if base < 4 || base+4+count*8 > fork.length() {
		return nil, fmt.Errorf("%w: resource fork of %q", ErrBadVolume, name)
	}
	table := make([]byte, 4+count*8)
	if err := fork.read(table, base); err != nil {
		return nil, err
	}
	if int64(binary.LittleEndian.Uint32(table)) != count {
		return nil, fmt.Errorf("%w: %q states %d bytes but lists %d compressed blocks", ErrBadVolume, name, size, binary.LittleEndian.Uint32(table))
	}
	blocks := make([]packedBlock, count)
	for i := range blocks {
		blocks[i] = packedBlock{offset: base + int64(binary.LittleEndian.Uint32(table[4+8*i:])), length: int64(binary.LittleEndian.Uint32(table[8+8*i:]))}
	}
	return &blockReader{fork: fork, blocks: blocks, left: size, name: name, unpack: inflateBlock}, nil
}

func forkOffsets(name string, fork packedFork, size int64) (io.Reader, error) {
	count := (size + hfsCompressedBlock - 1) / hfsCompressedBlock
	if (count+1)*4 > fork.length() {
		return nil, fmt.Errorf("%w: resource fork of %q", ErrBadVolume, name)
	}
	table := make([]byte, (count+1)*4)
	if err := fork.read(table, 0); err != nil {
		return nil, err
	}
	if int64(binary.LittleEndian.Uint32(table)) != int64(len(table)) {
		return nil, fmt.Errorf("%w: %q states %d bytes but its block table says otherwise", ErrBadVolume, name, size)
	}
	blocks := make([]packedBlock, count)
	for i := range blocks {
		start := int64(binary.LittleEndian.Uint32(table[4*i:]))
		blocks[i] = packedBlock{offset: start, length: int64(binary.LittleEndian.Uint32(table[4*i+4:])) - start}
	}
	return &blockReader{fork: fork, blocks: blocks, left: size, name: name, unpack: lzvnBlock}, nil
}

type packedBlock struct {
	offset int64
	length int64
}

type blockReader struct {
	fork    packedFork
	blocks  []packedBlock
	left    int64
	name    string
	unpack  func(block []byte, most int64) ([]byte, error)
	current *bytes.Reader
}

func (b *blockReader) Read(target []byte) (int, error) {
	for b.current == nil || b.current.Len() == 0 {
		if b.left == 0 {
			return 0, io.EOF
		}
		if len(b.blocks) == 0 {
			return 0, fmt.Errorf("%w: %q ends before its stated size", ErrBadVolume, b.name)
		}
		block := b.blocks[0]
		b.blocks = b.blocks[1:]
		if block.length <= 0 || block.length > hfsMaxPackedBlock {
			return 0, fmt.Errorf("%w: a compressed block of %d bytes in %q", ErrBadVolume, block.length, b.name)
		}
		packed := make([]byte, block.length)
		if err := b.fork.read(packed, block.offset); err != nil {
			return 0, err
		}
		want := min(b.left, hfsCompressedBlock)
		out, err := b.unpack(packed, want)
		if err != nil || int64(len(out)) != want {
			return 0, errors.Join(fmt.Errorf("%w: a block of %q does not unpack to %d bytes", ErrBadVolume, b.name, want), err)
		}
		b.left -= want
		b.current = bytes.NewReader(out)
	}
	return b.current.Read(target)
}
