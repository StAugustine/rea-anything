package main

import (
	"bufio"
	"bytes"
	"compress/bzip2"
	"compress/zlib"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	FormatPKG = "pkg"

	xarMagic          = "xar!"
	xarHeaderBytes    = 28
	xarMaxTOCBytes    = 32 << 20
	xarMaxDepth       = 8
	xarMaxComponents  = 64
	xarPackageInfo    = "PackageInfo"
	xarScripts        = "Scripts"
	xarPayload        = "Payload"
	xarScriptsDir     = "scripts"
	pbzxMagic         = "pbzx"
	cpioMagicOld      = "070707"
	cpioOldHeaderSize = 76
)

type xarData struct {
	Length   int64 `xml:"length"`
	Offset   int64 `xml:"offset"`
	Size     int64 `xml:"size"`
	Encoding struct {
		Style string `xml:"style,attr"`
	} `xml:"encoding"`
}

type xarFile struct {
	Name  string    `xml:"name"`
	Type  string    `xml:"type"`
	Data  *xarData  `xml:"data"`
	Files []xarFile `xml:"file"`
}

type xarTOC struct {
	TOC struct {
		Signature struct {
			Certificates []string `xml:"KeyInfo>X509Data>X509Certificate"`
		} `xml:"signature"`
		Files []xarFile `xml:"file"`
	} `xml:"toc"`
}

type packageInfo struct {
	Identifier string `xml:"identifier,attr"`
	Version    string `xml:"version,attr"`
	Location   string `xml:"install-location,attr"`
	Auth       string `xml:"auth,attr"`
	Scripts    struct {
		Pre  []struct{} `xml:"preinstall"`
		Post []struct{} `xml:"postinstall"`
	} `xml:"scripts"`
}

type Component struct {
	Directory  string `json:"directory"`
	Identifier string `json:"identifier"`
	Version    string `json:"version"`
	Location   string `json:"install_location"`
	AsRoot     bool   `json:"as_root"`
}

type xarReader struct {
	extractor  *extractor
	file       *os.File
	heap       int64
	size       int64
	components []Component
	signer     string
}

func looksLikeOldCpio(head []byte) bool {
	return len(head) >= len(cpioMagicOld) && string(head[:len(cpioMagicOld)]) == cpioMagicOld
}

func octal(field []byte) (int64, error) {
	value, err := strconv.ParseInt(string(field), 8, 64)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("%w: bad cpio header", ErrBadPackage)
	}
	return value, nil
}

func (e *extractor) oldCpioArchive(reader io.Reader) error {
	header := make([]byte, cpioOldHeaderSize)
	for {
		if _, err := io.ReadFull(reader, header); err != nil {
			return fmt.Errorf("%w: truncated cpio", ErrBadPackage)
		}
		if !looksLikeOldCpio(header) {
			return fmt.Errorf("%w: bad cpio header", ErrBadPackage)
		}
		mode, err := octal(header[18:24])
		if err != nil {
			return err
		}
		nameBytes, err := octal(header[59:65])
		if err != nil {
			return err
		}
		size, err := octal(header[65:76])
		if err != nil {
			return err
		}
		if nameBytes < 1 || nameBytes > cpioMaxName {
			return fmt.Errorf("%w: bad cpio name length", ErrBadPackage)
		}
		rawName := make([]byte, nameBytes)
		if _, err := io.ReadFull(reader, rawName); err != nil {
			return fmt.Errorf("%w: truncated cpio", ErrBadPackage)
		}
		name := string(bytes.TrimRight(rawName, "\x00"))
		if name == cpioTrailer {
			return nil
		}
		if err := e.oldCpioEntry(reader, name, mode, size); err != nil {
			return err
		}
	}
}

func (e *extractor) oldCpioEntry(reader io.Reader, name string, mode, size int64) error {
	body := io.LimitReader(reader, size)
	var err error
	switch mode & cpioTypeMask {
	case cpioDirectory:
		err = e.directory(strings.TrimSuffix(name, "/"))
	case cpioRegular:
		err = e.file(name, body)
	case cpioSymlink:
		target, readErr := io.ReadAll(io.LimitReader(body, cpioMaxName))
		if readErr != nil {
			return readErr
		}
		err = e.link(name, string(target), false)
	default:
		err = fmt.Errorf("%w: %q", ErrUnsafeType, name)
	}
	if err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, body)
	return err
}

