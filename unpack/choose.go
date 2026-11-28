package main

import (
	"archive/zip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

const (
	KindAPK        = "apk"
	KindASAR       = "asar"
	KindJAR        = "jar"
	KindELF        = "elf"
	KindPE         = "pe"
	KindDotNet     = "dotnet"
	KindMachO      = "macho"
	candidateShown = 5
	headBytes      = 512
	maxFatSlices   = 30
	peOffsetField  = 0x3c
	maxPEStart     = 1 << 20
	maxSizeBonus   = 30
	summaryRunes   = 600
	sourceRunes    = 300
)

var (
	ErrNoProgram  = errors.New("the archive contains no program this tool can analyze")
	ErrSourceCode = errors.New("the archive holds source code, not a compiled program")
)

const (
	sourceFilesThatMakeAnApp = 5
	namedByPackage           = 100
)

var sourceEndings = []string{".py", ".js", ".mjs", ".ts", ".rb", ".php", ".pl", ".lua", ".go", ".rs", ".java", ".kt", ".swift", ".cs", ".c", ".cc", ".cpp", ".h"}

func sourceFiles(files []File) int {
	count := 0
	for _, file := range files {
		lower := strings.ToLower(file.Path)
		for _, ending := range sourceEndings {
			if strings.HasSuffix(lower, ending) {
				count++
				break
			}
		}
	}
	return count
}

func onlyLibraries(candidates []Candidate) bool {
	for _, candidate := range candidates {
		if !candidate.library {
			return false
		}
	}
	return true
}

var kindWeight = map[string]int{KindAPK: 100, KindASAR: 95, KindMachO: 80, KindPE: 80, KindDotNet: 80, KindELF: 80, KindJAR: 60}

var supportingParts = []string{
	"frameworks/", "helper", "node_modules/", "plugins/", "crashpad", "chrome-sandbox", "chrome_crashpad",
	"squirrel", "update", "unins", "apprun", "ffmpeg", "swiftshader", "/lib/", "/libs/", "/locales/", "vk_swiftshader",
}

var libraryEndings = []string{".dll", ".so", ".dylib", ".node"}

type Candidate struct {
	Path   string   `json:"path"`
	Kind   string   `json:"kind"`
	Size   int64    `json:"size"`
	Score  int      `json:"score"`
	Reason []string `json:"reasons"`

	library bool
}

type Evidence struct {
	Source string `json:"source"`
	Detail string `json:"detail,omitempty"`
}

type Finding struct {
	Category   string     `json:"category"`
	Label      string     `json:"label"`
	Summary    string     `json:"summary"`
	Evidence   []Evidence `json:"evidence"`
	Confidence string     `json:"confidence"`
}

type Choice struct {
	Primary    Candidate   `json:"primary"`
	Candidates []Candidate `json:"candidates"`
	Considered int         `json:"considered"`
	Finding    Finding     `json:"finding"`
}

func startsWith(head []byte, magic string) bool {
	return len(head) >= len(magic) && string(head[:len(magic)]) == magic
}

func machO(head []byte) bool {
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

func portableExecutable(file io.ReaderAt, head []byte) bool {
	if !startsWith(head, "MZ") || len(head) < peOffsetField+4 {
		return false
	}
	start := int64(binary.LittleEndian.Uint32(head[peOffsetField:]))
	if start <= 0 || start > maxPEStart {
		return false
	}
	signature := make([]byte, 4)
	if _, err := file.ReadAt(signature, start); err != nil {
		return false
	}
	return string(signature) == "PE\x00\x00"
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

func managedExecutable(file io.ReaderAt, head []byte) bool {
	if !portableExecutable(file, head) {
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

func asarArchive(head []byte) bool {
	return len(head) > 16 && binary.LittleEndian.Uint32(head) == 4 && head[16] == '{'
}

func zipProgram(file *os.File, size int64) string {
	archive, err := zip.NewReader(file, size)
	if err != nil {
		return ""
	}
	manifest, dex, javaManifest, class := false, false, false, false
	for _, entry := range archive.File {
		switch {
		case entry.Name == "AndroidManifest.xml":
			manifest = true
		case entry.Name == "classes.dex":
			dex = true
		case entry.Name == "META-INF/MANIFEST.MF":
			javaManifest = true
		case strings.HasSuffix(entry.Name, ".class"):
			class = true
		}
	}
	switch {
	case manifest && dex:
		return KindAPK
	case javaManifest && class:
		return KindJAR
	}
	return ""
}

func programKind(filePath string, size int64) (kind string, err error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	head := make([]byte, headBytes)
	read, err := file.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	head = head[:read]
	switch {
	case startsWith(head, "PK\x03\x04"):
		return zipProgram(file, size), nil
	case startsWith(head, "\x7fELF"):
		return KindELF, nil
	case managedExecutable(file, head):
		return KindDotNet, nil
	case portableExecutable(file, head):
		return KindPE, nil
	case machO(head):
		return KindMachO, nil
	case asarArchive(head):
		return KindASAR, nil
	}
	return "", nil
}

func bundleExecutable(lower string) bool {
	parts := strings.Split(lower, "/")
	for i := 0; i+3 < len(parts); i++ {
		if strings.HasSuffix(parts[i], ".app") && parts[i+1] == "contents" && parts[i+2] == "macos" && i+3 == len(parts)-1 {
			return strings.TrimSuffix(parts[i], ".app") == parts[i+3]
		}
	}
	return false
}

func score(file File, kind string) Candidate {
	lower := strings.ToLower(file.Path)
	candidate := Candidate{Path: file.Path, Kind: kind, Size: file.Size, Score: kindWeight[kind], Reason: []string{"type " + kind}}
	add := func(points int, reason string) {
		candidate.Score += points
		candidate.Reason = append(candidate.Reason, fmt.Sprintf("%+d %s", points, reason))
	}
	if sizeBonus := min(bits.Len64(uint64(max(file.Size, 1))), maxSizeBonus); sizeBonus > 0 {
		add(sizeBonus, "size")
	}
	for _, ending := range libraryEndings {
		if strings.HasSuffix(lower, ending) || strings.Contains(lower, ending+".") {
			add(-50, "library, not a program")
			candidate.library = true
			break
		}
	}
	for _, part := range supportingParts {
		if strings.Contains("/"+lower, part) {
			add(-40, "supporting file ("+strings.Trim(part, "/")+")")
			break
		}
	}
	switch {
	case kind == KindASAR && (strings.HasSuffix(lower, "resources/app.asar")):
		add(40, "the application code of an Electron app")
	case kind == KindAPK && path.Base(lower) == "base.apk":
		add(30, "base package of a split install")
	case kind == KindMachO && bundleExecutable(lower):
		add(25, "named after its app bundle")
	case (kind == KindPE || kind == KindDotNet) && strings.HasSuffix(lower, ".exe"):
		add(10, "executable, not a library")
	}
	if depth := strings.Count(file.Path, "/"); depth > 0 {
		add(-min(depth, 10), "nested in folders")
	}
	return candidate
}

func clip(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

func describe(choice Choice, total int) Finding {
	primary := choice.Primary
	summary := fmt.Sprintf("压缩包里有 %d 个文件，其中 %d 个是可分析的程序。按类型、大小和位置打分后，选了 %s（%s，%d 字节）作为主程序来分析，其余文件没有深入看。",
		total, choice.Considered, primary.Path, primary.Kind, primary.Size)
	evidence := []Evidence{{Source: clip(primary.Path, sourceRunes), Detail: clip(fmt.Sprintf("得分 %d：%s", primary.Score, strings.Join(primary.Reason, "；")), summaryRunes)}}
	for _, other := range choice.Candidates[1:] {
		evidence = append(evidence, Evidence{Source: clip(other.Path, sourceRunes), Detail: fmt.Sprintf("未选中，得分 %d（%s，%d 字节）", other.Score, other.Kind, other.Size)})
	}
	return Finding{Category: "identity", Label: "主程序的选择", Summary: clip(summary, summaryRunes), Evidence: evidence, Confidence: "inferred"}
}

func Choose(root string, files []File) (Choice, error) {
	return ChoosePreferring(root, files, "")
}

func preferredProgram(manifest Manifest) string {
	if manifest.Package == nil {
		return ""
	}
	switch manifest.Package.Format {
	case FormatNetBundle, FormatIPA:
		return manifest.Package.MainProgram
	}
	return ""
}

func ChoosePreferring(root string, files []File, preferred string) (Choice, error) {
	var candidates []Candidate
	for _, file := range files {
		kind, err := programKind(filepath.Join(root, filepath.FromSlash(file.Path)), file.Size)
		if err != nil {
			return Choice{}, fmt.Errorf("inspect %q: %w", file.Path, err)
		}
		if kind != "" {
			candidate := score(file, kind)
			if preferred != "" && file.Path == preferred {
				candidate.Score += namedByPackage
				candidate.Reason = append(candidate.Reason, fmt.Sprintf("%+d named by the package as its main program", namedByPackage))
				candidate.library = false
			}
			candidates = append(candidates, candidate)
		}
	}
	if sources := sourceFiles(files); sources >= sourceFilesThatMakeAnApp && onlyLibraries(candidates) {
		return Choice{}, fmt.Errorf("%w: %d source files and %d compiled libraries, none of them a program", ErrSourceCode, sources, len(candidates))
	}
	if len(candidates) == 0 {
		return Choice{}, ErrNoProgram
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score > candidates[j].Score
		}
		return candidates[i].Path < candidates[j].Path
	})
	choice := Choice{Primary: candidates[0], Considered: len(candidates), Candidates: candidates[:min(len(candidates), candidateShown)]}
	choice.Finding = describe(choice, len(files))
	return choice, nil
}
