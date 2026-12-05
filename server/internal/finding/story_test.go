package finding

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validStory = `{"headline":"抖音的命令行工具","features":[{"title":"扫码登录","body":"终端里显示二维码。","cites":["扫码登录"]}],"secrets":[{"title":"渠道标记","body":"记下你从哪里来。","cites":["内嵌安装脚本"]}],"steps":[{"title":"登记电脑","body":"可能向字节登记。","undisclosed":true,"cites":["设备注册与埋点","四个 HTTPS 接口"]}],"knows":[{"subject":"你的电脑","data":"设备信息","holder":"字节跳动","cites":["设备注册与埋点"]}]}`

func overviewWithStory(story string) string {
	return strings.TrimSuffix(validOverview, "}") + `,"story":` + story + `}`
}

func TestParseOverviewAcceptsStory(t *testing.T) {
	got, err := ParseOverview(json.RawMessage(overviewWithStory(validStory)))
	if err != nil {
		t.Fatal(err)
	}
	if got.Story == nil || got.Story.Headline != "抖音的命令行工具" || !got.Story.Steps[0].Undisclosed || len(got.Story.Steps[0].Cites) != 2 || got.Story.Knows[0].Holder != "字节跳动" {
		t.Fatalf("%+v", got.Story)
	}
	plain, err := ParseOverview(json.RawMessage(validOverview))
	if err != nil || plain.Story != nil {
		t.Fatalf("an overview without a story must stay valid: %+v %v", plain.Story, err)
	}
}

func TestParseOverviewRejectsBadStories(t *testing.T) {
	invalid := map[string]string{
		"no headline":            strings.Replace(validStory, `"headline":"抖音的命令行工具",`, ``, 1),
		"long headline":          strings.Replace(validStory, "抖音的命令行工具", strings.Repeat("长", maxStoryHeadline+1), 1),
		"no cites":               strings.Replace(validStory, `,"cites":["扫码登录"]`, ``, 1),
		"empty cites":            strings.Replace(validStory, `["扫码登录"]`, `[]`, 1),
		"blank cite":             strings.Replace(validStory, `["扫码登录"]`, `[" "]`, 1),
		"too many cites":         strings.Replace(validStory, `["扫码登录"]`, `["a","b","c","d","e"]`, 1),
		"model sets findings":    strings.Replace(validStory, `"cites":["扫码登录"]`, `"cites":["扫码登录"],"findings":[3]`, 1),
		"model sets confidence":  strings.Replace(validStory, `"cites":["内嵌安装脚本"]`, `"cites":["内嵌安装脚本"],"confidence":"observed"`, 1),
		"undisclosed feature":    strings.Replace(validStory, `"title":"扫码登录",`, `"title":"扫码登录","undisclosed":true,`, 1),
		"long body":              strings.Replace(validStory, "记下你从哪里来。", strings.Repeat("长", maxStoryBody+1), 1),
		"long holder":            strings.Replace(validStory, `"holder":"字节跳动"`, `"holder":"`+strings.Repeat("长", maxStoryTerm+1)+`"`, 1),
		"unknown story field":    strings.Replace(validStory, `{"headline"`, `{"tone":"spicy","headline"`, 1),
		"too many secrets":       strings.Replace(validStory, `"secrets":[`, `"secrets":[`+strings.Repeat(`{"title":"t","body":"b","cites":["c"]},`, maxSecrets), 1),
		"control characters":     strings.Replace(validStory, "终端里显示二维码。", `\u0007`, 1),
		"knows without a holder": strings.Replace(validStory, `,"holder":"字节跳动"`, ``, 1),
	}
	for name, story := range invalid {
		if _, err := ParseOverview(json.RawMessage(overviewWithStory(story))); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestStoryRulesAreTheSameInTheModelTool(t *testing.T) {
	for _, file := range []string{"story.go", "overview.go"} {
		ours, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		theirs, err := os.ReadFile(filepath.Join("..", "..", "..", "mcp-findings", file))
		if err != nil {
			t.Fatal(err)
		}
		body := func(source []byte) []byte {
			_, rest, _ := bytes.Cut(source, []byte("\n"))
			return rest
		}
		if !bytes.Equal(body(ours), body(theirs)) {
			t.Errorf("%s differs from mcp-findings/%s: the model tool and the server must apply the same rules", file, file)
		}
	}
}
