package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/scanner"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type violation struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

type source struct {
	File    string `json:"file"`
	Content string `json:"content"`
}

var (
	generatedGo     = regexp.MustCompile(`(?m)^// Code generated .* DO NOT EDIT\.$`)
	dockerDirective = regexp.MustCompile(`^#\s*(syntax|check|escape)\s*=`)
	yamlBlockStart  = regexp.MustCompile(`(^|:\s|-\s)[|>][-+0-9]*\s*$`)
	excludedDirs    = []string{"node_modules/", "vendor/", ".next/", "dist/", "build/"}
	excludedFiles   = map[string]bool{"next-env.d.ts": true, "go.sum": true, "pnpm-lock.yaml": true, "package-lock.json": true}
	scriptExts      = map[string]bool{".ts": true, ".tsx": true, ".mts": true, ".cts": true, ".js": true, ".jsx": true, ".mjs": true, ".cjs": true}
	hashExts        = map[string]bool{".sh": true, ".bash": true, ".toml": true, ".conf": true, ".ini": true, ".env": true, ".example": true}
)

func main() {
	root, err := git("", "rev-parse", "--show-toplevel")
	if err != nil {
		fatal(err)
	}
	root = strings.TrimSpace(root)

	staged := len(os.Args) > 1 && os.Args[1] == "--staged"
	sources, err := collect(root, staged, os.Args[1:])
	if err != nil {
		fatal(err)
	}

	var found []violation
	var scripts []source
	for _, s := range sources {
		switch kindOf(s.File) {
		case "go":
			found = append(found, checkGo(s)...)
		case "script":
			scripts = append(scripts, s)
		case "hash":
			found = append(found, checkHash(s, false, false)...)
		case "yaml":
			found = append(found, checkHash(s, true, false)...)
		case "docker":
			found = append(found, checkHash(s, false, true)...)
		case "css":
			found = append(found, checkBlock(s, "/*", "")...)
		case "sql":
			found = append(found, checkBlock(s, "/*", "--")...)
		case "html":
			found = append(found, checkHTML(s)...)
		}
	}
	if len(scripts) > 0 {
		v, err := checkScripts(root, scripts)
		if err != nil {
			fatal(err)
		}
		found = append(found, v...)
	}

	if len(found) == 0 {
		return
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].File != found[j].File {
			return found[i].File < found[j].File
		}
		return found[i].Line < found[j].Line
	})
	fmt.Fprintf(os.Stderr, "代码中不允许注释，共 %d 处：\n", len(found))
	for _, v := range found {
		fmt.Fprintf(os.Stderr, "  %s:%d  %s\n", v.File, v.Line, v.Text)
	}
	fmt.Fprintln(os.Stderr, "把意图写进命名、类型和结构；背景写进 AGENTS.md 或提交信息。")
	os.Exit(1)
}

func collect(root string, staged bool, args []string) ([]source, error) {
	var files []string
	switch {
	case staged:
		out, err := git(root, "diff", "--cached", "--name-only", "--diff-filter=ACMR", "-z")
		if err != nil {
			return nil, err
		}
		files = splitZ(out)
	case len(args) > 0:
		files = args
	default:
		out, err := git(root, "ls-files", "-z")
		if err != nil {
			return nil, err
		}
		files = splitZ(out)
	}

	var sources []source
	for _, f := range files {
		f = filepath.ToSlash(f)
		if excluded(f) || kindOf(f) == "" {
			continue
		}
		var content string
		if staged {
			out, err := git(root, "show", ":"+f)
			if err != nil {
				return nil, err
			}
			content = out
		} else {
			data, err := os.ReadFile(filepath.Join(root, f))
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			content = string(data)
		}
		sources = append(sources, source{File: f, Content: content})
	}
	return sources, nil
}

func kindOf(file string) string {
	base := filepath.Base(file)
	ext := strings.ToLower(filepath.Ext(base))
	switch {
	case ext == ".go":
		return "go"
	case scriptExts[ext]:
		return "script"
	case base == "Dockerfile" || base == "Containerfile" || strings.HasSuffix(base, ".Dockerfile"):
		return "docker"
	case ext == ".yml" || ext == ".yaml":
		return "yaml"
	case hashExts[ext] || base == "Makefile" || base == "Caddyfile" || strings.HasPrefix(file, ".githooks/"):
		return "hash"
	case ext == ".css":
		return "css"
	case ext == ".sql":
		return "sql"
	case ext == ".html":
		return "html"
	}
	return ""
}

