package main

import (
	"archive/zip"
	"bufio"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

const (
	androidManifestPath  = "AndroidManifest.xml"
	platformAndroid      = "android"
	subjectRunes         = 120
	directoryHeaderMagic = 0x02014b50
	directoryHeaderBytes = 46
	localHeaderMagic     = 0x04034b50
	localHeaderBytes     = 30
	maxDirectoryBytes    = 64 << 20
	maxDirectoryEntries  = 200000
)

type Identity struct {
	Platform   string `json:"platform"`
	Identifier string `json:"identifier"`
	Version    string `json:"version"`
	Build      string `json:"build"`
	Signer     string `json:"signer"`
	Verified   bool   `json:"verified"`
	Team       string `json:"team,omitempty"`
	Unverified string `json:"unverified,omitempty"`
}

type APK struct {
	Identity Identity `json:"identity"`
	Finding  Finding  `json:"finding"`
}

func unverifiedReason(err error) (code, words string) {
	switch {
	case errors.Is(err, ErrNoSigningBlock):
		return "no_v2_signature", "文件里没有 v2 或 v3 签名（可能没有签名，或只有旧的 v1 签名，这里不验证 v1）"
	case errors.Is(err, ErrSignatureMismatch):
		return "mismatch", "签名对不上：文件在签名之后被改过，或者签名与密钥、证书不匹配"
	case errors.Is(err, ErrUnsupportedSignature):
		return "unsupported", "签名或压缩包用了这里不支持的形式（多个签名者、不认识的算法、过大的密钥、zip64，或目录不紧贴文件末尾）"
	}
	return "malformed", "签名块读不出来"
}

func readAndroidManifest(file io.ReaderAt, size int64) (AndroidManifest, error) {
	layout, err := findDirectory(file, size)
	if err != nil {
		return AndroidManifest{}, errors.Join(ErrBadManifest, err)
	}
	directoryBytes := layout.end - layout.directory
	if directoryBytes > maxDirectoryBytes {
		return AndroidManifest{}, fmt.Errorf("%w: central directory of %d bytes", ErrBadManifest, directoryBytes)
	}
	reader := bufio.NewReaderSize(io.NewSectionReader(file, layout.directory, directoryBytes), 64<<10)
	head := make([]byte, directoryHeaderBytes)
	found, entries := false, 0
	var method uint16
	var packed, plainBytes, local int64
	for {
		if _, err := io.ReadFull(reader, head); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return AndroidManifest{}, errors.Join(ErrBadManifest, err)
		}
		entries++
		if binary.LittleEndian.Uint32(head) != directoryHeaderMagic || entries > maxDirectoryEntries {
			return AndroidManifest{}, ErrBadManifest
		}
		nameBytes := int(binary.LittleEndian.Uint16(head[28:]))
		rest := int(binary.LittleEndian.Uint16(head[30:])) + int(binary.LittleEndian.Uint16(head[32:]))
		name := make([]byte, nameBytes)
		if _, err := io.ReadFull(reader, name); err != nil {
			return AndroidManifest{}, errors.Join(ErrBadManifest, err)
		}
		if _, err := reader.Discard(rest); err != nil {
			return AndroidManifest{}, errors.Join(ErrBadManifest, err)
		}
		if string(name) != androidManifestPath {
			continue
		}
		if found {
			return AndroidManifest{}, fmt.Errorf("%w: more than one %s", ErrBadManifest, androidManifestPath)
		}
		found = true
		method = binary.LittleEndian.Uint16(head[10:])
		packed = int64(binary.LittleEndian.Uint32(head[20:]))
		plainBytes = int64(binary.LittleEndian.Uint32(head[24:]))
		local = int64(binary.LittleEndian.Uint32(head[42:]))
	}
	if !found {
		return AndroidManifest{}, fmt.Errorf("%w: no %s", ErrBadManifest, androidManifestPath)
	}
	if packed > axmlMaxBytes || plainBytes > axmlMaxBytes {
		return AndroidManifest{}, ErrBadManifest
	}
	localHead := make([]byte, localHeaderBytes)
	if _, err := file.ReadAt(localHead, local); err != nil || binary.LittleEndian.Uint32(localHead) != localHeaderMagic {
		return AndroidManifest{}, errors.Join(ErrBadManifest, err)
	}
	start := local + localHeaderBytes + int64(binary.LittleEndian.Uint16(localHead[26:])) + int64(binary.LittleEndian.Uint16(localHead[28:]))
	if start+packed > layout.directory {
		return AndroidManifest{}, ErrBadManifest
	}
	var body io.Reader = io.NewSectionReader(file, start, packed)
	switch method {
	case zip.Store:
	case zip.Deflate:
		body = flate.NewReader(body)
	default:
		return AndroidManifest{}, fmt.Errorf("%w: compression method %d", ErrBadManifest, method)
	}
	data, err := io.ReadAll(io.LimitReader(body, axmlMaxBytes+1))
	if err != nil {
		return AndroidManifest{}, errors.Join(ErrBadManifest, err)
	}
	return ParseAndroidManifest(data)
}

