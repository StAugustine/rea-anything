package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
)

const (
	apfsContainerMagic   = "NXSB"
	apfsVolumeMagic      = "APSB"
	apfsMinBlockBytes    = 4096
	apfsMaxBlockBytes    = 65536
	apfsNodeHead         = 56
	apfsTreeInfoBytes    = 40
	apfsNodeRoot         = 1
	apfsNodeLeaf         = 2
	apfsNodeFixed        = 4
	apfsMaxDepth         = 12
	apfsMaxNodes         = 1 << 16
	apfsMaxMappings      = 1 << 20
	apfsMaxCheckpoints   = 1024
	apfsMaxStreamBytes   = 1 << 40
	apfsMaxRecords       = 1 << 21
	apfsMaxAttrBytes     = 32 << 20
	apfsRecordInode      = 3
	apfsRecordXattr      = 4
	apfsRecordExtent     = 8
	apfsRecordEntry      = 9
	apfsRootParent       = 1
	apfsRootFolder       = 2
	apfsPrivateFolder    = 3
	apfsUnencrypted      = 1
	apfsHashedNames      = 1 | 8
	apfsXattrStream      = 1
	apfsXattrEmbedded    = 2
	apfsFieldStream      = 8
	apfsCompressedFlag   = 0x20
	apfsMappingDeleted   = 1
	apfsIdentifierMask   = 0x0fffffffffffffff
	apfsLengthMask       = 0x00ffffffffffffff
	apfsNameLengthMask   = 0x3ff
	apfsSymlinkAttr      = "com.apple.fs.symlink"
	apfsResourceForkAttr = "com.apple.ResourceFork"
)

type apfsInode struct {
	private uint64
	flags   uint32
	mode    uint16
	size    uint64
}

type apfsAttr struct {
	data   []byte
	stream uint64
	size   uint64
	inline bool
}

type apfsExtent struct {
	logical uint64
	length  uint64
	block   uint64
}

type apfsName struct {
	parent uint64
	child  uint64
	name   string
}

type apfsVolume struct {
	source    io.ReaderAt
	blockSize int64
	blocks    uint64
	limits    Limits
	nodes     int
	records   int
	kept      int
	attrBytes int
	inodes    map[uint64]apfsInode
	attrs     map[uint64]map[string]apfsAttr
	extents   map[uint64][]apfsExtent
	names     []apfsName
}

func (v *apfsVolume) block(address uint64) ([]byte, error) {
	if address == 0 || address >= v.blocks {
		return nil, fmt.Errorf("%w: block %d of %d", ErrBadVolume, address, v.blocks)
	}
	block := make([]byte, v.blockSize)
	if _, err := v.source.ReadAt(block, int64(address)*v.blockSize); err != nil {
		return nil, errors.Join(ErrBadVolume, err)
	}
	return block, nil
}