func excluded(file string) bool {
	if excludedFiles[filepath.Base(file)] {
		return true
	}
	for _, d := range excludedDirs {
		if strings.HasPrefix(file, d) || strings.Contains(file, "/"+d) {
			return true
		}
	}
	return strings.HasSuffix(file, ".min.js")
}

func checkGo(s source) []violation {
	src := []byte(s.Content)
	if generatedGo.Match(src) {
		return nil
	}
	fset := token.NewFileSet()
	file := fset.AddFile(s.File, -1, len(src))
	var sc scanner.Scanner
	sc.Init(file, src, nil, scanner.ScanComments)
	var found []violation
	for {
		pos, tok, lit := sc.Scan()
		if tok == token.EOF {
			return found
		}
		if tok != token.COMMENT || allowedGoDirective(lit) {
			continue
		}
		found = append(found, violation{s.File, fset.Position(pos).Line, firstLine(lit)})
	}
}

func allowedGoDirective(lit string) bool {
	return strings.HasPrefix(lit, "//go:") || strings.HasPrefix(lit, "//line ") || strings.HasPrefix(lit, "//export ")
}

func checkHash(s source, yaml, docker bool) []violation {
	var found []violation
	blockIndent := -1
	instructionSeen := false
	for i, line := range strings.Split(s.Content, "\n") {
		trimmed := strings.TrimSpace(line)
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if i == 0 && strings.HasPrefix(line, "#!") {
			continue
		}
		if yaml && blockIndent >= 0 {
			if trimmed == "" || indent > blockIndent {
				continue
			}
			blockIndent = -1
		}
		if docker && !instructionSeen && dockerDirective.MatchString(trimmed) {
			continue
		}
		if at := hashCommentIndex(line); at >= 0 {
			found = append(found, violation{s.File, i + 1, strings.TrimSpace(line[at:])})
			line = line[:at]
			trimmed = strings.TrimSpace(line)
		}
		if trimmed != "" {
			instructionSeen = true
		}
		if yaml && yamlBlockStart.MatchString(trimmed) {
			blockIndent = indent
		}
	}
	return found
}

func hashCommentIndex(line string) int {
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote != 0:
			if c == '\\' && quote == '"' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t'):
			return i
		}
	}
	return -1
}

func checkBlock(s source, block, lineMarker string) []violation {
	var found []violation
	text := s.Content
	line := 1
	var quote byte
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c == '\n' {
			line++
		}
		if quote != 0 {
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		switch {
		case c == '\'' || c == '"':
			quote = c
		case strings.HasPrefix(text[i:], block):
			stop := len(text)
			if end := strings.Index(text[i+2:], "*/"); end >= 0 {
				stop = i + 4 + end
			}
			found = append(found, violation{s.File, line, firstLine(text[i:stop])})
			line += strings.Count(text[i:stop], "\n")
			i = stop - 1
		case lineMarker != "" && strings.HasPrefix(text[i:], lineMarker):
			end := strings.IndexByte(text[i:], '\n')
			if end < 0 {
				end = len(text) - i
			}
			found = append(found, violation{s.File, line, text[i : i+end]})
			i += end - 1
		}
	}
	return found
}

func checkHTML(s source) []violation {
	var found []violation
	for i, line := range strings.Split(s.Content, "\n") {
		if at := strings.Index(line, "<!--"); at >= 0 {
			found = append(found, violation{s.File, i + 1, strings.TrimSpace(line[at:])})
		}
	}
	return found
}

func checkScripts(root string, scripts []source) ([]violation, error) {
	dir := filepath.Join(root, "tools", "nocomments")
	if _, err := os.Stat(filepath.Join(dir, "node_modules", "typescript")); err != nil {
		return nil, fmt.Errorf("缺少 typescript 依赖，先运行：npm ci --prefix tools/nocomments")
	}
	payload, err := json.Marshal(scripts)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command("node", filepath.Join(dir, "scripts.mjs"))
	cmd.Stdin = bytes.NewReader(payload)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var found []violation
	return found, json.Unmarshal(out, &found)
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %v %s", strings.Join(args, " "), err, stderr.String())
	}
	return string(out), nil
}

func splitZ(out string) []string {
	var files []string
	for _, f := range strings.Split(out, "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i] + " …"
	}
	return s
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}