func describeAPK(manifest AndroidManifest, signer Signer, verifyErr error) APK {
	identity := Identity{Platform: platformAndroid, Identifier: manifest.Package, Version: manifest.VersionName}
	if manifest.VersionCode > 0 {
		identity.Build = fmt.Sprint(manifest.VersionCode)
	}
	version := "清单里没有写版本"
	switch {
	case identity.Version != "" && identity.Build != "":
		version = fmt.Sprintf("版本 %s（versionCode %s）", identity.Version, identity.Build)
	case identity.Version != "":
		version = "版本 " + identity.Version
	case identity.Build != "":
		version = "versionCode " + identity.Build
	}
	manifestEvidence := Evidence{Source: androidManifestPath, Detail: clip(fmt.Sprintf("package: %s; versionName: %s; versionCode: %s", identity.Identifier, identity.Version, identity.Build), summaryRunes)}
	finding := Finding{Category: "identity", Label: "包名与签名", Confidence: "observed", Evidence: []Evidence{manifestEvidence}}
	if verifyErr != nil {
		code, words := unverifiedReason(verifyErr)
		identity.Unverified = code
		finding.Summary = clip(fmt.Sprintf("包名 %s，%s。签名没有验证通过：%s。包名是文件自己写的，所以不能据此判断它和别的上传是不是同一个应用。", identity.Identifier, version, words), summaryRunes)
		return APK{Identity: identity, Finding: finding}
	}
	identity.Signer, identity.Verified = signer.Certificate, true
	finding.Summary = clip(fmt.Sprintf("包名 %s，%s。%s 签名验证通过：文件由证书指纹 %s 对应的密钥签名，签名覆盖的内容（除签名块本身以外的整个文件）没有被改过。这说明的是「同一把签名密钥」，不说明签名的人是谁。", identity.Identifier, version, signer.Scheme, signer.Certificate), summaryRunes)
	finding.Evidence = append(finding.Evidence, Evidence{
		Source: "APK Signing Block",
		Detail: clip(fmt.Sprintf("scheme: %s; certificate sha256: %s; subject (self-declared): %s", signer.Scheme, signer.Certificate, clip(plain(signer.Subject), subjectRunes)), summaryRunes),
	})
	return APK{Identity: identity, Finding: finding}
}

func InspectAPK(path string) (found APK, err error) {
	file, err := os.Open(path)
	if err != nil {
		return APK{}, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	info, err := file.Stat()
	if err != nil {
		return APK{}, err
	}
	manifest, err := readAndroidManifest(file, info.Size())
	if err != nil {
		return APK{}, err
	}
	signer, verifyErr := VerifyAPK(file, info.Size())
	return describeAPK(manifest, signer, verifyErr), nil
}
