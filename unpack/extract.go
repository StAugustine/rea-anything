package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	FormatZIP  = "zip"
	FormatTAR  = "tar"
	FormatGZIP = "gzip"

	tarMagicOffset = 257
	tarMagic       = "ustar"
	peekBytes      = 512
	gzipPayload    = "data"
	dirMode        = 0o755
	fileMode       = 0o644

	maxTrailingBytes = 1 << 20
	sniffBytes       = 16
)

var (
	ErrUnsupported  = errors.New("unsupported archive format")
	ErrUnsafePath   = errors.New("unsafe entry path")
	ErrUnsafeLink   = errors.New("link points outside the archive")
	ErrUnsafeType   = errors.New("entry is not a regular file, directory or link")
	ErrTooManyFiles = errors.New("too many entries")
	ErrFileTooLarge = errors.New("entry exceeds the per-file size limit")
	ErrTotalTooBig  = errors.New("contents exceed the total size limit")
	ErrTooDeep      = errors.New("entry path is nested too deeply")
	ErrTooManyWraps = errors.New("too many nested compression layers")
	ErrDuplicate    = errors.New("duplicate entry path")
	ErrThroughLink  = errors.New("entry path passes through a link")
	ErrOutputExists = errors.New("output directory is not empty")
)

type Limits struct {
	MaxTotalBytes int64
	MaxFileBytes  int64
	MaxFiles      int
	MaxPathDepth  int
	MaxLayers     int
}

func DefaultLimits() Limits {
	return Limits{MaxTotalBytes: 1 << 30, MaxFileBytes: 512 << 20, MaxFiles: 20_000, MaxPathDepth: 32, MaxLayers: 3}
}

func (l Limits) validate() error {
	if l.MaxTotalBytes <= 0 || l.MaxFileBytes <= 0 || l.MaxFiles <= 0 || l.MaxPathDepth <= 0 || l.MaxLayers <= 0 {
		return fmt.Errorf("every limit must be positive, got %+v", l)
	}
	return nil
}

type File struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

type Manifest struct {
	Format       string   `json:"format"`
	Layers       []string `json:"layers"`
	Files        []File   `json:"files"`
	Directories  int      `json:"directories"`
	SkippedLinks []string `json:"skipped_links"`
	TotalBytes   int64    `json:"total_bytes"`
	Package      *Package `json:"package,omitempty"`
}

type extractor struct {
	root     string
	limits   Limits
	manifest Manifest
	seen     map[string]bool
	links    map[string]bool
	entries  int
	prefix   string
	packaged bool
	skipped  int64
}

func cleanEntryPath(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, "\x00\\") || strings.HasPrefix(name, "/") {
		return "", fmt.Errorf("%w: %q", ErrUnsafePath, name)
	}
	if len(name) >= 2 && name[1] == ':' {
		return "", fmt.Errorf("%w: %q", ErrUnsafePath, name)
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return "", fmt.Errorf("%w: %q", ErrUnsafePath, name)
		}
	}
	cleaned := path.Clean(name)
	if cleaned == "." || !filepath.IsLocal(filepath.FromSlash(cleaned)) {
		return "", fmt.Errorf("%w: %q", ErrUnsafePath, name)
	}
	return cleaned, nil
}

func (e *extractor) admit(name string) (string, error) {
	cleaned, err := cleanEntryPath(name)
	if err != nil {
		return "", err
	}
	cleaned = path.Join(e.prefix, cleaned)
	e.entries++
	if e.entries > e.limits.MaxFiles {
		return "", fmt.Errorf("%w: more than %d", ErrTooManyFiles, e.limits.MaxFiles)
	}
	parts := strings.Split(cleaned, "/")
	if len(parts) > e.limits.MaxPathDepth {
		return "", fmt.Errorf("%w: %q", ErrTooDeep, cleaned)
	}
	for i := 1; i <= len(parts); i++ {
		if e.links[strings.Join(parts[:i], "/")] {
			return "", fmt.Errorf("%w: %q", ErrThroughLink, cleaned)
		}
	}
	return cleaned, nil
}

