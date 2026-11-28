package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	maxControlBytes = 256 << 10
	maxScriptBytes  = 512 << 10
	maxListed       = 12
	labelRunes      = 16
)

type Script struct {
	Name    string   `json:"name"`
	Size    int64    `json:"size"`
	Signals []string `json:"signals"`
}

type Package struct {
	Format       string      `json:"format"`
	Name         string      `json:"name"`
	Version      string      `json:"version"`
	Architecture string      `json:"architecture"`
	Maintainer   string      `json:"maintainer"`
	Depends      []string    `json:"depends"`
	Scripts      []Script    `json:"scripts"`
	Bundle       *Bundle     `json:"bundle,omitempty"`
	Encrypted    bool        `json:"encrypted,omitempty"`
	MainProgram  string      `json:"main_program,omitempty"`
	Components   []Component `json:"components,omitempty"`
	NetBundle    *NetBundle  `json:"net_bundle,omitempty"`
	Findings     []Finding   `json:"findings"`
}

var debScripts = []string{"preinst", "postinst", "prerm", "postrm", "config"}

var scriptSignals = []struct {
	needle, meaning string
}{
	{"systemctl enable", "设为开机启动的服务"},
	{"systemctl preset", "按系统预设启用服务"},
	{"systemd-update-helper", "注册或更新 systemd 服务"},
	{"systemctl daemon-reload", "重新加载 systemd 配置"},
	{"systemctl restart", "重启服务"},
	{"systemctl try-restart", "重启服务"},
	{"systemctl start", "启动服务"},
	{"update-rc.d", "注册开机启动脚本"},
	{"/etc/systemd/", "写入 systemd 配置"},
	{"/etc/init.d/", "写入 init 脚本"},
	{"crontab", "修改定时任务"},
	{"/etc/cron", "写入定时任务目录"},
	{"curl ", "用 curl 联网"},
	{"wget ", "用 wget 联网"},
	{"useradd", "创建系统用户"},
	{"adduser", "创建系统用户"},
	{"chmod +s", "设置 setuid 位"},
	{"chmod 4", "设置 setuid 位"},
	{"setcap", "授予文件 capability"},
	{"sudoers", "修改 sudo 规则"},
	{"apt-key", "添加软件源密钥"},
	{"/etc/apt/sources.list", "添加软件源"},
	{"rm -rf /", "递归删除绝对路径"},
	{"ld.so.preload", "修改全局预加载库"},
	{"update-alternatives", "注册为系统默认程序"},
	{"modprobe", "加载内核模块"},
	{"launchctl", "加载或启动系统服务（launchd）"},
	{"/library/launchdaemons", "写入开机启动的系统服务"},
	{"/library/launchagents", "写入登录时启动的程序"},
	{"com.apple.quarantine", "改动下载隔离标记"},
	{"spctl", "改动 Gatekeeper 设置"},
	{"osascript", "运行 AppleScript"},
	{"kextload", "加载内核扩展"},
	{"dscl ", "修改用户或群组"},
}

func readCapped(path string, limit int64) ([]byte, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	info, statErr := file.Stat()
	data, readErr := io.ReadAll(io.LimitReader(file, limit))
	if err := errors.Join(statErr, readErr, file.Close()); err != nil {
		return nil, 0, err
	}
	return data, info.Size(), nil
}

func controlFields(data []byte) map[string]string {
	fields := map[string]string{}
	last := ""
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 64<<10), maxControlBytes)
	for scanner.Scan() {
		line := scanner.Text()
		if (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) && last != "" {
			fields[last] += " " + strings.TrimSpace(line)
			continue
		}
		name, value, found := strings.Cut(line, ":")
		if !found || strings.ContainsAny(name, " \t") {
			continue
		}
		last = strings.ToLower(name)
		fields[last] = strings.TrimSpace(value)
	}
	return fields
}

