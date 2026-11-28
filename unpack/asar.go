package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
)

const (
	FormatASAR = "asar"

	asarPrefixBytes    = 16
	asarMaxHeaderBytes = 64 << 20
	asarMaxDepth       = 64
	asarAppDir         = "app"
	asarModules        = "node_modules"
	asarMaxNamed       = 40
)

var ErrBadASAR = errors.New("malformed asar archive")

type asarNode struct {
	Files    map[string]*asarNode `json:"files"`
	Size     *int64               `json:"size"`
	Offset   string               `json:"offset"`
	Unpacked bool                 `json:"unpacked"`
	Link     string               `json:"link"`
}

type App struct {
	Path            string    `json:"path"`
	Files           int       `json:"files"`
	Bytes           int64     `json:"bytes"`
	Modules         []string  `json:"modules"`
	ModuleFiles     int       `json:"module_files"`
	StoredOutside   int       `json:"stored_outside"`
	PackageName     string    `json:"package_name"`
	PackageVersion  string    `json:"package_version"`
	EntryPoint      string    `json:"entry_point"`
	Findings        []Finding `json:"findings"`
	moduleSet       map[string]bool
	declaredModules []string
}

type asarWalk struct {
	extractor *extractor
	file      io.ReaderAt
	dataStart int64
	size      int64
	app       *App
}

func readASARHeader(file io.ReaderAt, size int64) (*asarNode, int64, error) {
	prefix := make([]byte, asarPrefixBytes)
	if _, err := file.ReadAt(prefix, 0); err != nil {
		return nil, 0, fmt.Errorf("%w: truncated", ErrBadASAR)
	}
	headerBytes, jsonBytes := int64(binary.LittleEndian.Uint32(prefix[4:])), int64(binary.LittleEndian.Uint32(prefix[12:]))
	if binary.LittleEndian.Uint32(prefix) != 4 || jsonBytes <= 0 || jsonBytes > asarMaxHeaderBytes || jsonBytes > headerBytes || 8+headerBytes > size {
		return nil, 0, fmt.Errorf("%w: bad header sizes", ErrBadASAR)
	}
	raw := make([]byte, jsonBytes)
	if _, err := file.ReadAt(raw, asarPrefixBytes); err != nil {
		return nil, 0, fmt.Errorf("%w: truncated header", ErrBadASAR)
	}
	var root asarNode
	if err := json.Unmarshal(raw, &root); err != nil || root.Files == nil {
		return nil, 0, fmt.Errorf("%w: header is not a file listing", ErrBadASAR)
	}
	return &root, 8 + headerBytes, nil
}

func moduleName(relative string) (string, bool) {
	parts := strings.Split(relative, "/")
	for i, part := range parts {
		if part != asarModules || i+1 >= len(parts) {
			continue
		}
		name := parts[i+1]
		if strings.HasPrefix(name, "@") && i+2 < len(parts) {
			name += "/" + parts[i+2]
		}
		return name, true
	}
	return "", false
}

