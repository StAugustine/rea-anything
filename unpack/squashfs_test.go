package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type sqNode struct {
	name     string
	kind     uint16
	body     string
	target   string
	children []*sqNode
	loopTo   *sqNode
	inodeAt  int
	listAt   int
	listSize int
	number   uint32
}

const bombName = "bomb"

type sqOptions struct {
	compress   bool
	fragment   bool
	blockSize  uint32
	mutateHead func(super []byte)
}

func sqDir(name string, children ...*sqNode) *sqNode {
	return &sqNode{name: name, kind: kindDir, children: children}
}

func sqFile(name, body string) *sqNode { return &sqNode{name: name, kind: kindFile, body: body} }

func sqLink(name, target string) *sqNode {
	return &sqNode{name: name, kind: kindSymlink, target: target}
}

func deflated(t *testing.T, data []byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zlib.NewWriter(&buffer)
	if _, err := writer.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func le(values ...any) []byte {
	var buffer bytes.Buffer
	for _, value := range values {
		_ = binary.Write(&buffer, binary.LittleEndian, value)
	}
	return buffer.Bytes()
}

func flatten(root *sqNode) []*sqNode {
	all := []*sqNode{root}
	for i := 0; i < len(all); i++ {
		all = append(all, all[i].children...)
	}
	return all
}

func inodeBytes(node *sqNode, blockSize uint32, fragment bool) int {
	switch node.kind {
	case kindDir:
		return 32
	case kindSymlink:
		return 24 + len(node.target)
	case kindFile:
		if fragment && len(node.body) < int(blockSize) {
			return 32
		}
		return 32 + 4*((len(node.body)+int(blockSize)-1)/int(blockSize))
	}
	return 16
}

func metaBlock(t *testing.T, data []byte, compress bool) []byte {
	t.Helper()
	if len(data) > squashMetadataBytes {
		t.Fatalf("test image metadata is %d bytes, more than one block", len(data))
	}
	if compress {
		packed := deflated(t, data)
		return append(le(uint16(len(packed))), packed...)
	}
	return append(le(uint16(len(data))|squashMetaUncompressd), data...)
}

func squashOf(t *testing.T, root *sqNode, options sqOptions) []byte {
	t.Helper()
	blockSize := options.blockSize
	if blockSize == 0 {
		blockSize = squashMinBlockBytes
	}
	nodes := flatten(root)
	inodeCursor, listCursor := 0, 0
	for i, node := range nodes {
		node.number, node.inodeAt = uint32(i+1), inodeCursor
		inodeCursor += inodeBytes(node, blockSize, options.fragment)
		if node.kind == kindDir {
			node.listAt, node.listSize = listCursor, 3
			if len(node.children) > 0 || node.loopTo != nil {
				node.listSize += 12
			}
			for _, child := range node.children {
				node.listSize += 8 + len(child.name)
			}
			if node.loopTo != nil {
				node.listSize += 8 + len("again")
			}
			listCursor += node.listSize - 3
		}
	}
	var data, inodes, lists, fragmentData bytes.Buffer
	data.Write(make([]byte, squashSuperBytes))
	fragments := uint32(0)
	for _, node := range nodes {
		head := le(node.kind, uint16(0o644), uint16(0), uint16(0), uint32(0), node.number)
		switch node.kind {
		case kindDir:
			inodes.Write(head)
			inodes.Write(le(uint32(0), uint32(2), uint16(node.listSize), uint16(node.listAt), uint32(1)))
			entries := append([]*sqNode{}, node.children...)
			names := map[*sqNode]string{}
			for _, child := range entries {
				names[child] = child.name
			}
			if node.loopTo != nil {
				entries = append(entries, node.loopTo)
				names[node.loopTo] = "again"
			}
			if len(entries) > 0 {
				lists.Write(le(uint32(len(entries)-1), uint32(0), node.number))
			}
			for _, child := range entries {
				lists.Write(le(uint16(child.inodeAt), int16(0), child.kind, uint16(len(names[child])-1)))
				lists.WriteString(names[child])
			}
		case kindSymlink:
			inodes.Write(head)
			inodes.Write(le(uint32(1), uint32(len(node.target))))
			inodes.WriteString(node.target)
		case kindFile:
			inodes.Write(head)
			body := []byte(node.body)
			if options.fragment && len(body) < int(blockSize) {
				inodes.Write(le(uint32(0), fragments, uint32(fragmentData.Len()), uint32(len(body))))
				fragmentData.Write(body)
				continue
			}
			start := data.Len()
			var sizes []uint32
			for len(body) > 0 {
				chunk := body[:min(len(body), int(blockSize))]
				body = body[len(chunk):]
				if options.compress {
					if node.name == bombName {
						chunk = bytes.Repeat([]byte("a"), 8<<20)
					}
					packed := deflated(t, chunk)
					data.Write(packed)
					sizes = append(sizes, uint32(len(packed)))
				} else {
					data.Write(chunk)
					sizes = append(sizes, uint32(len(chunk))|squashUncompressedBit)
				}
			}
			inodes.Write(le(uint32(start), uint32(squashNoFragment), uint32(0), uint32(len(node.body))))
			inodes.Write(le(sizes))
		default:
			inodes.Write(head)
		}
	}
	fragmentStart := data.Len()
	fragmentCount := uint32(0)
	if fragmentData.Len() > 0 {
		data.Write(fragmentData.Bytes())
		fragmentCount = 1
	}
	inodeTable := data.Len()
	data.Write(metaBlock(t, inodes.Bytes(), options.compress))
	dirTable := data.Len()
	data.Write(metaBlock(t, lists.Bytes(), options.compress))
	fragmentTable := data.Len()
	if fragmentCount > 0 {
		entryBlock := data.Len()
		data.Write(metaBlock(t, le(uint64(fragmentStart), uint32(fragmentData.Len())|squashUncompressedBit, uint32(0)), false))
		fragmentTable = data.Len()
		data.Write(le(uint64(entryBlock)))
	}
	image := data.Bytes()
	super := le(uint32(squashMagic), uint32(len(nodes)), uint32(0), blockSize, fragmentCount, uint16(squashGzip), uint16(12), uint16(0), uint16(1), uint16(4), uint16(0),
		uint64(root.inodeAt), uint64(len(image)), uint64(len(image)), uint64(0xffffffffffffffff), uint64(inodeTable), uint64(dirTable), uint64(fragmentTable), uint64(0xffffffffffffffff))
	copy(image, super)
	if options.mutateHead != nil {
		options.mutateHead(image)
	}
	return image
}

func appImageOf(image []byte) []byte {
	launcher := make([]byte, 256)
	copy(launcher, "\x7fELF\x02\x01\x01\x00AI\x02")
	binary.LittleEndian.PutUint64(launcher[0x28:], 128)
	binary.LittleEndian.PutUint16(launcher[0x3a:], 64)
	binary.LittleEndian.PutUint16(launcher[0x3c:], 2)
	return append(launcher, image...)
}

func demoTree() *sqNode {
	return sqDir("",
		sqFile("AppRun", "#!/bin/sh\nexec usr/bin/demo\n"),
		sqFile("demo.desktop", "[Desktop Entry]\nName=demo\n"),
		sqLink(".DirIcon", "demo.png"),
		sqDir("usr", sqDir("bin", sqFile("demo", elfBytes(9000))), sqDir("lib", sqFile("libdemo.so", elfBytes(300)))),
	)
}

func TestUnpacksAnAppImage(t *testing.T) {
	limits := DefaultLimits()
	for name, options := range map[string]sqOptions{"stored": {}, "deflated": {compress: true}, "with a fragment": {fragment: true}, "larger blocks": {blockSize: 131072, compress: true}} {
		manifest, out, err := unpack(t, appImageOf(squashOf(t, demoTree(), options)), limits)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if manifest.Format != FormatAppImage || strings.Join(manifest.Layers, ",") != "appimage,squashfs" || len(manifest.Files) != 4 || len(manifest.SkippedLinks) != 1 {
			t.Fatalf("%s: %+v", name, manifest)
		}
		if got, err := os.ReadFile(filepath.Join(out, "usr", "bin", "demo")); err != nil || string(got) != elfBytes(9000) {
			t.Fatalf("%s: main program differs: %v", name, err)
		}
		if got, err := os.ReadFile(filepath.Join(out, "demo.desktop")); err != nil || string(got) != "[Desktop Entry]\nName=demo\n" {
			t.Fatalf("%s: %q %v", name, got, err)
		}
		choice, err := Choose(out, manifest.Files)
		if err != nil || choice.Primary.Path != "usr/bin/demo" {
			t.Fatalf("%s: %+v %v", name, choice.Primary, err)
		}
	}
}

func TestHostileAndMalformedImagesAreRefused(t *testing.T) {
	loop := sqDir("")
	inner := sqDir("inner")
	loop.children = []*sqNode{inner}
	inner.loopTo = loop
	head := func(change func(super []byte)) sqOptions { return sqOptions{mutateHead: change} }
	put32 := func(offset int, value uint32) func([]byte) {
		return func(super []byte) { binary.LittleEndian.PutUint32(super[offset:], value) }
	}
	put64 := func(offset int, value uint64) func([]byte) {
		return func(super []byte) { binary.LittleEndian.PutUint64(super[offset:], value) }
	}
	cases := map[string]struct {
		image []byte
		want  error
	}{
		"name with a slash":       {squashOf(t, sqDir("", sqFile("a/b", "x")), sqOptions{}), ErrUnsafePath},
		"name is dot dot":         {squashOf(t, sqDir("", sqFile("..", "x")), sqOptions{}), ErrUnsafePath},
		"absolute link":           {squashOf(t, sqDir("", sqLink("sh", "/bin/sh")), sqOptions{}), ErrUnsafeLink},
		"link climbing out":       {squashOf(t, sqDir("", sqDir("a", sqLink("x", "../../outside"))), sqOptions{}), ErrUnsafeLink},
		"device node":             {squashOf(t, sqDir("", &sqNode{name: "dev", kind: 4}), sqOptions{}), ErrUnsafeType},
		"directory loop":          {squashOf(t, loop, sqOptions{}), ErrBadImage},
		"file over the limit":     {squashOf(t, sqDir("", sqFile("big", strings.Repeat("a", 5000))), sqOptions{}), ErrFileTooLarge},
		"wrong magic":             {squashOf(t, demoTree(), head(put32(0, 0x12345678))), ErrBadImage},
		"version 3":               {squashOf(t, demoTree(), head(func(super []byte) { binary.LittleEndian.PutUint16(super[28:], 3) })), ErrUnsupported},
		"unknown compressor":      {squashOf(t, demoTree(), sqOptions{compress: true, mutateHead: func(super []byte) { binary.LittleEndian.PutUint16(super[20:], 3) }}), ErrUnsupported},
		"block size not a power":  {squashOf(t, demoTree(), head(put32(12, 5000))), ErrBadImage},
		"block size huge":         {squashOf(t, demoTree(), head(put32(12, 1<<30))), ErrBadImage},
		"image larger than file":  {squashOf(t, demoTree(), head(put64(40, 1<<40))), ErrBadImage},
		"inode table outside":     {squashOf(t, demoTree(), head(put64(64, 1<<40))), ErrBadImage},
		"directory table outside": {squashOf(t, demoTree(), head(put64(72, 1<<40))), ErrBadImage},
		"root points nowhere":     {squashOf(t, demoTree(), head(put64(32, 0xffff0000))), ErrBadImage},
		"truncated":               {squashOf(t, demoTree(), sqOptions{})[:200], ErrBadImage},
	}
	limits := small()
	for name, tc := range cases {
		_, out, err := unpack(t, appImageOf(tc.image), limits)
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", name, err, tc.want)
		}
		if left := filesUnder(t, out); len(left) != 0 {
			t.Errorf("%s: left %v", name, left)
		}
	}
	if _, _, err := unpack(t, appImageOf(nil), limits); !errors.Is(err, ErrBadImage) {
		t.Errorf("a launcher with nothing after it: %v", err)
	}
}

