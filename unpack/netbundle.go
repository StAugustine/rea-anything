package main

import (
	"bufio"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
)

const (
	FormatNetBundle = "netbundle"

	bundleScanBytes     = 64 << 20
	bundleMaxFiles      = 20_000
	bundleMaxNameBytes  = 1024
	bundleMaxManifest   = 8 << 20
	bundleTypeAssembly  = 1
	bundleTypeConfig    = 4
	bundleConfigSuffix  = ".runtimeconfig.json"
	bundleCompressedMin = 6
	bundleExtraMin      = 2
	bundleExtraBytes    = 40
	bundleShownLibrary  = 12
)

var (
	ErrBadBundle    = errors.New("malformed .NET single-file bundle")
	bundleSignature = []byte{
		0x8b, 0x12, 0x02, 0xb9, 0x6a, 0x61, 0x20, 0x38, 0x72, 0x7b, 0x93, 0x02, 0x14, 0xd7, 0xa0, 0x32,
		0x13, 0xf5, 0xb9, 0xe6, 0xef, 0xae, 0x33, 0x18, 0xee, 0x3b, 0x2d, 0xce, 0x24, 0xb3, 0x6a, 0xae,
	}
	frameworkPrefixes = []string{"system.", "microsoft.", "windowsbase", "presentation", "mscorlib", "netstandard", "uiautomation", "reachframework", "directwrite", "penimc", "wpfgfx", "d3dcompiler", "coreclr", "clr", "hostfxr", "hostpolicy", "vcruntime", "msquic", "accessibility", "api-ms-", "ucrtbase", "winrt.", "windowsformsintegration"}
)

type bundleEntry struct {
	offset, size, compressed int64
	kind                     byte
	name                     string
}

type NetBundle struct {
	Main       string   `json:"main"`
	Own        []string `json:"own"`
	Files      int      `json:"files"`
	Libraries  []string `json:"libraries"`
	Others     int      `json:"other_files"`
	Frameworks int      `json:"framework_files"`
}

func bundleHeaderOffset(file io.ReaderAt, size int64) int64 {
	scan := io.NewSectionReader(file, 0, min(size, bundleScanBytes))
	reader := bufio.NewReaderSize(scan, 1<<20)
	window := make([]byte, 0, 2<<20)
	var consumed int64
	for {
		chunk := make([]byte, 1<<20)
		read, err := reader.Read(chunk)
		window = append(window, chunk[:read]...)
		if at := bytes.Index(window, bundleSignature); at >= 8 {
			return int64(binary.LittleEndian.Uint64(window[at-8:]))
		}
		if keep := len(bundleSignature) + 8; len(window) > keep {
			consumed += int64(len(window) - keep)
			window = append(window[:0], window[len(window)-keep:]...)
		}
		if err != nil {
			return 0
		}
	}
}

func bundleString(reader *bufio.Reader) (string, error) {
	length, shift := 0, 0
	for {
		next, err := reader.ReadByte()
		if err != nil {
			return "", err
		}
		length |= int(next&0x7f) << shift
		if next&0x80 == 0 {
			break
		}
		if shift += 7; shift > 14 {
			return "", fmt.Errorf("%w: oversized name", ErrBadBundle)
		}
	}
	if length > bundleMaxNameBytes {
		return "", fmt.Errorf("%w: oversized name", ErrBadBundle)
	}
	raw := make([]byte, length)
	if _, err := io.ReadFull(reader, raw); err != nil {
		return "", err
	}
	return string(raw), nil
}

func readBundleManifest(file io.ReaderAt, size, header int64) ([]bundleEntry, error) {
	if header <= 0 || header >= size {
		return nil, fmt.Errorf("%w: the manifest lies outside the file", ErrBadBundle)
	}
	reader := bufio.NewReader(io.NewSectionReader(file, header, min(size-header, bundleMaxManifest)))
	fixed := make([]byte, 12)
	if _, err := io.ReadFull(reader, fixed); err != nil {
		return nil, errors.Join(ErrBadBundle, err)
	}
	major, count := binary.LittleEndian.Uint32(fixed), int64(int32(binary.LittleEndian.Uint32(fixed[8:])))
	if major < 1 || major > 64 || count <= 0 || count > bundleMaxFiles {
		return nil, fmt.Errorf("%w: version %d with %d files", ErrBadBundle, major, count)
	}
	if _, err := bundleString(reader); err != nil {
		return nil, errors.Join(ErrBadBundle, err)
	}
	if major >= bundleExtraMin {
		if _, err := reader.Discard(bundleExtraBytes); err != nil {
			return nil, errors.Join(ErrBadBundle, err)
		}
	}
	entries := make([]bundleEntry, 0, count)
	for i := int64(0); i < count; i++ {
		width := 16
		if major >= bundleCompressedMin {
			width = 24
		}
		numbers := make([]byte, width+1)
		if _, err := io.ReadFull(reader, numbers); err != nil {
			return nil, errors.Join(ErrBadBundle, err)
		}
		entry := bundleEntry{offset: int64(binary.LittleEndian.Uint64(numbers)), size: int64(binary.LittleEndian.Uint64(numbers[8:])), kind: numbers[width]}
		if major >= bundleCompressedMin {
			entry.compressed = int64(binary.LittleEndian.Uint64(numbers[16:]))
		}
		stored := entry.size
		if entry.compressed != 0 {
			stored = entry.compressed
		}
		if entry.offset < 0 || entry.size < 0 || stored < 0 || entry.offset > size || stored > size-entry.offset {
			return nil, fmt.Errorf("%w: a file lies outside the bundle", ErrBadBundle)
		}
		name, err := bundleString(reader)
		if err != nil {
			return nil, errors.Join(ErrBadBundle, err)
		}
		entry.name = name
		entries = append(entries, entry)
	}
	return entries, nil
}

