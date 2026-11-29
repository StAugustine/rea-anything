package activity

import (
	"encoding/json"
	"regexp"
	"strings"
)

const (
	OtherTool      = "other"
	FindingTool    = "emit_finding"
	OverviewTool   = "write_overview"
	reaPrefix      = "mcp__rea__"
	findingsPrefix = "mcp__findings__"
	maxSymbolBytes = 120
	maxInputBytes  = 64 << 10
)

type Activity struct {
	Tool   string
	Symbol string
}

var (
	identifier    = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*(?:(?:\.|::)[A-Za-z_$][A-Za-z0-9_$]*)*$`)
	address       = regexp.MustCompile(`^0x[0-9a-fA-F]{1,16}$`)
	symbolFields  = []string{"procedure", "class_name"}
	findingsTools = map[string]bool{FindingTool: true, OverviewTool: true}
)

type Describer struct {
	allowed map[string]bool
	clean   func(string) (string, int)
}

func NewDescriber(allowedTools []string, clean func(string) (string, int)) *Describer {
	allowed := make(map[string]bool, len(allowedTools))
	for _, tool := range allowedTools {
		allowed[tool] = true
	}
	return &Describer{allowed: allowed, clean: clean}
}

func (d *Describer) Describe(tool string, input json.RawMessage) Activity {
	if name, ok := strings.CutPrefix(tool, findingsPrefix); ok && findingsTools[name] {
		return Activity{Tool: name}
	}
	name, ok := strings.CutPrefix(tool, reaPrefix)
	if !ok || !d.allowed[name] {
		return Activity{Tool: OtherTool}
	}
	return Activity{Tool: name, Symbol: d.symbol(input)}
}

func (d *Describer) symbol(input json.RawMessage) string {
	if len(input) == 0 || len(input) > maxInputBytes {
		return ""
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(input, &fields); err != nil {
		return ""
	}
	for _, field := range symbolFields {
		var value string
		if err := json.Unmarshal(fields[field], &value); err != nil {
			continue
		}
		if d.safe(value) {
			return value
		}
	}
	return ""
}

func (d *Describer) safe(value string) bool {
	if value == "" || len(value) > maxSymbolBytes {
		return false
	}
	if !identifier.MatchString(value) && !address.MatchString(value) {
		return false
	}
	cleaned, found := d.clean(value)
	return found == 0 && cleaned == value
}
