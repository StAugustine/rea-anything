package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	FormatMSI           = "msi"
	msiEmbeddedMark     = "#"
	msiMaxFolderDepth   = 64
	msiSignatureStream  = "\x05DigitalSignature"
	msiActionsShown     = 6
	msiUnlistedFolder   = "_unlisted"
	msiCustomActionMask = 0x3f
	msiMaxNameBytes     = 255
	msiMaxPathBytes     = 2048
	msiMaxCabinets      = 64
	msiPropertyRunes    = 200
)

func msiLongName(packed string) string {
	if at := strings.IndexByte(packed, '|'); at >= 0 {
		return packed[at+1:]
	}
	return packed
}

func msiPlainName(name string) error {
	if len(name) > msiMaxNameBytes || !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) || strings.ContainsAny(name, "/\\") {
		return fmt.Errorf("%w: an install name that is not a plain file name", ErrUnsafePath)
	}
	return nil
}

func msiFolderName(packed string) string {
	if at := strings.IndexByte(packed, ':'); at >= 0 {
		packed = packed[:at]
	}
	name := msiLongName(packed)
	if name == "." || name == "SourceDir" || name == "SOURCEDIR" {
		return ""
	}
	return name
}

type msiFolders struct {
	parent map[string]string
	name   map[string]string
}

func (f msiFolders) path(id string) (string, error) {
	parts := []string{}
	for depth := 0; id != ""; depth++ {
		if depth > msiMaxFolderDepth {
			return "", fmt.Errorf("%w: installer folders nest without end", ErrBadMSI)
		}
		if name := f.name[id]; name != "" {
			parts = append([]string{name}, parts...)
		}
		parent := f.parent[id]
		if parent == id {
			break
		}
		id = parent
	}
	return strings.Join(parts, "/"), nil
}

func (m *msiDatabase) installPaths() (map[string]string, error) {
	folders := msiFolders{parent: map[string]string{}, name: map[string]string{}}
	table, err := m.table("Directory")
	if err != nil {
		return nil, err
	}
	for _, row := range table.rows {
		id := table.field(row, "Directory").text
		folders.parent[id] = table.field(row, "Directory_Parent").text
		folders.name[id] = msiFolderName(table.field(row, "DefaultDir").text)
		if err := msiPlainName(folders.name[id]); err != nil {
			return nil, err
		}
	}
	components := map[string]string{}
	if table, err = m.table("Component"); err != nil {
		return nil, err
	}
	for _, row := range table.rows {
		components[table.field(row, "Component").text] = table.field(row, "Directory_").text
	}
	paths := map[string]string{}
	if table, err = m.table("File"); err != nil {
		return nil, err
	}
	for _, row := range table.rows {
		folder, err := folders.path(components[table.field(row, "Component_").text])
		if err != nil {
			return nil, err
		}
		name := msiLongName(table.field(row, "FileName").text)
		if err := msiPlainName(name); err != nil || name == "" {
			return nil, errors.Join(fmt.Errorf("%w: a file without a usable name", ErrUnsafePath), err)
		}
		if folder != "" {
			name = folder + "/" + name
		}
		if len(name) > msiMaxPathBytes {
			return nil, fmt.Errorf("%w: an install path of %d bytes", ErrUnsafePath, len(name))
		}
		paths[table.field(row, "File").text] = name
	}
	return paths, nil
}

func (e *extractor) skip(stream io.Reader, count int64) error {
	e.skipped += count
	if e.skipped > e.limits.MaxTotalBytes {
		return fmt.Errorf("%w: more than %d bytes of unused data between files", ErrTotalTooBig, e.limits.MaxTotalBytes)
	}
	copied, err := io.CopyN(io.Discard, stream, count)
	if copied != count {
		return errors.Join(fmt.Errorf("%w: a file starts past the end of its folder", ErrBadCabinet), err)
	}
	return nil
}

func (e *extractor) cabinetFiles(cab *cabinet, paths map[string]string) error {
	byFolder := map[int][]cabMember{}
	for _, member := range cab.files {
		byFolder[member.folder] = append(byFolder[member.folder], member)
	}
	folders := make([]int, 0, len(byFolder))
	for folder := range byFolder {
		folders = append(folders, folder)
	}
	sort.Ints(folders)
	for _, folder := range folders {
		members := byFolder[folder]
		sort.SliceStable(members, func(a, b int) bool { return members[a].offset < members[b].offset })
		stream, err := cab.open(folder)
		if err != nil {
			return err
		}
		at := int64(0)
		for _, member := range members {
			if member.offset < at {
				return fmt.Errorf("%w: %q overlaps the file before it", ErrBadCabinet, member.name)
			}
			if err := e.skip(stream, member.offset-at); err != nil {
				return err
			}
			name, listed := paths[member.name]
			if !listed {
				name = msiUnlistedFolder + "/" + member.name
			}
			before := e.manifest.TotalBytes
			if err := e.file(name, io.LimitReader(stream, member.size)); err != nil {
				return err
			}
			if e.manifest.TotalBytes-before != member.size {
				return fmt.Errorf("%w: %q is shorter than the cabinet states", ErrBadCabinet, member.name)
			}
			at = member.offset + member.size
		}
	}
	return nil
}