func (v *apfsVolume) walk(address uint64, level int, resolve func(uint64) (uint64, error), visit func(key, value []byte) error) error {
	v.nodes++
	if v.nodes > apfsMaxNodes {
		return fmt.Errorf("%w: more than %d tree nodes", ErrBadVolume, apfsMaxNodes)
	}
	node, err := v.block(address)
	if err != nil {
		return err
	}
	flags := binary.LittleEndian.Uint16(node[32:])
	depth := int(binary.LittleEndian.Uint16(node[34:]))
	count := int(binary.LittleEndian.Uint32(node[36:]))
	leaf := flags&apfsNodeLeaf != 0
	if (level >= 0 && depth != level) || depth > apfsMaxDepth || leaf != (depth == 0) {
		return fmt.Errorf("%w: tree node at level %d where %d was expected", ErrBadVolume, depth, level)
	}
	tableStart := apfsNodeHead + int(binary.LittleEndian.Uint16(node[40:]))
	keyStart := tableStart + int(binary.LittleEndian.Uint16(node[42:]))
	valueEnd := len(node)
	if flags&apfsNodeRoot != 0 {
		valueEnd -= apfsTreeInfoBytes
	}
	width := 8
	if flags&apfsNodeFixed != 0 {
		width = 4
	}
	if keyStart > valueEnd || count > (keyStart-tableStart)/width {
		return fmt.Errorf("%w: tree node claims %d records", ErrBadVolume, count)
	}
	for i := range count {
		slot := node[tableStart+i*width:]
		keyAt := keyStart + int(binary.LittleEndian.Uint16(slot))
		var keyBytes, valueBack, valueBytes int
		if width == 4 {
			keyBytes, valueBack, valueBytes = 16, int(binary.LittleEndian.Uint16(slot[2:])), 16
			if !leaf {
				valueBytes = 8
			}
		} else {
			keyBytes, valueBack, valueBytes = int(binary.LittleEndian.Uint16(slot[2:])), int(binary.LittleEndian.Uint16(slot[4:])), int(binary.LittleEndian.Uint16(slot[6:]))
		}
		valueAt := valueEnd - valueBack
		if keyAt+keyBytes > valueEnd || valueAt < keyStart || valueAt+valueBytes > valueEnd {
			return fmt.Errorf("%w: record %d of a tree node is out of bounds", ErrBadVolume, i)
		}
		key, value := node[keyAt:keyAt+keyBytes], node[valueAt:valueAt+valueBytes]
		v.records++
		if v.records > apfsMaxRecords {
			return fmt.Errorf("%w: more than %d tree records", ErrBadVolume, apfsMaxRecords)
		}
		if leaf {
			if err := visit(key, value); err != nil {
				return err
			}
			continue
		}
		if len(value) < 8 {
			return fmt.Errorf("%w: a tree node points nowhere", ErrBadVolume)
		}
		child, err := resolve(binary.LittleEndian.Uint64(value))
		if err != nil {
			return err
		}
		if err := v.walk(child, depth-1, resolve, visit); err != nil {
			return err
		}
	}
	return nil
}

func direct(address uint64) (uint64, error) {
	return address, nil
}