func splitList(value string) []string {
	var items []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

func signalsIn(script []byte) []string {
	lower := strings.ToLower(string(script))
	seen := map[string]bool{}
	var found []string
	for _, signal := range scriptSignals {
		if strings.Contains(lower, signal.needle) && !seen[signal.meaning] {
			seen[signal.meaning] = true
			found = append(found, signal.meaning)
		}
	}
	sort.Strings(found)
	return found
}

func listed(items []string) string {
	if len(items) <= maxListed {
		return strings.Join(items, "、")
	}
	return fmt.Sprintf("%s 等 %d 项", strings.Join(items[:maxListed], "、"), len(items))
}

func (p *Package) describe(controlSource string) {
	identity := fmt.Sprintf("这是一个 %s 安装包：%s %s（%s）。", p.Format, p.Name, p.Version, p.Architecture)
	if p.Maintainer != "" {
		identity += "包里写的维护者是 " + p.Maintainer + "，这是包自己的声明，没有核实。"
	}
	p.Findings = append(p.Findings, Finding{
		Category: "identity", Label: clip(p.Name+" "+p.Version, labelRunes), Summary: clip(identity, summaryRunes),
		Evidence: []Evidence{{Source: controlSource, Detail: clip("Package: "+p.Name+"; Version: "+p.Version, 600)}}, Confidence: "observed",
	})
	if len(p.Depends) > 0 {
		p.Findings = append(p.Findings, Finding{
			Category: "third_party", Label: fmt.Sprintf("声明 %d 项依赖", len(p.Depends)),
			Summary:    clip("安装它之前，包管理器会先满足这些它声明的依赖（包、库或命令）："+listed(p.Depends)+"。", summaryRunes),
			Evidence:   []Evidence{{Source: controlSource, Detail: clip("Depends: "+strings.Join(p.Depends, ", "), 600)}},
			Confidence: "observed",
		})
	}
	if len(p.Scripts) == 0 {
		p.Findings = append(p.Findings, Finding{
			Category: "install_script", Label: "没有安装脚本",
			Summary:    "包里没有安装前后或卸载前后要运行的脚本，安装只是把文件放到位。",
			Evidence:   []Evidence{{Source: controlSource, Detail: "包的元数据里没有声明安装前后或卸载前后运行的脚本"}},
			Confidence: "observed",
		})
		return
	}
	names := make([]string, 0, len(p.Scripts))
	evidence := make([]Evidence, 0, len(p.Scripts))
	notable := false
	for _, script := range p.Scripts {
		names = append(names, script.Name)
		detail := fmt.Sprintf("%d 字节，没有命中需要留意的关键词", script.Size)
		if len(script.Signals) > 0 {
			notable = true
			detail = fmt.Sprintf("%d 字节，脚本里出现：%s", script.Size, strings.Join(script.Signals, "、"))
		}
		evidence = append(evidence, Evidence{Source: script.Name, Detail: clip(detail, 600)})
	}
	summary := "安装或卸载时，这些脚本会以管理员权限运行：" + strings.Join(names, "、") + "。"
	if notable {
		summary += "其中有修改系统启动项、联网或提权一类的命令，细节见证据；这是按关键词扫出来的，没有执行脚本。"
	} else {
		summary += "按关键词扫了一遍，没有发现修改启动项、联网或提权的命令；没有执行脚本。"
	}
	if len(evidence) > 8 {
		evidence = evidence[:8]
	}
	p.Findings = append(p.Findings, Finding{
		Category: "install_script", Label: fmt.Sprintf("%d 个安装脚本", len(p.Scripts)), Summary: clip(summary, summaryRunes),
		Evidence: evidence, Confidence: "observed",
	})
}

func (e *extractor) describePackage() error {
	if e.manifest.Format != FormatDEB {
		return nil
	}
	control := filepath.Join(e.root, debControlDir)
	data, _, err := readCapped(filepath.Join(control, "control"), maxControlBytes)
	if err != nil {
		return fmt.Errorf("%w: no control file", ErrBadPackage)
	}
	fields := controlFields(data)
	pkg := &Package{
		Format: FormatDEB, Name: fields["package"], Version: fields["version"], Architecture: fields["architecture"],
		Maintainer: fields["maintainer"], Depends: append(splitList(fields["pre-depends"]), splitList(fields["depends"])...),
		Scripts: []Script{}, Findings: []Finding{},
	}
	if pkg.Name == "" {
		return fmt.Errorf("%w: control file names no package", ErrBadPackage)
	}
	if pkg.Depends == nil {
		pkg.Depends = []string{}
	}
	for _, name := range debScripts {
		body, size, err := readCapped(filepath.Join(control, name), maxScriptBytes)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		pkg.Scripts = append(pkg.Scripts, Script{Name: name, Size: size, Signals: signalsIn(body)})
	}
	pkg.describe(debControlDir + "/control")
	e.manifest.Package = pkg
	return nil
}