func (e *extractor) claim(cleaned string) error {
	if e.seen[cleaned] {
		return fmt.Errorf("%w: %q", ErrDuplicate, cleaned)
	}
	e.seen[cleaned] = true
	return nil
}

func (e *extractor) directory(name string) error {
	if path.Clean(name) == "." && name != "" && !strings.ContainsAny(name, "\x00\\") {
		return nil
	}
	cleaned, err := e.admit(name)
	if err != nil {
		return err
	}
	if e.seen[cleaned] {
		return nil
	}
	e.seen[cleaned] = true
	e.manifest.Directories++
	return os.MkdirAll(filepath.Join(e.root, filepath.FromSlash(cleaned)), dirMode)
}

func (e *extractor) link(name, target string, hard bool) error {
	cleaned, err := e.admit(name)
	if err != nil {
		return err
	}
	if err := e.claim(cleaned); err != nil {
		return err
	}
	base := path.Dir(cleaned)
	if hard {
		base = "."
	}
	if e.packaged && !hard && path.IsAbs(target) && !strings.ContainsAny(target, "\x00\\") {
		e.links[cleaned] = true
		e.manifest.SkippedLinks = append(e.manifest.SkippedLinks, cleaned)
		return nil
	}
	resolved := path.Join(base, target)
	if target == "" || strings.HasPrefix(target, "/") || strings.ContainsAny(target, "\x00\\") || !filepath.IsLocal(filepath.FromSlash(resolved)) {
		return fmt.Errorf("%w: %q -> %q", ErrUnsafeLink, cleaned, target)
	}
	e.links[cleaned] = true
	e.manifest.SkippedLinks = append(e.manifest.SkippedLinks, cleaned)
	return nil
}

func (e *extractor) file(name string, content io.Reader) (err error) {
	cleaned, err := e.admit(name)
	if err != nil {
		return err
	}
	if err := e.claim(cleaned); err != nil {
		return err
	}
	target := filepath.Join(e.root, filepath.FromSlash(cleaned))
	if err := os.MkdirAll(filepath.Dir(target), dirMode); err != nil {
		return err
	}
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	remaining := e.limits.MaxTotalBytes - e.manifest.TotalBytes
	allowed := min(e.limits.MaxFileBytes, remaining)
	written, err := io.Copy(out, io.LimitReader(content, allowed+1))
	if err != nil {
		return fmt.Errorf("read %q: %w", cleaned, err)
	}
	if written > allowed {
		if allowed == remaining {
			return fmt.Errorf("%w: more than %d bytes", ErrTotalTooBig, e.limits.MaxTotalBytes)
		}
		return fmt.Errorf("%w: %q is over %d bytes", ErrFileTooLarge, cleaned, e.limits.MaxFileBytes)
	}
	e.manifest.TotalBytes += written
	e.manifest.Files = append(e.manifest.Files, File{Path: cleaned, Size: written})
	return nil
}

func (e *extractor) zipEntry(entry *zip.File) (err error) {
	mode := entry.Mode()
	switch {
	case mode.IsDir() || strings.HasSuffix(entry.Name, "/"):
		return e.directory(strings.TrimSuffix(entry.Name, "/"))
	case mode&fs.ModeSymlink != 0:
		reader, err := entry.Open()
		if err != nil {
			return err
		}
		target, readErr := io.ReadAll(io.LimitReader(reader, 4096))
		if err := errors.Join(readErr, reader.Close()); err != nil {
			return err
		}
		return e.link(entry.Name, string(target), false)
	case !mode.IsRegular():
		return fmt.Errorf("%w: %q", ErrUnsafeType, entry.Name)
	}
	reader, err := entry.Open()
	if err != nil {
		return fmt.Errorf("open %q: %w", entry.Name, err)
	}
	defer func() { err = errors.Join(err, reader.Close()) }()
	return e.file(entry.Name, reader)
}

func (e *extractor) zipArchive(file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	archive, err := zip.NewReader(file, info.Size())
	if err != nil {
		return fmt.Errorf("read zip: %w", err)
	}
	if len(archive.File) > e.limits.MaxFiles {
		return fmt.Errorf("%w: %d listed, limit %d", ErrTooManyFiles, len(archive.File), e.limits.MaxFiles)
	}
	for _, entry := range archive.File {
		if err := e.zipEntry(entry); err != nil {
			return err
		}
	}
	return nil
}

