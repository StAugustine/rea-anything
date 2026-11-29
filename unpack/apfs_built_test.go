package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

type kv struct{ k, v []byte }

func le64(values ...uint64) []byte {
	out := []byte{}
	for _, value := range values {
		out = binary.LittleEndian.AppendUint64(out, value)
	}
	return out
}

func builtNode(bs int, flags, level uint16, records []kv) []byte {
	node := make([]byte, bs)
	binary.LittleEndian.PutUint16(node[32:], flags)
	binary.LittleEndian.PutUint16(node[34:], level)
	binary.LittleEndian.PutUint32(node[36:], uint32(len(records)))
	width := 8
	if flags&apfsNodeFixed != 0 {
		width = 4
	}
	binary.LittleEndian.PutUint16(node[42:], uint16(len(records)*width))
	keyStart := apfsNodeHead + len(records)*width
	valueEnd := bs
	if flags&apfsNodeRoot != 0 {
		valueEnd -= apfsTreeInfoBytes
	}
	keyAt, back := 0, 0
	for i, record := range records {
		slot := node[apfsNodeHead+i*width:]
		copy(node[keyStart+keyAt:], record.k)
		back += len(record.v)
		copy(node[valueEnd-back:], record.v)
		binary.LittleEndian.PutUint16(slot, uint16(keyAt))
		if width == 4 {
			binary.LittleEndian.PutUint16(slot[2:], uint16(back))
		} else {
			binary.LittleEndian.PutUint16(slot[2:], uint16(len(record.k)))
			binary.LittleEndian.PutUint16(slot[4:], uint16(back))
			binary.LittleEndian.PutUint16(slot[6:], uint16(len(record.v)))
		}
		keyAt += len(record.k)
		if keyStart+keyAt > valueEnd-back {
			panic("node overflow")
		}
	}
	return node
}

type builtVolume struct {
	bs     int
	blocks [][]byte
}

func (p *builtVolume) add(block []byte) uint64 {
	p.blocks = append(p.blocks, block)
	return uint64(len(p.blocks) - 1)
}

func (p *builtVolume) raw() []byte {
	binary.LittleEndian.PutUint64(p.blocks[0][40:], uint64(len(p.blocks)))
	return bytes.Join(p.blocks, nil)
}

func newBuiltVolume(bs int) *builtVolume {
	p := &builtVolume{bs: bs}
	super := make([]byte, bs)
	copy(super[32:], apfsContainerMagic)
	binary.LittleEndian.PutUint32(super[36:], uint32(bs))
	binary.LittleEndian.PutUint64(super[16:], 1)
	binary.LittleEndian.PutUint64(super[160:], 1)
	binary.LittleEndian.PutUint64(super[184:], 100)
	p.add(super)
	return p
}

func omapPhys(bs int, tree uint64) []byte {
	block := make([]byte, bs)
	binary.LittleEndian.PutUint64(block[48:], tree)
	return block
}

func omapRecord(object, target uint64) kv {
	return kv{le64(object, 1), le64(0, target)}
}

func (p *builtVolume) finishVolume(leaves [][]kv) {
	bs := p.bs
	if len(p.blocks) != 1 {
		panic("order")
	}
	p.add(omapPhys(bs, 2))
	p.add(builtNode(bs, apfsNodeRoot|apfsNodeLeaf|apfsNodeFixed, 0, []kv{omapRecord(100, 3)}))
	volume := make([]byte, bs)
	copy(volume[32:], apfsVolumeMagic)
	binary.LittleEndian.PutUint64(volume[56:], 1)
	binary.LittleEndian.PutUint64(volume[128:], 4)
	binary.LittleEndian.PutUint64(volume[136:], 200)
	binary.LittleEndian.PutUint64(volume[264:], 1)
	p.add(volume)
	p.add(omapPhys(bs, 5))
	p.add(nil)
	maps := []kv{}
	if len(leaves) == 1 {
		maps = append(maps, omapRecord(200, p.add(builtNode(bs, apfsNodeRoot|apfsNodeLeaf, 0, leaves[0]))))
	} else {
		children := []kv{}
		rootAt := p.add(nil)
		maps = append(maps, omapRecord(200, rootAt))
		for i, leaf := range leaves {
			at := p.add(builtNode(bs, apfsNodeLeaf, 0, leaf))
			maps = append(maps, omapRecord(uint64(1000+i), at))
			children = append(children, kv{le64(0), le64(uint64(1000 + i))})
		}
		p.blocks[rootAt] = builtNode(bs, apfsNodeRoot, 1, children)
	}
	p.blocks[5] = builtNode(bs, apfsNodeRoot|apfsNodeLeaf|apfsNodeFixed, 0, maps)
}