func (m *msiDatabase) properties() (map[string]string, error) {
	table, err := m.table("Property")
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	for _, row := range table.rows {
		values[table.field(row, "Property").text] = table.field(row, "Value").text
	}
	return values, nil
}

func (m *msiDatabase) findings(external []string) ([]Finding, error) {
	findings := []Finding{}
	table, err := m.table("CustomAction")
	if err != nil {
		return nil, err
	}
	if len(table.rows) > 0 {
		evidence := []Evidence{}
		for i, row := range table.rows {
			if i == msiActionsShown {
				break
			}
			detail := fmt.Sprintf("%s（类型 %d）: %s", table.field(row, "Action").text, table.field(row, "Type").number&msiCustomActionMask, table.field(row, "Target").text)
			evidence = append(evidence, Evidence{Source: "CustomAction 表", Detail: clip(detail, summaryRunes)})
		}
		findings = append(findings, Finding{Category: "behavior", Label: "安装时会执行自定义动作", Confidence: "observed", Evidence: evidence,
			Summary: clip(fmt.Sprintf("安装库里登记了 %d 个自定义动作，安装或卸载时由 Windows Installer 执行。这里只读出了登记的内容，没有执行它们。", len(table.rows)), summaryRunes)})
	}
	signature := Finding{Category: "signature", Label: "安装包没有数字签名", Confidence: "observed",
		Summary:  "安装包里没有数字签名流。",
		Evidence: []Evidence{{Source: "复合文档目录", Detail: "没有 DigitalSignature 流"}},
	}
	if entry, ok := m.streams[msiSignatureStream]; ok {
		signature.Label = "带数字签名"
		signature.Summary = "安装包里有数字签名流。这里没有验证签名是否有效，也没有读出签名者。"
		signature.Evidence = []Evidence{{Source: "复合文档目录", Detail: fmt.Sprintf("DigitalSignature 流，%d 字节", entry.size)}}
	}
	findings = append(findings, signature)
	if len(external) > 0 {
		findings = append(findings, Finding{Category: "limitation", Label: "部分文件不在安装包里", Confidence: "observed",
			Summary:  clip("安装库提到了放在安装包之外的压缩柜，里面的文件这里拿不到："+strings.Join(external, "、"), summaryRunes),
			Evidence: []Evidence{{Source: "Media 表", Detail: clip(strings.Join(external, ", "), summaryRunes)}},
		})
	}
	return findings, nil
}

func (e *extractor) msiArchive(file *os.File) error {
	m, err := openMSI(file, fileSize(file))
	if err != nil {
		return err
	}
	paths, err := m.installPaths()
	if err != nil {
		return err
	}
	media, err := m.table("Media")
	if err != nil {
		return err
	}
	e.packaged = true
	external := []string{}
	opened := map[string]bool{}
	read := map[[2]int64]bool{}
	for _, row := range media.rows {
		name := media.field(row, "Cabinet").text
		if name == "" || opened[name] {
			continue
		}
		opened[name] = true
		entry, embedded := m.streams[strings.TrimPrefix(name, msiEmbeddedMark)]
		if !strings.HasPrefix(name, msiEmbeddedMark) || !embedded {
			external = append(external, name)
			continue
		}
		place := [2]int64{int64(entry.start), entry.size}
		if read[place] {
			continue
		}
		read[place] = true
		if len(read) > msiMaxCabinets {
			return fmt.Errorf("%w: more than %d cabinets in one installer", ErrUnsupported, msiMaxCabinets)
		}
		stream, err := m.file.open(entry)
		if err != nil {
			return err
		}
		cab, err := openCabinet(stream, entry.size)
		if err != nil {
			return err
		}
		if err := e.cabinetFiles(cab, paths); err != nil {
			return err
		}
	}
	if len(e.manifest.Files) == 0 {
		return fmt.Errorf("%w: the installer carries no files of its own", ErrUnsupported)
	}
	properties, err := m.properties()
	if err != nil {
		return err
	}
	findings, err := m.findings(external)
	if err != nil {
		return err
	}
	e.manifest.Package = &Package{Format: FormatMSI, Name: clip(properties["ProductName"], msiPropertyRunes), Version: clip(properties["ProductVersion"], msiPropertyRunes), Maintainer: clip(properties["Manufacturer"], msiPropertyRunes),
		Architecture: "Windows", Depends: []string{}, Scripts: []Script{}, Findings: findings}
	return nil
}