func frameworkFile(name string) bool {
	lower := strings.ToLower(path.Base(strings.ReplaceAll(name, "\\", "/")))
	for _, prefix := range frameworkPrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func (e *extractor) bundleFile(file io.ReaderAt, entry bundleEntry) error {
	if entry.compressed == 0 {
		return e.file(entry.name, io.NewSectionReader(file, entry.offset, entry.size))
	}
	inflated := flate.NewReader(io.NewSectionReader(file, entry.offset, entry.compressed))
	return errors.Join(e.file(entry.name, io.LimitReader(inflated, entry.size+1)), inflated.Close())
}

func (e *extractor) netBundle(file *os.File, header int64) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	entries, err := readBundleManifest(file, info.Size(), header)
	if err != nil {
		return err
	}
	application := ""
	for _, entry := range entries {
		if entry.kind == bundleTypeConfig && strings.HasSuffix(entry.name, bundleConfigSuffix) && !strings.ContainsAny(entry.name, "/\\") {
			application = strings.TrimSuffix(entry.name, bundleConfigSuffix)
		}
	}
	if application == "" {
		return fmt.Errorf("%w: no runtime configuration names the application", ErrBadBundle)
	}
	bundle := &NetBundle{Main: application + ".dll", Own: []string{}, Libraries: []string{}, Files: len(entries)}
	found := false
	for _, entry := range entries {
		lower := strings.ToLower(entry.name)
		own := entry.name == bundle.Main || strings.HasPrefix(lower, strings.ToLower(application)+".")
		switch {
		case entry.kind == bundleTypeAssembly && own && strings.HasSuffix(lower, ".dll"):
			if err := e.bundleFile(file, entry); err != nil {
				return err
			}
			bundle.Own = append(bundle.Own, plain(entry.name))
			found = found || entry.name == bundle.Main
		case own:
		case frameworkFile(entry.name):
			bundle.Frameworks++
		default:
			bundle.Others++
			if library := plain(entry.name); library != "" && len(bundle.Libraries) < bundleShownLibrary {
				bundle.Libraries = append(bundle.Libraries, library)
			}
		}
	}
	if !found {
		return fmt.Errorf("%w: the application assembly is not in the bundle", ErrBadBundle)
	}
	sort.Strings(bundle.Own)
	sort.Strings(bundle.Libraries)
	e.manifest.Package = &Package{
		Format: FormatNetBundle, Name: plain(application), Depends: []string{}, Scripts: []Script{}, MainProgram: bundle.Main, NetBundle: bundle, Findings: bundle.findings(plain(application)),
	}
	return nil
}

func (b *NetBundle) findings(application string) []Finding {
	scope := fmt.Sprintf("这是一个 .NET 单文件发布的程序：一个原生的启动外壳，后面打包了 %d 个文件。应用自己的程序集是 %s，已取出来；入口在 %s，这次分析的是它。", b.Files, strings.Join(b.Own, "、"), b.Main)
	if len(b.Own) > 1 {
		scope += "其余自有程序集没有分析。"
	}
	if b.Frameworks > 0 {
		scope += fmt.Sprintf("另有 %d 个文件是随包携带的 .NET 运行时与框架库，没有分析。", b.Frameworks)
	}
	found := []Finding{{
		Category: "identity", Label: clip(application+" 单文件包", labelRunes), Summary: clip(scope, summaryRunes),
		Evidence:   []Evidence{{Source: "bundle manifest", Detail: clip(fmt.Sprintf("%d 个文件；自有程序集：%s；运行时与框架文件 %d 个", b.Files, strings.Join(b.Own, ", "), b.Frameworks), summaryRunes)}},
		Confidence: "observed",
	}}
	if b.Others == 0 {
		return found
	}
	summary := fmt.Sprintf("包里还带了 %d 个既不属于应用自己、也不属于 .NET 框架的文件（第三方库或数据），包括：%s", b.Others, strings.Join(b.Libraries, "、"))
	if b.Others > len(b.Libraries) {
		summary += " 等"
	}
	shown := b.Libraries
	return append(found, Finding{
		Category: "third_party", Label: fmt.Sprintf("随包 %d 个其他文件", b.Others), Summary: clip(summary+"。这些没有分析。", summaryRunes),
		Evidence:   []Evidence{{Source: "bundle manifest", Detail: clip(strings.Join(shown, ", "), summaryRunes)}},
		Confidence: "observed",
	})
}