func (e *extractor) tarArchive(stream io.Reader) error {
	reader := tar.NewReader(stream)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read tar: %w", err)
		}
		switch header.Typeflag {
		case tar.TypeDir:
			err = e.directory(strings.TrimSuffix(header.Name, "/"))
		case tar.TypeReg:
			err = e.file(header.Name, reader)
		case tar.TypeSymlink:
			err = e.link(header.Name, header.Linkname, false)
		case tar.TypeLink:
			err = e.link(header.Name, header.Linkname, true)
		case tar.TypeXGlobalHeader, tar.TypeXHeader, tar.TypeGNULongName, tar.TypeGNULongLink:
			continue
		default:
			err = fmt.Errorf("%w: %q", ErrUnsafeType, header.Name)
		}
		if err != nil {
			return err
		}
	}
}

func finish(format string, compressed io.Reader) error {
	extra, err := io.Copy(io.Discard, io.LimitReader(compressed, maxTrailingBytes+1))
	if err != nil {
		return fmt.Errorf("read %s: %w", format, err)
	}
	if extra > maxTrailingBytes {
		return fmt.Errorf("%w: data continues after the archive inside the %s stream", ErrTotalTooBig, format)
	}
	return nil
}

func looksLikeTar(head []byte) bool {
	return len(head) >= tarMagicOffset+len(tarMagic) && string(head[tarMagicOffset:tarMagicOffset+len(tarMagic)]) == tarMagic
}

func looksLikeGzip(head []byte) bool {
	return len(head) >= 2 && head[0] == 0x1f && head[1] == 0x8b
}

func buffer(source io.Reader) *bufio.Reader {
	return bufio.NewReaderSize(source, 64<<10)
}

func (e *extractor) layer(format string, decompressed io.Reader, depth int) error {
	inner := buffer(decompressed)
	if err := e.stream(inner, depth); err != nil {
		return err
	}
	return finish(format, inner)
}

func (e *extractor) enter(format string, depth int) error {
	if depth >= e.limits.MaxLayers {
		return fmt.Errorf("%w: limit %d", ErrTooManyWraps, e.limits.MaxLayers)
	}
	e.manifest.Layers = append(e.manifest.Layers, format)
	return nil
}

func (e *extractor) stream(buffered *bufio.Reader, depth int) error {
	head, err := buffered.Peek(peekBytes)
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read archive: %w", err)
	}
	switch {
	case looksLikeGzip(head):
		if err := e.enter(FormatGZIP, depth); err != nil {
			return err
		}
		inner, err := gzip.NewReader(buffered)
		if err != nil {
			return fmt.Errorf("read gzip: %w", err)
		}
		inner.Multistream(false)
		return errors.Join(e.layer(FormatGZIP, inner, depth+1), inner.Close())
	case looksLikeXZ(head):
		if err := e.enter(FormatXZ, depth); err != nil {
			return err
		}
		inner, err := xzReader(buffered, head)
		if err != nil {
			return err
		}
		return e.layer(FormatXZ, inner, depth+1)
	case looksLikeZstd(head):
		if err := e.enter(FormatZstd, depth); err != nil {
			return err
		}
		inner, err := zstdReader(buffered)
		if err != nil {
			return err
		}
		defer inner.Close()
		return e.layer(FormatZstd, inner, depth+1)
	case looksLikeTar(head):
		if err := e.enter(FormatTAR, depth); err != nil {
			return err
		}
		return e.tarArchive(buffered)
	case looksLikeCpio(head):
		if err := e.enter(FormatCPIO, depth); err != nil {
			return err
		}
		return e.cpioArchive(buffered)
	case looksLikeOldCpio(head):
		if err := e.enter(FormatCPIO, depth); err != nil {
			return err
		}
		return e.oldCpioArchive(buffered)
	case e.packaged:
		return fmt.Errorf("%w: a package member is not an archive", ErrBadPackage)
	case depth > 0:
		return e.file(gzipPayload, buffered)
	}
	return ErrUnsupported
}

