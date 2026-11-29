package activity

import (
	"strings"
	"testing"

	"rea-anything/server/internal/redact"
)

const modelKey = "sk-platform-key-abcdefghijklmnop"

func describer() *Describer {
	return NewDescriber([]string{"inspect_android_class", "procedure_pseudo_code", "search_strings"}, redact.New(modelKey).Text)
}

func TestDescribeNamesOnlyAllowedToolsAndStrictSymbols(t *testing.T) {
	cases := []struct {
		name, tool, input string
		want              Activity
	}{
		{"class name", "mcp__rea__inspect_android_class", `{"path":"/in/sample.apk","class_name":"org.example.app.Main"}`, Activity{"inspect_android_class", "org.example.app.Main"}},
		{"inner class", "mcp__rea__inspect_android_class", `{"class_name":"a.b.Outer$Inner"}`, Activity{"inspect_android_class", "a.b.Outer$Inner"}},
		{"address", "mcp__rea__procedure_pseudo_code", `{"procedure":"0x14001dbc0"}`, Activity{"procedure_pseudo_code", "0x14001dbc0"}},
		{"scoped name", "mcp__rea__procedure_pseudo_code", `{"procedure":"AppDelegate::boot"}`, Activity{"procedure_pseudo_code", "AppDelegate::boot"}},
		{"search patterns are never passed on", "mcp__rea__search_strings", `{"pattern":"password"}`, Activity{"search_strings", ""}},
		{"other argument names are ignored", "mcp__rea__inspect_android_class", `{"path":"com.example.Leak","query":"com.example.Leak"}`, Activity{"inspect_android_class", ""}},
		{"spaces", "mcp__rea__procedure_pseudo_code", `{"procedure":"main; rm -rf /"}`, Activity{"procedure_pseudo_code", ""}},
		{"path", "mcp__rea__procedure_pseudo_code", `{"procedure":"/etc/passwd"}`, Activity{"procedure_pseudo_code", ""}},
		{"markup", "mcp__rea__procedure_pseudo_code", `{"procedure":"<script>alert(1)</script>"}`, Activity{"procedure_pseudo_code", ""}},
		{"url", "mcp__rea__procedure_pseudo_code", `{"procedure":"https://internal.example/x"}`, Activity{"procedure_pseudo_code", ""}},
		{"not a string", "mcp__rea__procedure_pseudo_code", `{"procedure":{"name":"main"}}`, Activity{"procedure_pseudo_code", ""}},
		{"too long", "mcp__rea__procedure_pseudo_code", `{"procedure":"` + strings.Repeat("a", 121) + `"}`, Activity{"procedure_pseudo_code", ""}},
		{"broken input", "mcp__rea__procedure_pseudo_code", `{"procedure":`, Activity{"procedure_pseudo_code", ""}},
		{"no input", "mcp__rea__procedure_pseudo_code", ``, Activity{"procedure_pseudo_code", ""}},
		{"tool outside the profile", "mcp__rea__capture_process_scenario", `{"procedure":"main"}`, Activity{OtherTool, ""}},
		{"built-in tool", "bash", `{"command":"id"}`, Activity{OtherTool, ""}},
		{"unknown server", "mcp__evil__inspect_android_class", `{"class_name":"a.B"}`, Activity{OtherTool, ""}},
		{"tool name is never echoed", "mcp__rea__" + modelKey, `{}`, Activity{OtherTool, ""}},
		{"finding", "mcp__findings__emit_finding", `{"label":"secret label"}`, Activity{FindingTool, ""}},
		{"overview", "mcp__findings__write_overview", `{"procedure":"main"}`, Activity{OverviewTool, ""}},
		{"unknown findings tool", "mcp__findings__drop_everything", `{}`, Activity{OtherTool, ""}},
	}
	for _, c := range cases {
		if got := describer().Describe(c.tool, []byte(c.input)); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestSymbolThatLooksLikeASecretIsDropped(t *testing.T) {
	secrets := []string{
		modelKey,
		"ghp_abcdefghijklmnopqrstuvwxyz0123456789",
		"AKIAIOSFODNN7EXAMPLE",
		"com.example." + modelKey,
	}
	for _, secret := range secrets {
		for _, field := range []string{"procedure", "class_name"} {
			got := describer().Describe("mcp__rea__inspect_android_class", []byte(`{"`+field+`":"`+secret+`"}`))
			if got.Symbol != "" || strings.Contains(got.Tool, secret) {
				t.Errorf("%s in %s was passed on: %+v", secret, field, got)
			}
		}
	}
}
