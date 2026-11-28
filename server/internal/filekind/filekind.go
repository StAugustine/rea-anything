package filekind

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

type Kind string

const (
	APK       Kind = "apk"
	AAB       Kind = "aab"
	XAPK      Kind = "xapk"
	APKS      Kind = "apks"
	IPA       Kind = "ipa"
	JAR       Kind = "jar"
	WAR       Kind = "war"
	Electron  Kind = "electron"
	ZIP       Kind = "zip"
	ASAR      Kind = "asar"
	ELF       Kind = "elf"
	AppImage  Kind = "appimage"
	PE        Kind = "pe"
	DotNet    Kind = "dotnet"
	NSIS      Kind = "nsis"
	Inno      Kind = "inno"
	NetBundle Kind = "netbundle"
	MachO     Kind = "macho"
	TAR       Kind = "tar"
	GZIP      Kind = "gzip"
	XZ        Kind = "xz"
	DEB       Kind = "deb"
	RPM       Kind = "rpm"
	SevenZip  Kind = "7z"
	DMG       Kind = "dmg"
	XAR       Kind = "pkg"
	MSI       Kind = "msi"
)

const (
	MaxArchiveEntries = 200_000

	headBytes        = 512
	tarMagicOffset   = 257
	peOffsetField    = 0x3c
	maxPEHeaderStart = 1 << 20
	maxFatSlices     = 30
	dmgTrailerBytes  = 512
	appImageOffset   = 8
)

var ErrUnknown = errors.New("unrecognized file type")

var all = []Kind{APK, AAB, XAPK, APKS, IPA, JAR, WAR, Electron, ZIP, ASAR, ELF, AppImage, PE, DotNet, NetBundle, NSIS, Inno, MachO, TAR, GZIP, XZ, DEB, RPM, SevenZip, DMG, XAR, MSI}

func All() []Kind {
	return append([]Kind{}, all...)
}

func Known(kind string) bool {
	for _, known := range all {
		if string(known) == kind {
			return true
		}
	}
	return false
}

type Set map[Kind]bool

func NewSet(kinds ...Kind) Set {
	set := make(Set, len(kinds))
	for _, kind := range kinds {
		set[kind] = true
	}
	return set
}

func ParseSet(list string) (Set, error) {
	set := Set{}
	for _, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if !Known(item) {
			return nil, fmt.Errorf("unknown file kind %q", item)
		}
		set[Kind(item)] = true
	}
	if len(set) == 0 {
		return nil, errors.New("at least one file kind is required")
	}
	return set, nil
}

func (s Set) Names() []string {
	names := make([]string, 0, len(s))
	for kind := range s {
		names = append(names, string(kind))
	}
	sort.Strings(names)
	return names
}

func hasPrefixAt(head []byte, offset int, magic string) bool {
	return len(head) >= offset+len(magic) && string(head[offset:offset+len(magic)]) == magic
}

func isMachO(head []byte) bool {
	if len(head) < 8 {
		return false
	}
	switch binary.BigEndian.Uint32(head) {
	case 0xfeedface, 0xfeedfacf, 0xcefaedfe, 0xcffaedfe:
		return true
	case 0xcafebabe, 0xcafebabf:
		slices := binary.BigEndian.Uint32(head[4:])
		return slices > 0 && slices <= maxFatSlices
	}
	return false
}

func isPE(file io.ReaderAt, head []byte) bool {
	if !hasPrefixAt(head, 0, "MZ") || len(head) < peOffsetField+4 {
		return false
	}
	start := int64(binary.LittleEndian.Uint32(head[peOffsetField:]))
	if start <= 0 || start > maxPEHeaderStart {
		return false
	}
	signature := make([]byte, 4)
	if _, err := file.ReadAt(signature, start); err != nil {
		return false
	}
	return bytes.Equal(signature, []byte("PE\x00\x00"))
}

const (
	peOptionalStart     = 24
	pe32Magic           = 0x10b
	pe32PlusMagic       = 0x20b
	pe32Directories     = 96
	pe32PlusDirectories = 112
	cliDirectory        = 14
	peHeaderBytes       = peOptionalStart + pe32PlusDirectories + (cliDirectory+1)*8
)

func isManagedPE(file io.ReaderAt, head []byte) bool {
	if !isPE(file, head) {
		return false
	}
	start := int64(binary.LittleEndian.Uint32(head[peOffsetField:]))
	header := make([]byte, peHeaderBytes)
	if read, err := file.ReadAt(header, start); read < len(header) && err != nil {
		return false
	}
	directories := 0
	switch binary.LittleEndian.Uint16(header[peOptionalStart:]) {
	case pe32Magic:
		directories = peOptionalStart + pe32Directories
	case pe32PlusMagic:
		directories = peOptionalStart + pe32PlusDirectories
	default:
		return false
	}
	if binary.LittleEndian.Uint32(header[directories-4:]) <= cliDirectory {
		return false
	}
	entry := header[directories+cliDirectory*8:]
	return binary.LittleEndian.Uint32(entry) != 0 && binary.LittleEndian.Uint32(entry[4:]) != 0
}

