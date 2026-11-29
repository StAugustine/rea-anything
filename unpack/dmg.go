package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

const (
	diskFile = iota
	diskFolder
	diskLink
	diskHardLink
	diskOther
)

type diskEntry struct {
	id     uint64
	parent uint64
	name   string
	kind   int
	open   func() (io.Reader, error)
	target func() (string, error)
}

var diskHousekeeping = map[string]bool{
	".fseventsd": true, ".Trashes": true, ".Spotlight-V100": true, ".journal": true, ".journal_info_block": true,
	".HFS+ Private Directory Data\r": true, ".DocumentRevisions-V100": true, ".TemporaryItems": true,
}

func diskHidden(name string) bool {
	return strings.HasPrefix(name, "\x00") || diskHousekeeping[name]
}

type diskWalk struct {
	extractor *extractor
	entries   []diskEntry
	children  map[uint64][]int
	reached   int
}

func (w *diskWalk) write(entry diskEntry, name string) error {
	e := w.extractor
	switch entry.kind {
	case diskFolder:
		return e.directory(name)
	case diskHardLink:
		e.manifest.SkippedLinks = append(e.manifest.SkippedLinks, name)
		return nil
	case diskLink:
		target, err := entry.target()
		if err != nil {
			return err
		}
		return e.link(name, target, false)
	case diskFile:
		content, err := entry.open()
		if err != nil {
			return err
		}
		return e.file(name, content)
	}
	return fmt.Errorf("%w: %q", ErrUnsafeType, name)
}

func (w *diskWalk) folder(id uint64, prefix string, depth int, hidden bool) error {
	if depth > w.extractor.limits.MaxPathDepth {
		return fmt.Errorf("%w: %q", ErrTooDeep, prefix)
	}
	for _, index := range w.children[id] {
		entry := w.entries[index]
		w.reached++
		if entry.name == "" || entry.name == "." || entry.name == ".." {
			return fmt.Errorf("%w: an entry named %q", ErrUnsafePath, entry.name)
		}
		name := prefix + entry.name
		skip := hidden || diskHidden(entry.name)
		if !skip {
			err := w.write(entry, name)
			if errors.Is(err, ErrImageCompression) {
				return fmt.Errorf("%w: %q: %w", ErrUnsupported, name, err)
			}
			if err != nil {
				return err
			}
		}
		if entry.kind == diskFolder {
			if err := w.folder(entry.id, name+"/", depth+1, skip); err != nil {
				return err
			}
		}
	}
	return nil
}

func hfsDiskEntries(volume *hfsVolume, raw []hfsEntry) []diskEntry {
	entries := make([]diskEntry, 0, len(raw))
	for _, entry := range raw {
		if entry.parent == hfsRootParent {
			continue
		}
		item := diskEntry{id: uint64(entry.id), parent: uint64(entry.parent), name: entry.name, kind: diskOther}
		switch {
		case entry.folder:
			item.kind = diskFolder
		case entry.hardLink:
			item.kind = diskHardLink
		case entry.mode&hfsModeTypeMask == hfsModeSymlink:
			item.kind = diskLink
			item.target = func() (string, error) {
				target, err := volume.readAll(entry.data, entry.id, hfsDataFork, hfsMaxLinkBytes)
				return string(target), err
			}
		case entry.mode&hfsModeTypeMask == hfsModeRegular || entry.mode&hfsModeTypeMask == 0:
			item.kind = diskFile
			item.open = func() (io.Reader, error) { return volume.content(entry) }
		}
		entries = append(entries, item)
	}
	return entries
}

func (e *extractor) diskEntries(file *os.File) ([]diskEntry, uint64, error) {
	image, err := openUDIF(file, fileSize(file))
	if err != nil {
		return nil, 0, err
	}
	partition, kind, err := image.volume()
	if err != nil {
		return nil, 0, err
	}
	if kind == "apfs" {
		entries, err := openAPFS(partition, partition.Size(), e.limits)
		return entries, apfsRootFolder, err
	}
	volume, raw, err := openHFS(partition, partition.Size(), e.limits)
	if err != nil {
		return nil, 0, err
	}
	return hfsDiskEntries(volume, raw), hfsRootFolder, nil
}

func (e *extractor) dmgArchive(file *os.File) error {
	entries, root, err := e.diskEntries(file)
	if err != nil {
		return err
	}
	walk := &diskWalk{extractor: e, entries: entries, children: map[uint64][]int{}}
	folders := map[uint64]bool{}
	for index, entry := range entries {
		if entry.kind == diskFolder {
			if folders[entry.id] {
				return fmt.Errorf("%w: folder %d appears twice", ErrBadVolume, entry.id)
			}
			folders[entry.id] = true
		}
		walk.children[entry.parent] = append(walk.children[entry.parent], index)
	}
	for _, list := range walk.children {
		sort.Slice(list, func(a, b int) bool { return entries[list[a]].name < entries[list[b]].name })
	}
	e.packaged = true
	if err := walk.folder(root, "", 1, false); err != nil {
		return err
	}
	if walk.reached != len(entries) {
		return fmt.Errorf("%w: %d entries cannot be reached from the root folder", ErrBadVolume, len(entries)-walk.reached)
	}
	return nil
}
