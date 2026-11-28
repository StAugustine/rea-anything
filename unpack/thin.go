package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	fatMagic32      = 0xcafebabe
	fatMagic64      = 0xcafebabf
	fatHeaderBytes  = 8
	fatArch32Bytes  = 20
	fatArch64Bytes  = 32
	cpuArch64Flag   = 0x01000000
	cpuX86          = 7
	cpuARM          = 12
	cpuPowerPC      = 18
	preparedName    = "sample"
	sliceMagicBytes = 4
)

var (
	ErrNotMachO     = errors.New("not a Mach-O file")
	ErrBadUniversal = errors.New("malformed universal Mach-O")
)

var slicePreference = []string{"arm64", "x86_64", "arm64e", "i386", "armv7"}

type Slice struct {
	Architecture string `json:"architecture"`
	Offset       int64  `json:"offset"`
	Size         int64  `json:"size"`
}

type Thinned struct {
	Universal bool     `json:"universal"`
	Path      string   `json:"path"`
	Chosen    Slice    `json:"chosen"`
	Slices    []Slice  `json:"slices"`
	Finding   *Finding `json:"finding,omitempty"`
}

func architectureName(cpuType, cpuSubtype uint32) string {
	family, wide := cpuType&^cpuArch64Flag, cpuType&cpuArch64Flag != 0
	switch {
	case family == cpuARM && wide && cpuSubtype&0xff == 2:
		return "arm64e"
	case family == cpuARM && wide:
		return "arm64"
	case family == cpuARM:
		return "armv7"
	case family == cpuX86 && wide:
		return "x86_64"
	case family == cpuX86:
		return "i386"
	case family == cpuPowerPC && wide:
		return "ppc64"
	case family == cpuPowerPC:
		return "ppc"
	}
	return fmt.Sprintf("cpu-%d-%d", cpuType, cpuSubtype)
}

func thinMagic(head []byte) bool {
	if len(head) < sliceMagicBytes {
		return false
	}
	switch binary.BigEndian.Uint32(head) {
	case 0xfeedface, 0xfeedfacf, 0xcefaedfe, 0xcffaedfe:
		return true
	}
	return false
}

func readSlices(file *os.File, size int64) ([]Slice, error) {
	header := make([]byte, fatHeaderBytes)
	if _, err := io.ReadFull(file, header); err != nil {
		return nil, ErrNotMachO
	}
	magic := binary.BigEndian.Uint32(header)
	if thinMagic(header) {
		return nil, nil
	}
	if magic != fatMagic32 && magic != fatMagic64 {
		return nil, ErrNotMachO
	}
	count := binary.BigEndian.Uint32(header[4:])
	if count == 0 || count > maxFatSlices {
		return nil, ErrNotMachO
	}
	entryBytes := fatArch32Bytes
	if magic == fatMagic64 {
		entryBytes = fatArch64Bytes
	}
	table := make([]byte, int(count)*entryBytes)
	if _, err := io.ReadFull(file, table); err != nil {
		return nil, fmt.Errorf("%w: truncated architecture table", ErrBadUniversal)
	}
	slices := make([]Slice, 0, count)
	for i := 0; i < int(count); i++ {
		entry := table[i*entryBytes:]
		slice := Slice{Architecture: architectureName(binary.BigEndian.Uint32(entry), binary.BigEndian.Uint32(entry[4:]))}
		if magic == fatMagic64 {
			offset, length := binary.BigEndian.Uint64(entry[8:]), binary.BigEndian.Uint64(entry[16:])
			if offset > uint64(size) || length > uint64(size) {
				return nil, fmt.Errorf("%w: slice %d lies outside the file", ErrBadUniversal, i)
			}
			slice.Offset, slice.Size = int64(offset), int64(length)
		} else {
			slice.Offset, slice.Size = int64(binary.BigEndian.Uint32(entry[8:])), int64(binary.BigEndian.Uint32(entry[12:]))
		}
		if slice.Size < sliceMagicBytes || slice.Offset < int64(fatHeaderBytes+len(table)) || slice.Offset+slice.Size > size {
			return nil, fmt.Errorf("%w: slice %d lies outside the file", ErrBadUniversal, i)
		}
		head := make([]byte, sliceMagicBytes)
		if _, err := file.ReadAt(head, slice.Offset); err != nil || !thinMagic(head) {
			return nil, fmt.Errorf("%w: slice %d is not a Mach-O image", ErrBadUniversal, i)
		}
		slices = append(slices, slice)
	}
	return slices, nil
}

func preferred(slices []Slice) Slice {
	for _, wanted := range slicePreference {
		for _, slice := range slices {
			if slice.Architecture == wanted {
				return slice
			}
		}
	}
	return slices[0]
}

func describeSlices(chosen Slice, slices []Slice) *Finding {
	names := make([]string, 0, len(slices))
	evidence := make([]Evidence, 0, len(slices))
	for _, slice := range slices {
		names = append(names, slice.Architecture)
		detail := "未分析"
		if slice == chosen {
			detail = "已选中，后面的分析都针对它"
		}
		evidence = append(evidence, Evidence{Source: "universal header: " + slice.Architecture, Detail: fmt.Sprintf("偏移 %d，%d 字节，%s", slice.Offset, slice.Size, detail)})
	}
	if len(evidence) > 8 {
		evidence = evidence[:8]
	}
	summary := fmt.Sprintf("这是一个多架构（universal）的 Mach-O，里面有 %d 份代码：%s。这次只分析了 %s 这一份，其余架构没有看，它们的行为可能不同。",
		len(slices), strings.Join(names, "、"), chosen.Architecture)
	return &Finding{Category: "identity", Label: "多架构，只看 " + chosen.Architecture, Summary: clip(summary, summaryRunes), Evidence: evidence, Confidence: "observed"}
}

func copyRange(file *os.File, target string, offset, length, limit int64) (err error) {
	if length > limit {
		return fmt.Errorf("%w: %d bytes, limit %d", ErrFileTooLarge, length, limit)
	}
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	written, err := io.Copy(out, io.NewSectionReader(file, offset, length))
	if err != nil {
		return err
	}
	if written != length {
		return fmt.Errorf("%w: slice is shorter than its header says", ErrBadUniversal)
	}
	return nil
}

func Thin(source, outDir string, limits Limits) (result Thinned, err error) {
	if err := limits.validate(); err != nil {
		return Thinned{}, err
	}
	file, err := os.Open(source)
	if err != nil {
		return Thinned{}, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	info, err := file.Stat()
	if err != nil {
		return Thinned{}, err
	}
	slices, err := readSlices(file, info.Size())
	if err != nil {
		return Thinned{}, err
	}
	if err := prepareOutput(outDir); err != nil {
		return Thinned{}, err
	}
	result = Thinned{Path: filepath.Join(outDir, preparedName), Slices: []Slice{}}
	if slices == nil {
		result.Chosen = Slice{Architecture: "single", Offset: 0, Size: info.Size()}
	} else {
		result.Universal, result.Slices, result.Chosen = true, slices, preferred(slices)
		result.Finding = describeSlices(result.Chosen, slices)
	}
	if err := copyRange(file, result.Path, result.Chosen.Offset, result.Chosen.Size, limits.MaxFileBytes); err != nil {
		return Thinned{}, errors.Join(err, os.RemoveAll(outDir))
	}
	return result, nil
}