func (x *xarReader) member(data *xarData) (io.Reader, error) {
	if data == nil || data.Offset < 0 || data.Length < 0 || data.Offset > x.size-x.heap || data.Length > x.size-x.heap-data.Offset {
		return nil, fmt.Errorf("%w: a member lies outside the file", ErrBadPackage)
	}
	section := io.NewSectionReader(x.file, x.heap+data.Offset, data.Length)
	switch data.Encoding.Style {
	case "application/octet-stream", "":
		return section, nil
	case "application/x-gzip":
		inflated, err := zlib.NewReader(section)
		if err != nil {
			return nil, errors.Join(ErrBadPackage, err)
		}
		return inflated, nil
	case "application/x-bzip2":
		return bzip2.NewReader(section), nil
	}
	return nil, fmt.Errorf("%w: member encoding %q", ErrUnsupported, plain(data.Encoding.Style))
}

func (x *xarReader) unpackInto(prefix string, data *xarData) error {
	reader, err := x.member(data)
	if err != nil {
		return err
	}
	buffered := bufio.NewReaderSize(reader, 64<<10)
	if head, _ := buffered.Peek(len(pbzxMagic)); string(head) == pbzxMagic {
		return fmt.Errorf("%w: the payload uses the pbzx container", ErrUnsupported)
	}
	x.extractor.prefix = prefix
	err = x.extractor.stream(buffered, 0)
	x.extractor.prefix = ""
	return err
}

func (x *xarReader) component(directory string, files []xarFile) error {
	var info, scripts, payload *xarData
	for i := range files {
		switch files[i].Name {
		case xarPackageInfo:
			info = files[i].Data
		case xarScripts:
			scripts = files[i].Data
		case xarPayload:
			payload = files[i].Data
		}
	}
	if info == nil {
		return nil
	}
	if len(x.components) >= xarMaxComponents {
		return fmt.Errorf("%w: too many component packages", ErrBadPackage)
	}
	reader, err := x.member(info)
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(reader, maxControlBytes))
	if err != nil {
		return errors.Join(ErrBadPackage, err)
	}
	var parsed packageInfo
	if err := xml.Unmarshal(raw, &parsed); err != nil {
		return errors.Join(ErrBadPackage, err)
	}
	x.components = append(x.components, Component{
		Directory: directory, Identifier: plain(parsed.Identifier), Version: plain(parsed.Version),
		Location: plain(parsed.Location), AsRoot: parsed.Auth == "root",
	})
	if scripts != nil {
		if err := x.unpackInto(path.Join(xarScriptsDir, directory), scripts); err != nil {
			return err
		}
	}
	if payload != nil {
		return x.unpackInto(path.Join(debDataDir, directory), payload)
	}
	return nil
}

func (x *xarReader) walk(directory string, files []xarFile, depth int) error {
	if depth > xarMaxDepth {
		return fmt.Errorf("%w: %q", ErrTooDeep, directory)
	}
	if err := x.component(directory, files); err != nil {
		return err
	}
	for i := range files {
		if files[i].Type != "directory" {
			continue
		}
		name := files[i].Name
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
			return fmt.Errorf("%w: %q", ErrUnsafePath, name)
		}
		if err := x.walk(path.Join(directory, name), files[i].Files, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func signerName(certificates []string) string {
	if len(certificates) == 0 {
		return ""
	}
	der, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(certificates[0]), ""))
	if err != nil {
		return ""
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		return ""
	}
	return plain(certificate.Subject.CommonName)
}