func inodeRecord(id, private uint64, mode uint16, flags uint32, size uint64) kv {
	value := make([]byte, 92+4+4+40)
	binary.LittleEndian.PutUint64(value[8:], private)
	binary.LittleEndian.PutUint32(value[68:], flags)
	binary.LittleEndian.PutUint16(value[80:], mode)
	binary.LittleEndian.PutUint16(value[92:], 1)
	value[96] = apfsFieldStream
	binary.LittleEndian.PutUint16(value[98:], 40)
	binary.LittleEndian.PutUint64(value[100:], size)
	return kv{le64(id | apfsRecordInode<<60), value}
}

func nameRecord(parent, child uint64, name string) kv {
	key := le64(parent | apfsRecordEntry<<60)
	key = binary.LittleEndian.AppendUint32(key, uint32(len(name)+1))
	key = append(append(key, name...), 0)
	return kv{key, append(le64(child, 0), 0, 0)}
}

const builtFile = 16

func extentRecord(logical, length, block uint64) kv {
	return kv{le64(builtFile|apfsRecordExtent<<60, logical), le64(length, block, 0)}
}

func attrRecord(id uint64, name string, data []byte) kv {
	key := le64(id | apfsRecordXattr<<60)
	key = binary.LittleEndian.AppendUint16(key, uint16(len(name)+1))
	key = append(append(key, name...), 0)
	value := binary.LittleEndian.AppendUint16(nil, apfsXattrEmbedded)
	value = binary.LittleEndian.AppendUint16(value, uint16(len(data)))
	return kv{key, append(value, data...)}
}

func builtWith(records ...kv) *builtVolume {
	p := newBuiltVolume(4096)
	p.finishVolume([][]kv{append([]kv{inodeRecord(2, 2, hfsModeFolder, 0, 0)}, records...)})
	data := make([]byte, 4096)
	copy(data, "hello")
	p.add(data)
	return p
}

func TestHandBuiltAPFSVolumeIsRead(t *testing.T) {
	volume := builtWith(inodeRecord(16, 16, hfsModeRegular, 0, 5), nameRecord(2, 16, "f"), extentRecord(0, 4096, 7))
	manifest, _, err := extractImage(t, imageOf(volume.raw()))
	if err != nil || len(manifest.Files) != 1 || manifest.Files[0].Path != "f" || manifest.Files[0].Size != 5 {
		t.Fatalf("%+v %v", manifest, err)
	}
}