func prepareOutput(dir string) error {
	entries, err := os.ReadDir(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return os.MkdirAll(dir, dirMode)
	case err != nil:
		return err
	case len(entries) > 0:
		return fmt.Errorf("%w: %s", ErrOutputExists, dir)
	}
	return nil
}

func Extract(archivePath, outDir string, limits Limits) (manifest Manifest, err error) {
	if err := limits.validate(); err != nil {
		return Manifest{}, err
	}
	file, err := os.Open(archivePath)
	if err != nil {
		return Manifest{}, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if err := prepareOutput(outDir); err != nil {
		return Manifest{}, err
	}
	e := &extractor{root: outDir, limits: limits, seen: map[string]bool{}, links: map[string]bool{}}
	e.manifest.Files, e.manifest.SkippedLinks, e.manifest.Layers = []File{}, []string{}, []string{}
	magic := make([]byte, sniffBytes)
	read, _ := io.ReadFull(file, magic)
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return Manifest{}, err
	}
	switch {
	case read >= 2 && string(magic[:2]) == "PK":
		e.manifest.Layers = append(e.manifest.Layers, FormatZIP)
		err = e.zipArchive(file)
	case read >= len(debMagic) && string(magic[:len(debMagic)]) == debMagic:
		e.manifest.Layers = append(e.manifest.Layers, FormatDEB)
		err = e.debArchive(file)
	case read == sniffBytes && string(magic[:4]) == "\x7fELF" && string(magic[8:11]) == "AI\x02":
		e.manifest.Layers = append(e.manifest.Layers, FormatAppImage)
		err = e.appImage(file)
	case read >= 2 && string(magic[:2]) == "MZ" && bundleHeaderOffset(file, fileSize(file)) > 0:
		e.manifest.Layers = append(e.manifest.Layers, FormatNetBundle)
		err = e.netBundle(file, bundleHeaderOffset(file, fileSize(file)))
	case read >= 2 && string(magic[:2]) == "MZ" && nsisOffset(file, fileSize(file)) >= 0:
		e.manifest.Layers = append(e.manifest.Layers, FormatNSIS)
		err = e.nsisInstaller(file, nsisOffset(file, fileSize(file)))
	case read >= 2 && string(magic[:2]) == "MZ" && innoFound(file):
		e.manifest.Layers = append(e.manifest.Layers, FormatInno)
		data, files, _ := innoTable(file, fileSize(file))
		err = e.innoInstaller(file, data, files)
	case read >= len(xarMagic) && string(magic[:len(xarMagic)]) == xarMagic:
		e.manifest.Layers = append(e.manifest.Layers, FormatPKG)
		err = e.xarArchive(file)
	case read >= len(sevenZipMagic) && string(magic[:len(sevenZipMagic)]) == sevenZipMagic:
		e.manifest.Layers = append(e.manifest.Layers, FormatSevenZip)
		err = e.sevenZipArchive(file)
	case read >= len(cfbMagic) && string(magic[:len(cfbMagic)]) == string(cfbMagic):
		e.manifest.Layers = append(e.manifest.Layers, FormatMSI)
		err = e.msiArchive(file)
	case looksLikeUDIF(file, fileSize(file)):
		e.manifest.Layers = append(e.manifest.Layers, FormatDMG)
		err = e.dmgArchive(file)
	case read >= len(rpmMagic) && string(magic[:len(rpmMagic)]) == rpmMagic:
		e.manifest.Layers = append(e.manifest.Layers, FormatRPM)
		err = e.rpmArchive(file)
	default:
		err = e.stream(buffer(file), 0)
	}
	if err != nil {
		return Manifest{}, errors.Join(err, os.RemoveAll(outDir))
	}
	e.manifest.Format = e.manifest.Layers[0]
	if err := errors.Join(e.describePackage(), e.describeBundle()); err != nil {
		return Manifest{}, errors.Join(err, os.RemoveAll(outDir))
	}
	return e.manifest, nil
}

func fileSize(file *os.File) int64 {
	info, err := file.Stat()
	if err != nil {
		return 0
	}
	return info.Size()
}

func innoFound(file *os.File) bool {
	_, _, found := innoTable(file, fileSize(file))
	return found
}