func (w *asarWalk) entry(relative string, node *asarNode, depth int) error {
	if depth > asarMaxDepth {
		return fmt.Errorf("%w: %q", ErrTooDeep, relative)
	}
	if node.Files != nil {
		names := make([]string, 0, len(node.Files))
		for name := range node.Files {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			child := node.Files[name]
			if child == nil || name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
				return fmt.Errorf("%w: %q", ErrUnsafePath, path.Join(relative, name))
			}
			if err := w.entry(path.Join(relative, name), child, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if name, inModule := moduleName(relative); inModule {
		w.app.ModuleFiles++
		if !w.app.moduleSet[name] {
			w.app.moduleSet[name] = true
			w.app.Modules = append(w.app.Modules, name)
		}
		return nil
	}
	target := path.Join(asarAppDir, relative)
	switch {
	case node.Link != "":
		return w.extractor.link(target, node.Link, false)
	case node.Unpacked:
		w.app.StoredOutside++
		return nil
	case node.Size == nil:
		return fmt.Errorf("%w: %q has no size", ErrBadASAR, relative)
	}
	offset, err := strconv.ParseInt(node.Offset, 10, 64)
	if err != nil || offset < 0 || *node.Size < 0 || w.dataStart+offset+*node.Size > w.size {
		return fmt.Errorf("%w: %q lies outside the archive", ErrBadASAR, relative)
	}
	if err := w.extractor.file(target, io.NewSectionReader(w.file, w.dataStart+offset, *node.Size)); err != nil {
		return err
	}
	w.app.Files++
	w.app.Bytes += *node.Size
	return nil
}

func (a *App) readPackage(root string) {
	data, _, err := readCapped(path.Join(root, asarAppDir, "package.json"), maxControlBytes)
	if err != nil {
		return
	}
	var manifest struct {
		Name         string            `json:"name"`
		Version      string            `json:"version"`
		Main         string            `json:"main"`
		Dependencies map[string]string `json:"dependencies"`
	}
	if json.Unmarshal(data, &manifest) != nil {
		return
	}
	a.PackageName, a.PackageVersion, a.EntryPoint = manifest.Name, manifest.Version, manifest.Main
	for name := range manifest.Dependencies {
		a.declaredModules = append(a.declaredModules, name)
	}
	sort.Strings(a.declaredModules)
}

func (a *App) describe() {
	scope := fmt.Sprintf("这是一个打包的 JavaScript 应用（asar 归档）。应用自己的代码有 %d 个文件、%d 字节，已解出来供分析。", a.Files, a.Bytes)
	if a.PackageName != "" {
		scope = fmt.Sprintf("这是一个打包的 JavaScript 应用（asar 归档），package.json 里自称 %s %s，入口是 %s。应用自己的代码有 %d 个文件、%d 字节，已解出来供分析。",
			a.PackageName, a.PackageVersion, a.EntryPoint, a.Files, a.Bytes)
	}
	if a.ModuleFiles > 0 {
		scope += fmt.Sprintf("归档里另有 %d 个模块共 %d 个文件在 node_modules 下，是第三方依赖，这次没有分析它们的代码。", len(a.Modules), a.ModuleFiles)
	}
	if a.StoredOutside > 0 {
		scope += fmt.Sprintf("有 %d 个文件按归档的声明存放在归档之外（通常是原生模块），不在这份文件里。", a.StoredOutside)
	}
	a.Findings = append(a.Findings, Finding{
		Category: "identity", Label: "只看应用自己的代码", Summary: clip(scope, summaryRunes),
		Evidence: []Evidence{{Source: "asar header", Detail: fmt.Sprintf("自有文件 %d 个；node_modules 文件 %d 个；归档外文件 %d 个", a.Files, a.ModuleFiles, a.StoredOutside)}}, Confidence: "observed",
	})
	if len(a.Modules) == 0 {
		return
	}
	named := a.declaredModules
	source := "package.json dependencies"
	if len(named) == 0 {
		named, source = a.Modules, "asar header: node_modules"
	}
	shown := named
	if len(shown) > asarMaxNamed {
		shown = shown[:asarMaxNamed]
	}
	summary := fmt.Sprintf("应用打包了 %d 个第三方模块。", len(a.Modules))
	if len(a.declaredModules) > 0 {
		summary += fmt.Sprintf("其中它自己直接声明依赖的有 %d 个：%s", len(named), strings.Join(shown, "、"))
	} else {
		summary += "包括：" + strings.Join(shown, "、")
	}
	if len(named) > len(shown) {
		summary += " 等"
	}
	summary += "。其余是这些依赖带进来的间接依赖。"
	a.Findings = append(a.Findings, Finding{
		Category: "third_party", Label: fmt.Sprintf("打包 %d 个模块", len(a.Modules)), Summary: clip(summary, summaryRunes),
		Evidence: []Evidence{{Source: source, Detail: clip(strings.Join(shown, ", "), 600)}}, Confidence: "observed",
	})
}

func (e *extractor) asarApp(file io.ReaderAt, size int64) (*App, error) {
	root, dataStart, err := readASARHeader(file, size)
	if err != nil {
		return nil, err
	}
	app := &App{Modules: []string{}, Findings: []Finding{}, moduleSet: map[string]bool{}}
	walk := &asarWalk{extractor: e, file: file, dataStart: dataStart, size: size, app: app}
	if err := walk.entry("", root, 0); err != nil {
		return nil, err
	}
	if app.Files == 0 {
		return nil, fmt.Errorf("%w: no application code outside node_modules", ErrNoProgram)
	}
	sort.Strings(app.Modules)
	app.readPackage(e.root)
	app.describe()
	return app, nil
}

func ExtractApp(source, outDir string, limits Limits) (app *App, err error) {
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
	if err := prepareOutput(outDir); err != nil {
		return nil, err
	}
	e := &extractor{root: outDir, limits: limits, seen: map[string]bool{}, links: map[string]bool{}}
	e.manifest.Files, e.manifest.SkippedLinks, e.manifest.Layers = []File{}, []string{}, []string{FormatASAR}
	app, err = e.asarApp(file, info.Size())
	if err != nil {
		return nil, errors.Join(err, os.RemoveAll(outDir))
	}
	app.Path = path.Join(outDir, asarAppDir)
	return app, nil
}