func TestCraftedAPFSVolumesAreRefused(t *testing.T) {
	file := []kv{inodeRecord(16, 16, hfsModeRegular, 0, 5), nameRecord(2, 16, "f")}
	folder := inodeRecord(17, 17, hfsModeFolder, 0, 0)
	cases := map[string]struct {
		raw  []byte
		want error
	}{
		"an extent at an absurd logical address": {builtWith(append(file, extentRecord(1<<63, 4096, 7))...).raw(), ErrBadVolume},
		"an extent that wraps around":            {builtWith(append(file, extentRecord(1<<64-4096, 8192, 7))...).raw(), ErrBadVolume},
		"an extent outside the container":        {builtWith(append(file, extentRecord(0, 4096, 1<<40))...).raw(), ErrBadVolume},
		"extents out of order":                   {builtWith(append(file, extentRecord(8192, 4096, 7), extentRecord(0, 4096, 7))...).raw(), ErrBadVolume},
		"a name with a slash":                    {builtWith(inodeRecord(16, 16, hfsModeRegular, 0, 5), nameRecord(2, 16, "a/../../b")).raw(), ErrUnsafePath},
		"a name that is dot-dot":                 {builtWith(inodeRecord(16, 16, hfsModeRegular, 0, 5), nameRecord(2, 16, "..")).raw(), ErrUnsafePath},
		"a name for a file that does not exist":  {builtWith(nameRecord(2, 16, "ghost")).raw(), ErrBadVolume},
		"a folder inside itself":                 {builtWith(folder, nameRecord(17, 17, "loop")).raw(), ErrBadVolume},
		"a folder listed twice":                  {builtWith(folder, nameRecord(2, 17, "one"), nameRecord(2, 17, "two")).raw(), ErrBadVolume},
		"a file under a file":                    {builtWith(append(file, inodeRecord(18, 18, hfsModeRegular, 0, 0), nameRecord(16, 18, "child"))...).raw(), ErrBadVolume},
		"a device node":                          {builtWith(inodeRecord(16, 16, 0x2000, 0, 0), nameRecord(2, 16, "dev")).raw(), ErrUnsafeType},
		"a compressed file without its fork":     {builtWith(inodeRecord(16, 16, hfsModeRegular, apfsCompressedFlag, 0), nameRecord(2, 16, "f"), attrRecord(16, hfsCompressionAttr, lzvnHeader(hfsLZVNInFork, nil))).raw(), ErrBadVolume},
	}
	for name, item := range cases {
		manifest, _, err := extractImage(t, imageOf(item.raw))
		if !errors.Is(err, item.want) {
			t.Errorf("%s: %+v %v", name, manifest, err)
		}
	}
	attributes := &apfsVolume{limits: DefaultLimits(), attrs: map[uint64]map[string]apfsAttr{}}
	var refused error
	for id := uint64(0); id < apfsMaxAttrBytes/3000+2 && refused == nil; id++ {
		record := attrRecord(id, hfsCompressionAttr, make([]byte, 3000))
		refused = attributes.record(record.k, record.v)
	}
	if !errors.Is(refused, ErrBadVolume) {
		t.Fatalf("attributes kept in memory must be capped: %v", refused)
	}
}

func TestLZFSEBlocksMustPayForThemselves(t *testing.T) {
	empty := make([]byte, lzfsePackedHead)
	binary.LittleEndian.PutUint32(empty, lzfseBlockPacked)
	binary.LittleEndian.PutUint64(empty[8:], 40000|10000<<40|7<<60)
	binary.LittleEndian.PutUint64(empty[16:], 7<<60)
	binary.LittleEndian.PutUint64(empty[24:], lzfsePackedHead)
	stream := bytes.Repeat(empty, 1000)
	stream = binary.LittleEndian.AppendUint32(stream, lzfseBlockEnd)
	if out, err := lzfseDecode(stream, 1<<20); !errors.Is(err, ErrBadLZFSE) {
		t.Fatalf("blocks that claim work but produce nothing are refused: %d bytes, %v", len(out), err)
	}
	stored := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, lzfseBlockRaw), 0)
	if _, err := lzfseDecode(append(bytes.Repeat(stored, 10), 0x62, 0x76, 0x78, 0x24), 1<<20); !errors.Is(err, ErrBadLZFSE) {
		t.Fatalf("empty stored blocks are refused: %v", err)
	}
	plain := bytes.Repeat([]byte{7}, udifSectorBytes)
	bloated := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, lzfseBlockRaw), uint32(len(plain)))
	bloated = binary.LittleEndian.AppendUint32(append(bloated, plain...), lzfseBlockEnd)
	bloated = append(bloated, make([]byte, 4*udifSectorBytes)...)
	var fork bytes.Buffer
	table := chunkTable([]testChunk{{udifChunkLZFSE, bloated, len(plain)}}, &fork)
	data := buildUDIF(map[string][]byte{"p": table}, fork.Bytes())
	image, err := openUDIF(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := image.Partitions[0].ReadAt(make([]byte, 16), 0); !errors.Is(err, ErrBadDiskImage) {
		t.Fatalf("a chunk that stores far more than it holds is refused: %v", err)
	}
}