const (
	peSectionCountAt   = 6
	peOptionalSizeAt   = 20
	peSectionBytes     = 40
	peMaxSections      = 96
	peSectionRawAt     = 16
	installerHeadBytes = 4096
	maxResourceBytes   = 8 << 20
	nsisSignature      = "\xef\xbe\xad\xdeNullsoftInst"
	innoLoaderTable    = "rDlPtS"
)

var innoDataMarkers = []string{"zlb\x1a", "idska32\x1a"}

type peLayout struct {
	overlay        int64
	resourceOffset int64
	resourceBytes  int64
}

func readPELayout(file io.ReaderAt, head []byte) (peLayout, bool) {
	if !isPE(file, head) {
		return peLayout{}, false
	}
	start := int64(binary.LittleEndian.Uint32(head[peOffsetField:]))
	fixed := make([]byte, peOptionalStart)
	if _, err := file.ReadAt(fixed, start); err != nil {
		return peLayout{}, false
	}
	sections := int(binary.LittleEndian.Uint16(fixed[peSectionCountAt:]))
	if sections == 0 || sections > peMaxSections {
		return peLayout{}, false
	}
	table := make([]byte, sections*peSectionBytes)
	if _, err := file.ReadAt(table, start+peOptionalStart+int64(binary.LittleEndian.Uint16(fixed[peOptionalSizeAt:]))); err != nil {
		return peLayout{}, false
	}
	var layout peLayout
	for i := 0; i < sections; i++ {
		section := table[i*peSectionBytes:]
		size, offset := int64(binary.LittleEndian.Uint32(section[peSectionRawAt:])), int64(binary.LittleEndian.Uint32(section[peSectionRawAt+4:]))
		layout.overlay = max(layout.overlay, offset+size)
		if string(bytes.TrimRight(section[:8], "\x00")) == ".rsrc" {
			layout.resourceOffset, layout.resourceBytes = offset, min(size, maxResourceBytes)
		}
	}
	return layout, true
}

func readUpTo(file io.ReaderAt, offset, length int64) []byte {
	data := make([]byte, length)
	read, _ := file.ReadAt(data, offset)
	return data[:read]
}

func installerKind(file io.ReaderAt, head []byte) (Kind, bool) {
	layout, ok := readPELayout(file, head)
	if !ok {
		return "", false
	}
	overlay := readUpTo(file, layout.overlay, installerHeadBytes)
	if bytes.Contains(overlay, []byte(nsisSignature)) {
		return NSIS, true
	}
	for _, marker := range innoDataMarkers {
		if bytes.HasPrefix(overlay, []byte(marker)) {
			return Inno, true
		}
	}
	if layout.resourceBytes > 0 && bytes.Contains(readUpTo(file, layout.resourceOffset, layout.resourceBytes), []byte(innoLoaderTable)) {
		return Inno, true
	}
	return "", false
}

const (
	bundleScanBytes  = 64 << 20
	bundleChunkBytes = 1 << 20
)

var bundleSignature = []byte{
	0x8b, 0x12, 0x02, 0xb9, 0x6a, 0x61, 0x20, 0x38, 0x72, 0x7b, 0x93, 0x02, 0x14, 0xd7, 0xa0, 0x32,
	0x13, 0xf5, 0xb9, 0xe6, 0xef, 0xae, 0x33, 0x18, 0xee, 0x3b, 0x2d, 0xce, 0x24, 0xb3, 0x6a, 0xae,
}

func isNetBundle(file io.ReaderAt, size int64) bool {
	keep := len(bundleSignature) + 8
	window := make([]byte, 0, bundleChunkBytes+keep)
	for offset := int64(0); offset < min(size, bundleScanBytes); offset += bundleChunkBytes {
		window = append(window, readUpTo(file, offset, bundleChunkBytes)...)
		if at := bytes.Index(window, bundleSignature); at >= 8 {
			header := int64(binary.LittleEndian.Uint64(window[at-8:]))
			return header > 0 && header < size
		}
		if len(window) > keep {
			window = append(window[:0], window[len(window)-keep:]...)
		}
	}
	return false
}

