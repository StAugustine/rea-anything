package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	jarManifestPath     = "META-INF/MANIFEST.MF"
	jarMaxManifestBytes = 256 << 10
	jarMaxNamed         = 12
	jarValueRunes       = 120
	jarPreparedSuffix   = ".apk"
)

var ErrBadJar = errors.New("malformed Java archive")

var jarClassRoots = []string{"WEB-INF/classes/", "BOOT-INF/classes/"}

var jarManifestKeys = []string{"Main-Class", "Start-Class", "Implementation-Title", "Implementation-Version", "Implementation-Vendor", "Bundle-SymbolicName", "Automatic-Module-Name", "Multi-Release"}

type PackageCount struct {
	Name    string `json:"name"`
	Classes int    `json:"classes"`
}

type Jar struct {
	Path      string            `json:"path"`
	Web       bool              `json:"web"`
	Classes   int               `json:"classes"`
	Packages  []PackageCount    `json:"packages"`
	Libraries []string          `json:"libraries"`
	Manifest  map[string]string `json:"manifest"`
	Findings  []Finding         `json:"findings"`
}

func plain(value string) string {
	value = strings.TrimSpace(value)
	if !utf8.ValidString(value) {
		return ""
	}
	for _, r := range value {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return ""
		}
	}
	return clip(value, jarValueRunes)
}

func parseJarManifest(data []byte) map[string]string {
	attributes := map[string]string{}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 4096), jarMaxManifestBytes)
	key := ""
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if line == "" {
			break
		}
		if strings.HasPrefix(line, " ") {
			if key != "" {
				attributes[key] += line[1:]
			}
			continue
		}
		name, value, found := strings.Cut(line, ":")
		if !found {
			key = ""
			continue
		}
		key = name
		attributes[key] = strings.TrimPrefix(value, " ")
	}
	kept := map[string]string{}
	for _, wanted := range jarManifestKeys {
		if value := plain(attributes[wanted]); value != "" {
			kept[wanted] = value
		}
	}
	return kept
}

func readJarManifest(entry *zip.File) (map[string]string, error) {
	reader, err := entry.Open()
	if err != nil {
		return nil, errors.Join(ErrBadJar, err)
	}
	data, readErr := io.ReadAll(io.LimitReader(reader, jarMaxManifestBytes))
	if err := errors.Join(readErr, reader.Close()); err != nil {
		return nil, errors.Join(ErrBadJar, err)
	}
	return parseJarManifest(data), nil
}

func classPackage(name string) (string, bool) {
	if !strings.HasSuffix(name, ".class") || path.Base(name) == "module-info.class" || strings.HasPrefix(name, "META-INF/") {
		return "", false
	}
	for _, root := range jarClassRoots {
		name = strings.TrimPrefix(name, root)
	}
	owner := plain(strings.ReplaceAll(path.Dir(name), "/", "."))
	if owner == "" || owner == "." {
		owner = "(default package)"
	}
	return owner, true
}

func (j *Jar) inventory(files []*zip.File) error {
	counts := map[string]int{}
	for _, entry := range files {
		name := entry.Name
		switch {
		case name == jarManifestPath:
			manifest, err := readJarManifest(entry)
			if err != nil {
				return err
			}
			j.Manifest = manifest
		case strings.HasPrefix(name, "WEB-INF/"):
			j.Web = true
		}
		if strings.HasSuffix(name, ".jar") {
			if library := plain(path.Base(name)); library != "" {
				j.Libraries = append(j.Libraries, library)
			}
			continue
		}
		if owner, ok := classPackage(name); ok {
			j.Classes++
			counts[owner]++
		}
	}
	for name, classes := range counts {
		j.Packages = append(j.Packages, PackageCount{Name: name, Classes: classes})
	}
	sort.Slice(j.Packages, func(a, b int) bool {
		if j.Packages[a].Classes != j.Packages[b].Classes {
			return j.Packages[a].Classes > j.Packages[b].Classes
		}
		return j.Packages[a].Name < j.Packages[b].Name
	})
	sort.Strings(j.Libraries)
	return nil
}

