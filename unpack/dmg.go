package main

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
)

var hfsHousekeeping = map[string]bool{
	".fseventsd": true, ".Trashes": true, ".Spotlight-V100": true, ".journal": true, ".journal_info_block": true,
	".HFS+ Private Directory Data\r": true, ".DocumentRevisions-V100": true, ".TemporaryItems": true,
}

func hfsHidden(name string) bool {
	return strings.HasPrefix(name, "\x00") || hfsHousekeeping[name]
}

type hfsWalk struct {
	extractor *extractor
	volume    *hfsVolume
	entries   []hfsEntry
	children  map[uint32][]int
	reached   int
}

func (w *hfsWalk) write(entry hfsEntry, name string) error {
	e := w.extractor
	switch {
	case entry.folder:
		return e.directory(name)
	case entry.hardLink:
		e.manifest.SkippedLinks = append(e.manifest.SkippedLinks, name)
		return nil
	case entry.mode&hfsModeTypeMask == hfsModeSymlink:
		target, err := w.volume.readAll(entry.data, entry.id, hfsDataFork, hfsMaxLinkBytes)
		if err != nil {
			return err
		}
		return e.link(name, string(target), false)
	case entry.mode&hfsModeTypeMask == hfsModeRegular || entry.mode&hfsModeTypeMask == 0:
		content, err := w.volume.content(entry)
		if err != nil {
			return err
		}
		return e.file(name, content)
	}
	return fmt.Errorf("%w: %q", ErrUnsafeType, name)
}

func (w *hfsWalk) folder(id uint32, prefix string, depth int, hidden bool) error {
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
		skip := hidden || hfsHidden(entry.name)
		if !skip {
			err := w.write(entry, name)
			if errors.Is(err, ErrImageCompression) {
				return fmt.Errorf("%w: %q: %w", ErrUnsupported, name, err)
			}
			if err != nil {
				return err
			}
		}
		if entry.folder {
			if err := w.folder(entry.id, name+"/", depth+1, skip); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *extractor) dmgArchive(file *os.File) error {
	image, err := openUDIF(file, fileSize(file))
	if err != nil {
		return err
	}
	partition, kind, err := image.volume()
	if err != nil {
		return err
	}
	if kind != "hfs" {
		return fmt.Errorf("%w: the disk image holds an APFS volume, which this reader cannot open", ErrUnsupported)
	}
	volume, entries, err := openHFS(partition, partition.Size(), e.limits)
	if err != nil {
		return err
	}
	walk := &hfsWalk{extractor: e, volume: volume, entries: entries, children: map[uint32][]int{}}
	folders := map[uint32]bool{}
	roots := 0
	for index, entry := range entries {
		if entry.folder {
			if folders[entry.id] {
				return fmt.Errorf("%w: folder %d appears twice", ErrBadVolume, entry.id)
			}
			folders[entry.id] = true
		}
		if entry.parent == hfsRootParent {
			roots++
			continue
		}
		walk.children[entry.parent] = append(walk.children[entry.parent], index)
	}
	for _, list := range walk.children {
		sort.Slice(list, func(a, b int) bool { return entries[list[a]].name < entries[list[b]].name })
	}
	e.packaged = true
	if err := walk.folder(hfsRootFolder, "", 1, false); err != nil {
		return err
	}
	if walk.reached+roots != len(entries) {
		return fmt.Errorf("%w: %d entries cannot be reached from the root folder", ErrBadVolume, len(entries)-walk.reached-roots)
	}
	return nil
}