func isASAR(head []byte) bool {
	if len(head) < 16 {
		return false
	}
	pickle := binary.LittleEndian.Uint32(head)
	headerSize := binary.LittleEndian.Uint32(head[4:])
	jsonSize := binary.LittleEndian.Uint32(head[12:])
	return pickle == 4 && headerSize > 8 && jsonSize > 0 && jsonSize < headerSize && hasPrefixAt(head, 16, "{")
}

func isDMG(file io.ReaderAt, size int64) bool {
	if size < dmgTrailerBytes {
		return false
	}
	magic := make([]byte, 4)
	if _, err := file.ReadAt(magic, size-dmgTrailerBytes); err != nil {
		return false
	}
	return string(magic) == "koly"
}

type zipTraits struct {
	manifest, dex, bundleConfig, baseManifest, tocPB, javaManifest, class, webInf, asar bool
	rootAPK, payloadApp, xapkManifest                                                   bool
}

func (t *zipTraits) observe(name string) {
	lower := strings.ToLower(name)
	switch name {
	case "AndroidManifest.xml":
		t.manifest = true
	case "classes.dex":
		t.dex = true
	case "BundleConfig.pb":
		t.bundleConfig = true
	case "base/manifest/AndroidManifest.xml":
		t.baseManifest = true
	case "toc.pb":
		t.tocPB = true
	case "META-INF/MANIFEST.MF":
		t.javaManifest = true
	case "manifest.json":
		t.xapkManifest = true
	}
	switch {
	case strings.HasPrefix(name, "WEB-INF/"):
		t.webInf = true
	case strings.HasSuffix(lower, ".class"):
		t.class = true
	case strings.HasSuffix(lower, "/app.asar") && (strings.Contains(lower, "/resources/") || strings.HasPrefix(lower, "resources/")):
		t.asar = true
	case strings.HasSuffix(lower, ".apk") && !strings.Contains(strings.TrimPrefix(name, "splits/"), "/"):
		t.rootAPK = true
	case strings.HasPrefix(name, "Payload/") && strings.Contains(name, ".app/"):
		t.payloadApp = true
	}
}

func (t zipTraits) kind() Kind {
	switch {
	case t.manifest && t.dex:
		return APK
	case t.bundleConfig && t.baseManifest:
		return AAB
	case t.tocPB && t.rootAPK:
		return APKS
	case t.xapkManifest && t.rootAPK:
		return XAPK
	case t.payloadApp:
		return IPA
	case t.webInf:
		return WAR
	case t.javaManifest && t.class:
		return JAR
	case t.asar:
		return Electron
	}
	return ZIP
}

func zipKind(file *os.File, size int64) (Kind, error) {
	archive, err := zip.NewReader(file, size)
	if err != nil || len(archive.File) > MaxArchiveEntries {
		return "", ErrUnknown
	}
	var traits zipTraits
	for _, entry := range archive.File {
		traits.observe(entry.Name)
	}
	return traits.kind(), nil
}

func Detect(path string) (kind Kind, err error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open upload: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	info, err := file.Stat()
	if err != nil {
		return "", fmt.Errorf("stat upload: %w", err)
	}
	head := make([]byte, headBytes)
	read, err := file.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read upload: %w", err)
	}
	head = head[:read]
	switch {
	case hasPrefixAt(head, 0, "PK\x03\x04"), hasPrefixAt(head, 0, "PK\x05\x06"):
		return zipKind(file, info.Size())
	case hasPrefixAt(head, 0, "\x7fELF"):
		if hasPrefixAt(head, appImageOffset, "AI\x02") {
			return AppImage, nil
		}
		return ELF, nil
	case isManagedPE(file, head):
		return DotNet, nil
	case isPE(file, head):
		if installer, found := installerKind(file, head); found {
			return installer, nil
		}
		if isNetBundle(file, info.Size()) {
			return NetBundle, nil
		}
		return PE, nil
	case isMachO(head):
		return MachO, nil
	case hasPrefixAt(head, 0, "!<arch>\ndebian-binary"):
		return DEB, nil
	case hasPrefixAt(head, 0, "\xed\xab\xee\xdb"):
		return RPM, nil
	case hasPrefixAt(head, 0, "7z\xbc\xaf\x27\x1c"):
		return SevenZip, nil
	case hasPrefixAt(head, 0, "\xfd7zXZ\x00"):
		return XZ, nil
	case hasPrefixAt(head, 0, "\x1f\x8b"):
		return GZIP, nil
	case hasPrefixAt(head, 0, "xar!"):
		return XAR, nil
	case hasPrefixAt(head, 0, "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1"):
		return MSI, nil
	case hasPrefixAt(head, tarMagicOffset, "ustar"):
		return TAR, nil
	case isASAR(head):
		return ASAR, nil
	case isDMG(file, info.Size()):
		return DMG, nil
	}
	return "", ErrUnknown
}