func (v *apfsVolume) mappings(header uint64, newest uint64) (func(uint64) (uint64, error), error) {
	block, err := v.block(header)
	if err != nil {
		return nil, err
	}
	type mapping struct{ version, block uint64 }
	found := map[uint64]mapping{}
	err = v.walk(binary.LittleEndian.Uint64(block[48:]), -1, direct, func(key, value []byte) error {
		if len(key) < 16 || len(value) < 16 {
			return fmt.Errorf("%w: object map record cut short", ErrBadVolume)
		}
		object, version := binary.LittleEndian.Uint64(key), binary.LittleEndian.Uint64(key[8:])
		if version > newest {
			return nil
		}
		if current, ok := found[object]; ok && current.version > version {
			return nil
		}
		target := binary.LittleEndian.Uint64(value[8:])
		if binary.LittleEndian.Uint32(value)&apfsMappingDeleted != 0 {
			target = 0
		}
		found[object] = mapping{version, target}
		if len(found) > apfsMaxMappings {
			return fmt.Errorf("%w: more than %d mapped objects", ErrBadVolume, apfsMaxMappings)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return func(object uint64) (uint64, error) {
		target, ok := found[object]
		if !ok || target.block == 0 {
			return 0, fmt.Errorf("%w: object %d is not mapped", ErrBadVolume, object)
		}
		return target.block, nil
	}, nil
}

func (v *apfsVolume) newest(first []byte) []byte {
	best := first
	count := binary.LittleEndian.Uint32(first[104:])
	base := binary.LittleEndian.Uint64(first[112:])
	if count > apfsMaxCheckpoints {
		return best
	}
	for i := range uint64(count) {
		block, err := v.block(base + i)
		if err != nil {
			continue
		}
		if string(block[32:36]) == apfsContainerMagic && binary.LittleEndian.Uint64(block[16:]) > binary.LittleEndian.Uint64(best[16:]) {
			best = block
		}
	}
	return best
}

func (v *apfsVolume) keep() error {
	v.kept++
	if v.kept > 16*v.limits.MaxFiles+1024 {
		return fmt.Errorf("%w: more than %d", ErrTooManyFiles, v.limits.MaxFiles)
	}
	return nil
}

func apfsStreamSize(value []byte) uint64 {
	if len(value) < 96 {
		return 0
	}
	count := int(binary.LittleEndian.Uint16(value[92:]))
	at := 96 + 4*count
	for i := range count {
		head := 96 + 4*i
		if head+4 > len(value) {
			return 0
		}
		length := int(binary.LittleEndian.Uint16(value[head+2:]))
		if at+length > len(value) {
			return 0
		}
		if value[head] == apfsFieldStream && length >= 8 {
			return binary.LittleEndian.Uint64(value[at:])
		}
		at += (length + 7) &^ 7
	}
	return 0
}

func cString(raw []byte) string {
	if end := bytes.IndexByte(raw, 0); end >= 0 {
		raw = raw[:end]
	}
	return string(raw)
}

func (v *apfsVolume) record(key, value []byte) error {
	if len(key) < 8 {
		return fmt.Errorf("%w: file system record without a key", ErrBadVolume)
	}
	head := binary.LittleEndian.Uint64(key)
	id := head & apfsIdentifierMask
	switch head >> 60 {
	case apfsRecordInode:
		if len(value) < 92 {
			return fmt.Errorf("%w: inode %d cut short", ErrBadVolume, id)
		}
		v.inodes[id] = apfsInode{private: binary.LittleEndian.Uint64(value[8:]), flags: binary.LittleEndian.Uint32(value[68:]), mode: binary.LittleEndian.Uint16(value[80:]), size: apfsStreamSize(value)}
		return v.keep()
	case apfsRecordXattr:
		if len(key) < 10 || len(value) < 4 {
			return fmt.Errorf("%w: attribute of %d cut short", ErrBadVolume, id)
		}
		name := cString(key[10:min(len(key), 10+int(binary.LittleEndian.Uint16(key[8:])))])
		if name != hfsCompressionAttr && name != apfsResourceForkAttr && name != apfsSymlinkAttr {
			return nil
		}
		flags := binary.LittleEndian.Uint16(value)
		data := value[4:]
		if int(binary.LittleEndian.Uint16(value[2:])) > len(data) {
			return fmt.Errorf("%w: attribute of %d cut short", ErrBadVolume, id)
		}
		data = data[:binary.LittleEndian.Uint16(value[2:])]
		attr := apfsAttr{inline: flags&apfsXattrEmbedded != 0}
		switch {
		case attr.inline:
			v.attrBytes += len(data)
			if v.attrBytes > apfsMaxAttrBytes {
				return fmt.Errorf("%w: more than %d bytes of attributes", ErrBadVolume, apfsMaxAttrBytes)
			}
			attr.data = bytes.Clone(data)
		case flags&apfsXattrStream != 0 && len(data) >= 16:
			attr.stream, attr.size = binary.LittleEndian.Uint64(data), binary.LittleEndian.Uint64(data[8:])
		default:
			return fmt.Errorf("%w: attribute of %d is neither inline nor a stream", ErrBadVolume, id)
		}
		if v.attrs[id] == nil {
			v.attrs[id] = map[string]apfsAttr{}
		}
		v.attrs[id][name] = attr
		return v.keep()
	case apfsRecordExtent:
		if len(key) < 16 || len(value) < 16 {
			return fmt.Errorf("%w: extent of %d cut short", ErrBadVolume, id)
		}
		v.extents[id] = append(v.extents[id], apfsExtent{logical: binary.LittleEndian.Uint64(key[8:]), length: binary.LittleEndian.Uint64(value) & apfsLengthMask, block: binary.LittleEndian.Uint64(value[8:])})
		return v.keep()
	case apfsRecordEntry:
		if len(key) < 12 || len(value) < 18 {
			return fmt.Errorf("%w: directory entry in %d cut short", ErrBadVolume, id)
		}
		length := int(binary.LittleEndian.Uint32(key[8:]) & apfsNameLengthMask)
		if 12+length > len(key) {
			return fmt.Errorf("%w: directory entry in %d cut short", ErrBadVolume, id)
		}
		v.names = append(v.names, apfsName{parent: id, child: binary.LittleEndian.Uint64(value), name: cString(key[12 : 12+length])})
		if len(v.names) > v.limits.MaxFiles+2 {
			return fmt.Errorf("%w: more than %d", ErrTooManyFiles, v.limits.MaxFiles)
		}
	}
	return nil
}

type apfsStream struct {
	volume  *apfsVolume
	extents []apfsExtent
	size    int64
}

func (v *apfsVolume) stream(id, size uint64) (*apfsStream, error) {
	if size > apfsMaxStreamBytes {
		return nil, fmt.Errorf("%w: a stream of %d bytes", ErrBadVolume, size)
	}
	extents := v.extents[id]
	reach := uint64(0)
	for _, extent := range extents {
		if extent.logical < reach || extent.logical > apfsMaxStreamBytes || extent.length == 0 || extent.length%uint64(v.blockSize) != 0 || extent.length > apfsMaxStreamBytes ||
			(extent.block != 0 && (extent.block >= v.blocks || extent.length/uint64(v.blockSize) > v.blocks-extent.block)) {
			return nil, fmt.Errorf("%w: stream %d has an extent out of place", ErrBadVolume, id)
		}
		reach = extent.logical + extent.length
	}
	return &apfsStream{volume: v, extents: extents, size: int64(size)}, nil
}

func (s *apfsStream) length() int64 {
	return s.size
}

func (s *apfsStream) read(target []byte, offset int64) error {
	if offset < 0 || offset+int64(len(target)) > s.size {
		return fmt.Errorf("%w: a read outside a stream", ErrBadVolume)
	}
	for len(target) > 0 {
		at := uint64(offset)
		next := sort.Search(len(s.extents), func(i int) bool { return s.extents[i].logical+s.extents[i].length > at })
		span := int64(len(target))
		if next == len(s.extents) || s.extents[next].logical > at || s.extents[next].block == 0 {
			if next < len(s.extents) && s.extents[next].logical > at {
				span = min(span, int64(s.extents[next].logical-at))
			} else if next < len(s.extents) {
				span = min(span, int64(s.extents[next].logical+s.extents[next].length-at))
			}
			clear(target[:span])
		} else {
			extent := s.extents[next]
			inside := int64(at - extent.logical)
			span = min(span, int64(extent.length)-inside)
			if _, err := s.volume.source.ReadAt(target[:span], int64(extent.block)*s.volume.blockSize+inside); err != nil {
				return errors.Join(ErrBadVolume, err)
			}
		}
		target = target[span:]
		offset += span
	}
	return nil
}

type bytesFork []byte

func (b bytesFork) length() int64 {
	return int64(len(b))
}

func (b bytesFork) read(target []byte, offset int64) error {
	if offset < 0 || offset+int64(len(target)) > int64(len(b)) {
		return fmt.Errorf("%w: a read outside an attribute", ErrBadVolume)
	}
	copy(target, b[offset:])
	return nil
}

type forkReader struct {
	fork packedFork
	at   int64
}

func (r *forkReader) Read(target []byte) (int, error) {
	count := min(int64(len(target)), r.fork.length()-r.at)
	if count <= 0 {
		return 0, io.EOF
	}
	if err := r.fork.read(target[:count], r.at); err != nil {
		return 0, err
	}
	r.at += count
	return int(count), nil
}

func (v *apfsVolume) attribute(attr apfsAttr) (packedFork, error) {
	if attr.inline {
		return bytesFork(attr.data), nil
	}
	return v.stream(attr.stream, attr.size)
}

func (v *apfsVolume) content(id uint64, inode apfsInode, name string) (io.Reader, error) {
	header, packed := v.attrs[id][hfsCompressionAttr]
	if inode.flags&apfsCompressedFlag == 0 || !packed {
		stream, err := v.stream(inode.private, inode.size)
		if err != nil {
			return nil, err
		}
		return &forkReader{fork: stream}, nil
	}
	if !header.inline {
		return nil, fmt.Errorf("%w: %q keeps its compression header outside the attribute", ErrBadVolume, name)
	}
	return unpackFile(name, header.data, v.limits.MaxFileBytes, func() (packedFork, error) {
		fork, ok := v.attrs[id][apfsResourceForkAttr]
		if !ok {
			return nil, fmt.Errorf("%w: %q is compressed into a resource fork it does not have", ErrBadVolume, name)
		}
		return v.attribute(fork)
	})
}

func (v *apfsVolume) entries() ([]diskEntry, error) {
	entries := make([]diskEntry, 0, len(v.names))
	for _, item := range v.names {
		if item.parent == apfsRootParent || item.parent == apfsPrivateFolder {
			continue
		}
		inode, ok := v.inodes[item.child]
		if !ok {
			return nil, fmt.Errorf("%w: %q names a file that does not exist", ErrBadVolume, item.name)
		}
		if strings.Contains(item.name, "/") {
			return nil, fmt.Errorf("%w: %q", ErrUnsafePath, item.name)
		}
		entry := diskEntry{id: item.child, parent: item.parent, name: item.name, kind: diskOther}
		switch inode.mode & hfsModeTypeMask {
		case hfsModeFolder:
			entry.kind = diskFolder
		case hfsModeRegular:
			entry.kind = diskFile
			entry.open = func() (io.Reader, error) { return v.content(item.child, inode, item.name) }
		case hfsModeSymlink:
			entry.kind = diskLink
			entry.target = func() (string, error) {
				target, ok := v.attrs[item.child][apfsSymlinkAttr]
				if !ok || !target.inline {
					return "", fmt.Errorf("%w: link %q has no target", ErrBadVolume, item.name)
				}
				return cString(target.data), nil
			}
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func openAPFS(source io.ReaderAt, size int64, limits Limits) ([]diskEntry, error) {
	first := make([]byte, apfsMinBlockBytes)
	if _, err := source.ReadAt(first, 0); err != nil {
		return nil, errors.Join(ErrBadVolume, err)
	}
	blockSize := int64(binary.LittleEndian.Uint32(first[36:]))
	blocks := binary.LittleEndian.Uint64(first[40:])
	if string(first[32:36]) != apfsContainerMagic || blockSize < apfsMinBlockBytes || blockSize > apfsMaxBlockBytes || blockSize&(blockSize-1) != 0 ||
		blocks == 0 || blocks > uint64(size/blockSize) {
		return nil, fmt.Errorf("%w: not an APFS container", ErrBadVolume)
	}
	volume := &apfsVolume{source: source, blockSize: blockSize, blocks: blocks, limits: limits,
		inodes: map[uint64]apfsInode{}, attrs: map[uint64]map[string]apfsAttr{}, extents: map[uint64][]apfsExtent{}}
	container := volume.newest(first)
	version := binary.LittleEndian.Uint64(container[16:])
	objects, err := volume.mappings(binary.LittleEndian.Uint64(container[160:]), version)
	if err != nil {
		return nil, err
	}
	location, err := objects(binary.LittleEndian.Uint64(container[184:]))
	if err != nil {
		return nil, err
	}
	header, err := volume.block(location)
	if err != nil {
		return nil, err
	}
	if string(header[32:36]) != apfsVolumeMagic {
		return nil, fmt.Errorf("%w: no volume where the container says one is", ErrBadVolume)
	}
	if binary.LittleEndian.Uint64(header[264:])&apfsUnencrypted == 0 {
		return nil, fmt.Errorf("%w: the APFS volume is encrypted", ErrUnsupported)
	}
	if binary.LittleEndian.Uint64(header[56:])&apfsHashedNames == 0 {
		return nil, fmt.Errorf("%w: an APFS volume with an older directory layout", ErrUnsupported)
	}
	files, err := volume.mappings(binary.LittleEndian.Uint64(header[128:]), version)
	if err != nil {
		return nil, err
	}
	root, err := files(binary.LittleEndian.Uint64(header[136:]))
	if err != nil {
		return nil, err
	}
	if err := volume.walk(root, -1, files, volume.record); err != nil {
		return nil, err
	}
	return volume.entries()
}