func readXARContents(file *os.File, size int64) (xarTOC, int64, error) {
	header := make([]byte, xarHeaderBytes)
	if _, err := file.ReadAt(header, 0); err != nil || string(header[:4]) != xarMagic {
		return xarTOC{}, 0, fmt.Errorf("%w: not a xar archive", ErrBadPackage)
	}
	headerSize, compressed, expanded := int64(binary.BigEndian.Uint16(header[4:])), binary.BigEndian.Uint64(header[8:]), binary.BigEndian.Uint64(header[16:])
	if headerSize < xarHeaderBytes || compressed == 0 || compressed > xarMaxTOCBytes || expanded > xarMaxTOCBytes || headerSize+int64(compressed) > size {
		return xarTOC{}, 0, fmt.Errorf("%w: bad xar header", ErrBadPackage)
	}
	inflated, err := zlib.NewReader(io.NewSectionReader(file, headerSize, int64(compressed)))
	if err != nil {
		return xarTOC{}, 0, errors.Join(ErrBadPackage, err)
	}
	raw, err := io.ReadAll(io.LimitReader(inflated, xarMaxTOCBytes+1))
	if err != nil || len(raw) > xarMaxTOCBytes {
		return xarTOC{}, 0, errors.Join(fmt.Errorf("%w: unreadable or oversized table of contents", ErrBadPackage), err)
	}
	var contents xarTOC
	if err := xml.Unmarshal(raw, &contents); err != nil {
		return xarTOC{}, 0, errors.Join(ErrBadPackage, err)
	}
	return contents, headerSize + int64(compressed), nil
}

func (e *extractor) xarArchive(file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	contents, heap, err := readXARContents(file, info.Size())
	if err != nil {
		return err
	}
	reader := &xarReader{extractor: e, file: file, heap: heap, size: info.Size(), signer: signerName(contents.TOC.Signature.Certificates)}
	e.packaged = true
	if err := reader.walk("", contents.TOC.Files, 0); err != nil {
		return err
	}
	if len(reader.components) == 0 {
		return fmt.Errorf("%w: no component package with a PackageInfo", ErrBadPackage)
	}
	return e.describeInstaller(reader)
}

func (e *extractor) describeInstaller(reader *xarReader) error {
	first := reader.components[0]
	pkg := &Package{Format: FormatPKG, Name: first.Identifier, Version: first.Version, Architecture: "macOS", Depends: []string{}, Scripts: []Script{}, Findings: []Finding{}, Components: reader.components}
	if pkg.Name == "" {
		return fmt.Errorf("%w: PackageInfo names no identifier", ErrBadPackage)
	}
	for _, file := range e.manifest.Files {
		inside, isScript := strings.CutPrefix(file.Path, xarScriptsDir+"/")
		if !isScript || len(pkg.Scripts) >= maxListed*4 {
			continue
		}
		body, size, err := readCapped(filepath.Join(e.root, filepath.FromSlash(file.Path)), maxScriptBytes)
		if err != nil {
			return err
		}
		pkg.Scripts = append(pkg.Scripts, Script{Name: clip(plain(inside), sourceRunes), Size: size, Signals: signalsIn(body)})
	}
	pkg.describe(xarPackageInfo)
	where := fmt.Sprintf("安装器会把文件放到 %s", first.Location)
	if first.Location == "" {
		where = "PackageInfo 里没有写安装位置"
	}
	if first.AsRoot {
		where += "，并要求以管理员（root）权限安装"
	}
	if len(reader.components) > 1 {
		where += fmt.Sprintf("。这是一个由 %d 个组件包组成的安装器，这里列的是第一个", len(reader.components))
	}
	pkg.Findings = append(pkg.Findings, Finding{
		Category: "behavior", Label: "安装位置与权限", Summary: clip(where+"。", summaryRunes),
		Evidence:   []Evidence{{Source: xarPackageInfo, Detail: clip("install-location: "+first.Location+"; identifier: "+first.Identifier, summaryRunes)}},
		Confidence: "observed",
	})
	signature := Finding{Category: "signature", Label: "安装包没有签名", Confidence: "observed",
		Summary:  "安装包的目录里没有签名证书。没有签名的安装包，系统默认会拦下来。",
		Evidence: []Evidence{{Source: "xar table of contents", Detail: "没有 signature 元素"}},
	}
	if reader.signer != "" {
		signature.Label = "带安装包签名"
		signature.Summary = clip("安装包带有签名，证书上写的签名者是 "+reader.signer+"。这里只读出了证书上的名字，没有验证签名是否有效、证书是否被吊销，也没有检查公证。", summaryRunes)
		signature.Evidence = []Evidence{{Source: "xar table of contents", Detail: clip("第一张 X509 证书的 CommonName: "+reader.signer, summaryRunes)}}
	}
	pkg.Findings = append(pkg.Findings, signature)
	e.manifest.Package = pkg
	return nil
}