func (j *Jar) describe() {
	form, label := "Java 归档（jar）", "Java 归档"
	if j.Web {
		form, label = "Java Web 应用（war）", "Java Web 应用"
	}
	summary := fmt.Sprintf("这是一个 %s，里面有 %d 个编译好的类（含内部类）。", form, j.Classes)
	if title := j.Manifest["Implementation-Title"]; title != "" {
		summary += fmt.Sprintf("清单里自称 %s %s（未核实）。", title, j.Manifest["Implementation-Version"])
	}
	entry := j.Manifest["Start-Class"]
	if entry == "" {
		entry = j.Manifest["Main-Class"]
	}
	if entry != "" {
		summary += fmt.Sprintf("声明的入口类是 %s。", entry)
	} else {
		summary += "清单里没有声明入口类，它更像一个库或由容器加载的应用。"
	}
	shown := j.Packages
	if len(shown) > jarMaxNamed {
		shown = shown[:jarMaxNamed]
	}
	named := make([]string, 0, len(shown))
	for _, owner := range shown {
		named = append(named, fmt.Sprintf("%s（%d）", owner.Name, owner.Classes))
	}
	summary += "类最多的包：" + strings.Join(named, "、") + "。"
	declared := make([]string, 0, len(jarManifestKeys))
	for _, key := range jarManifestKeys {
		if value := j.Manifest[key]; value != "" {
			declared = append(declared, key+": "+value)
		}
	}
	evidence := []Evidence{{Source: "zip directory", Detail: fmt.Sprintf("%d 个类；%d 个内嵌的 jar", j.Classes, len(j.Libraries))}}
	if len(declared) > 0 {
		evidence = append(evidence, Evidence{Source: jarManifestPath, Detail: clip(strings.Join(declared, "; "), summaryRunes)})
	}
	j.Findings = append(j.Findings, Finding{Category: "identity", Label: label, Summary: clip(summary, summaryRunes), Evidence: evidence, Confidence: "observed"})
	if len(j.Libraries) == 0 {
		return
	}
	listed := j.Libraries
	if len(listed) > jarMaxNamed {
		listed = listed[:jarMaxNamed]
	}
	libraries := fmt.Sprintf("归档里内嵌了 %d 个 jar 作为依赖库，包括：%s", len(j.Libraries), strings.Join(listed, "、"))
	if len(j.Libraries) > len(listed) {
		libraries += " 等"
	}
	libraries += "。这次只分析归档自己的类，没有分析这些库的代码。"
	j.Findings = append(j.Findings, Finding{
		Category: "third_party", Label: fmt.Sprintf("内嵌 %d 个库", len(j.Libraries)), Summary: clip(libraries, summaryRunes),
		Evidence: []Evidence{{Source: "zip directory", Detail: clip(strings.Join(listed, ", "), summaryRunes)}}, Confidence: "observed",
	})
}

func PrepareJar(source, outDir string, limits Limits) (jar *Jar, err error) {
	if err := limits.validate(); err != nil {
		return nil, err
	}
	file, err := os.Open(source)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	archive, err := zip.NewReader(file, info.Size())
	if err != nil {
		return nil, errors.Join(ErrBadJar, err)
	}
	if len(archive.File) > limits.MaxFiles {
		return nil, fmt.Errorf("%w: %d listed, limit %d", ErrTooManyFiles, len(archive.File), limits.MaxFiles)
	}
	jar = &Jar{Packages: []PackageCount{}, Libraries: []string{}, Manifest: map[string]string{}, Findings: []Finding{}}
	if err := jar.inventory(archive.File); err != nil {
		return nil, err
	}
	if jar.Classes == 0 {
		return nil, fmt.Errorf("%w: no compiled classes of its own", ErrNoProgram)
	}
	if err := prepareOutput(outDir); err != nil {
		return nil, err
	}
	jar.Path = filepath.Join(outDir, preparedName+jarPreparedSuffix)
	if err := copyRange(file, jar.Path, 0, info.Size(), limits.MaxFileBytes); err != nil {
		return nil, errors.Join(err, os.RemoveAll(outDir))
	}
	jar.describe()
	return jar, nil
}
