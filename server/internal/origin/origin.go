package origin

import (
	"regexp"
	"strings"
	"unicode"
)

const (
	KindClass    = "class"
	KindFile     = "file"
	KindFunction = "function"
	KindCheck    = "check"
	KindOther    = "other"

	OtherKey       = "其他"
	MainProgramKey = "主程序"

	preparedPrefix    = "/tmp/prepared/"
	preparedAppPrefix = "/tmp/prepared/app/"
	parentSegment     = ".."
)

type Origin struct {
	Kind string `json:"kind"`
	Key  string `json:"key"`
}

var (
	separators   = regexp.MustCompile(`\s+/\s+|；|;\s|\s\+\s`)
	scriptLine   = regexp.MustCompile(`^([\w./\-]+\.(?:js|mjs|cjs|ts|jsx|tsx|html)):\d`)
	leadingPath  = regexp.MustCompile(`^(/?[\w.\-]+(?:/[\w.\-]+)+|[\w\-]+\.(?:xml|plist|json|js|mjs|cjs|ts|MF|html|css|yml|yaml|toml|cfg|conf|desktop|sh))(?:$|[\s:])`)
	checkName    = regexp.MustCompile(`^([a-z][a-z0-9]*(?:_[a-z0-9]+)+)(?:$|[^\w])`)
	address      = regexp.MustCompile(`0x[0-9a-fA-F]{4,}`)
	scopedMethod = regexp.MustCompile(`^([A-Za-z_]\w*)::[A-Za-z_~]\w*`)
	decompiled   = regexp.MustCompile(`^(FUN_[0-9a-fA-F]+|sub_[0-9a-fA-F]+)(?:$|[^\w])`)
	dottedName   = regexp.MustCompile(`^([A-Za-z_$][\w$]*(?:\.[A-Za-z_$<][\w$<>]*)+)`)
	initializer  = regexp.MustCompile(`\.<[a-z]+>$`)

	procedureChecks = map[string]bool{
		"procedure_pseudo_code": true,
		"analyze_function":      true,
		"procedure_callers":     true,
		"call_edges":            true,
	}
	other = Origin{Kind: KindOther, Key: OtherKey}
)

func Normalize(source string) Origin {
	first := separators.Split(strings.TrimSpace(source), 2)[0]
	first = strings.TrimSpace(first)
	if match := scriptLine.FindStringSubmatch(first); match != nil {
		return fileOrigin(match[1])
	}
	if match := leadingPath.FindStringSubmatch(first); match != nil {
		return fileOrigin(match[1])
	}
	if match := checkName.FindStringSubmatch(first); match != nil {
		return checkOrigin(match[1], first[len(match[1]):])
	}
	if match := scopedMethod.FindStringSubmatch(first); match != nil {
		return Origin{Kind: KindClass, Key: match[1]}
	}
	if match := decompiled.FindStringSubmatch(first); match != nil {
		return Origin{Kind: KindFunction, Key: match[1]}
	}
	if match := dottedName.FindStringSubmatch(first); match != nil {
		if key, ok := typeKey(initializer.ReplaceAllString(match[1], "")); ok {
			return Origin{Kind: KindClass, Key: key}
		}
	}
	return other
}

func fileOrigin(path string) Origin {
	for _, segment := range strings.Split(path, "/") {
		if segment == parentSegment {
			return other
		}
	}
	if inside, found := strings.CutPrefix(path, preparedAppPrefix); found && inside != "" {
		return Origin{Kind: KindFile, Key: inside}
	}
	if strings.HasPrefix(path, preparedPrefix) {
		return Origin{Kind: KindFile, Key: MainProgramKey}
	}
	return Origin{Kind: KindFile, Key: path}
}

func checkOrigin(name, rest string) Origin {
	if procedureChecks[name] {
		subject := strings.TrimLeft(strings.TrimSpace(rest), `'"(`)
		if match := dottedName.FindStringSubmatch(subject); match != nil {
			if key, ok := typeKey(match[1]); ok {
				return Origin{Kind: KindClass, Key: key}
			}
		}
		if found := address.FindString(rest); found != "" {
			return Origin{Kind: KindFunction, Key: strings.ToLower(found)}
		}
	}
	return Origin{Kind: KindCheck, Key: name}
}

func typeKey(qualified string) (string, bool) {
	if startsUpper(qualified) {
		return qualified, true
	}
	segments := strings.Split(qualified, ".")
	for index, segment := range segments {
		if startsUpper(segment) {
			return strings.Join(segments[:index+1], "."), true
		}
	}
	return "", false
}

func startsUpper(text string) bool {
	for _, first := range text {
		return unicode.IsUpper(first)
	}
	return false
}