func TestCompressedBlocksCannotExpandPastTheBlockSize(t *testing.T) {
	image := squashOf(t, sqDir("", sqFile(bombName, strings.Repeat("a", 4096))), sqOptions{compress: true})
	if len(image) > 64<<10 {
		t.Fatalf("the bomb did not stay small: %d bytes", len(image))
	}
	limits := DefaultLimits()
	_, out, err := unpack(t, appImageOf(image), limits)
	if !errors.Is(err, ErrBadImage) {
		t.Fatalf("a block that inflates to megabytes was not refused: %v", err)
	}
	if left := filesUnder(t, out); len(left) != 0 {
		t.Fatalf("left %v", left)
	}
	honest := squashOf(t, sqDir("", sqFile("fine", strings.Repeat("a", 4096))), sqOptions{compress: true})
	if _, _, err := unpack(t, appImageOf(honest), limits); err != nil {
		t.Fatalf("the same layout without the bomb: %v", err)
	}
}

func TestRealAppImageSampleUnpacksToValidPrograms(t *testing.T) {
	sample := filepath.Join("..", "samples", "appimage", "obsolete-appimagetool-x86_64.AppImage")
	if _, err := os.Stat(sample); err != nil {
		t.Skip("sample not downloaded; run tools/fetch-samples.sh --only appimage")
	}
	out := filepath.Join(t.TempDir(), "out")
	manifest, err := Extract(sample, out, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	choice, err := Choose(out, manifest.Files)
	if err != nil || choice.Primary.Path != "usr/bin/appimagetool" || choice.Primary.Kind != KindELF {
		t.Fatalf("%+v %v", choice.Primary, err)
	}
	program, err := os.ReadFile(filepath.Join(out, "usr", "bin", "appimagetool"))
	if err != nil {
		t.Fatal(err)
	}
	end := int64(binary.LittleEndian.Uint64(program[0x28:])) + int64(binary.LittleEndian.Uint16(program[0x3a:]))*int64(binary.LittleEndian.Uint16(program[0x3c:]))
	if end != int64(len(program)) {
		t.Fatalf("the extracted program is %d bytes but its own header says %d", len(program), end)
	}
}
