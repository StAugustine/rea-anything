package main

import (
	"debug/macho"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	FormatIPA    = "ipa"
	FormatMacApp = "app"

	ipaPayload             = "Payload"
	ipaInfoName            = "Info.plist"
	ipaProvisionName       = "embedded.mobileprovision"
	macProvisionName       = "embedded.provisionprofile"
	macContents            = "Contents"
	macExecutables         = "MacOS"
	maxBundleDepth         = 4
	loadEncryptionInfo     = 0x21
	loadEncryptionInfo64   = 0x2c
	loadCodeSignature      = 0x1d
	signatureSuperBlob     = 0xfade0cc0
	signatureEntitlement   = 0xfade7171
	entitlementSlot        = 5
	maxSignatureBytes      = 8 << 20
	maxSignatureBlobs      = 64
	linkeditCommandBytes   = 16
	encryptionCommandBytes = 20
)

var usageMeanings = map[string]string{
	"NSCameraUsageDescription":                     "相机",
	"NSMicrophoneUsageDescription":                 "麦克风",
	"NSPhotoLibraryUsageDescription":               "相册（读）",
	"NSPhotoLibraryAddUsageDescription":            "相册（写）",
	"NSLocationWhenInUseUsageDescription":          "使用期间的位置",
	"NSLocationAlwaysUsageDescription":             "始终获取位置",
	"NSLocationAlwaysAndWhenInUseUsageDescription": "始终获取位置",
	"NSContactsUsageDescription":                   "通讯录",
	"NSCalendarsUsageDescription":                  "日历",
	"NSRemindersUsageDescription":                  "提醒事项",
	"NSBluetoothAlwaysUsageDescription":            "蓝牙",
	"NSBluetoothPeripheralUsageDescription":        "蓝牙",
	"NSLocalNetworkUsageDescription":               "本地网络",
	"NSFaceIDUsageDescription":                     "面容 ID",
	"NSMotionUsageDescription":                     "运动与健身",
	"NSHealthShareUsageDescription":                "健康数据（读）",
	"NSHealthUpdateUsageDescription":               "健康数据（写）",
	"NSSpeechRecognitionUsageDescription":          "语音识别",
	"NSUserTrackingUsageDescription":               "跨应用跟踪",
	"NSAppleMusicUsageDescription":                 "媒体资料库",
	"NSSiriUsageDescription":                       "Siri",
	"NFCReaderUsageDescription":                    "NFC",
	"NSAudioCaptureUsageDescription":               "系统播放的声音",
	"NSDesktopFolderUsageDescription":              "桌面文件夹",
	"NSDocumentsFolderUsageDescription":            "文稿文件夹",
	"NSDownloadsFolderUsageDescription":            "下载文件夹",
	"NSNetworkVolumesUsageDescription":             "网络磁盘",
	"NSRemovableVolumesUsageDescription":           "可移动磁盘",
	"NSAppleEventsUsageDescription":                "控制其他应用",
	"NSSystemAdministrationUsageDescription":       "系统管理",
}

type Bundle struct {
	Directory     string   `json:"directory"`
	Desktop       bool     `json:"desktop"`
	Identifier    string   `json:"identifier"`
	Name          string   `json:"name"`
	Version       string   `json:"version"`
	Build         string   `json:"build"`
	MinimumOS     string   `json:"minimum_os"`
	Executable    string   `json:"executable"`
	Usage         []string `json:"usage"`
	Schemes       []string `json:"schemes"`
	Background    []string `json:"background"`
	ArbitraryHTTP bool     `json:"arbitrary_http"`
	Frameworks    []string `json:"frameworks"`
	Extensions    []string `json:"extensions"`
	Provisioned   bool     `json:"provisioned"`
	Signed        bool     `json:"signed"`
	Entitlements  []string `json:"entitlements"`
	Debuggable    bool     `json:"debuggable"`
	Team          string   `json:"team"`
}

const platformIOS = "ios"

var (
	teamIdentifier   = regexp.MustCompile(`^[A-Z0-9]{10}$`)
	bundleIdentifier = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,254}$`)
)

func teamIn(entitlements map[string]any) string {
	if team, _ := entitlements["com.apple.developer.team-identifier"].(string); teamIdentifier.MatchString(team) {
		return team
	}
	application, _ := entitlements["application-identifier"].(string)
	if prefix, _, found := strings.Cut(application, "."); found && teamIdentifier.MatchString(prefix) {
		return prefix
	}
	return ""
}

func (b *Bundle) identity() *Identity {
	if b == nil || b.Desktop || !bundleIdentifier.MatchString(b.Identifier) {
		return nil
	}
	return &Identity{Platform: platformIOS, Identifier: b.Identifier, Version: b.Version, Build: b.Build, Team: b.Team, Unverified: "not_checked"}
}

func text(entries map[string]any, key string) string {
	value, _ := entries[key].(string)
	return plain(value)
}

func texts(value any) []string {
	items, _ := value.([]any)
	var found []string
	for _, item := range items {
		if entry, isText := item.(string); isText {
			if cleaned := plain(entry); cleaned != "" {
				found = append(found, cleaned)
			}
		}
	}
	return found
}

func (b *Bundle) readInfo(info map[string]any) {
	b.Identifier, b.Version, b.Build = text(info, "CFBundleIdentifier"), text(info, "CFBundleShortVersionString"), text(info, "CFBundleVersion")
	b.MinimumOS, b.Executable = text(info, "MinimumOSVersion"), text(info, "CFBundleExecutable")
	if b.Desktop {
		b.MinimumOS = text(info, "LSMinimumSystemVersion")
	}
	b.Name = text(info, "CFBundleDisplayName")
	if b.Name == "" {
		b.Name = text(info, "CFBundleName")
	}
	for key := range info {
		if strings.HasSuffix(key, "UsageDescription") && plain(key) == key {
			b.Usage = append(b.Usage, key)
		}
	}
	sort.Strings(b.Usage)
	urlTypes, _ := info["CFBundleURLTypes"].([]any)
	for _, urlType := range urlTypes {
		if entry, isDictionary := urlType.(map[string]any); isDictionary {
			b.Schemes = append(b.Schemes, texts(entry["CFBundleURLSchemes"])...)
		}
	}
	b.Background = texts(info["UIBackgroundModes"])
	if transport, isDictionary := info["NSAppTransportSecurity"].(map[string]any); isDictionary {
		b.ArbitraryHTTP, _ = transport["NSAllowsArbitraryLoads"].(bool)
	}
}

func (b *Bundle) readLayout(files []File) {
	frameworks, extensions := map[string]bool{}, map[string]bool{}
	for _, file := range files {
		inside, found := strings.CutPrefix(file.Path, b.contents()+"/")
		if !found {
			continue
		}
		parts := strings.Split(inside, "/")
		switch {
		case inside == ipaProvisionName || inside == macProvisionName:
			b.Provisioned = true
		case len(parts) >= 2 && parts[0] == "Frameworks" && (strings.HasSuffix(parts[1], ".framework") || strings.HasSuffix(parts[1], ".dylib")):
			frameworks[plain(parts[1])] = true
		case len(parts) >= 2 && parts[0] == "PlugIns" && strings.HasSuffix(parts[1], ".appex"):
			extensions[plain(parts[1])] = true
		}
	}
	b.Frameworks, b.Extensions = sortedNames(frameworks), sortedNames(extensions)
}

func (b *Bundle) contents() string {
	if b.Desktop {
		return b.Directory + "/" + macContents
	}
	return b.Directory
}

func (b *Bundle) executablePath() string {
	if b.Desktop {
		return b.contents() + "/" + macExecutables + "/" + b.Executable
	}
	return b.contents() + "/" + b.Executable
}

func sortedNames(set map[string]bool) []string {
	names := make([]string, 0, len(set))
	for name := range set {
		if name != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

type signing struct {
	encrypted    bool
	signed       bool
	entitlements map[string]any
}

func entitlementsIn(blob []byte) map[string]any {
	if len(blob) < 12 || binary.BigEndian.Uint32(blob) != signatureSuperBlob {
		return nil
	}
	count := binary.BigEndian.Uint32(blob[8:])
	if count > maxSignatureBlobs || len(blob) < 12+int(count)*8 {
		return nil
	}
	for i := 0; i < int(count); i++ {
		slot, offset := binary.BigEndian.Uint32(blob[12+i*8:]), int64(binary.BigEndian.Uint32(blob[16+i*8:]))
		if slot != entitlementSlot || offset < 0 || offset+8 > int64(len(blob)) {
			continue
		}
		length := int64(binary.BigEndian.Uint32(blob[offset+4:]))
		if binary.BigEndian.Uint32(blob[offset:]) != signatureEntitlement || length < 8 || offset+length > int64(len(blob)) {
			return nil
		}
		parsed, err := parsePlist(blob[offset+8 : offset+length])
		if err != nil {
			return nil
		}
		return parsed
	}
	return nil
}

func inspectSlice(image *macho.File, whole io.ReaderAt, base int64) signing {
	var found signing
	for _, load := range image.Loads {
		raw := load.Raw()
		if len(raw) < linkeditCommandBytes {
			continue
		}
		switch image.ByteOrder.Uint32(raw) {
		case loadEncryptionInfo, loadEncryptionInfo64:
			if len(raw) < encryptionCommandBytes {
				continue
			}
			found.encrypted = found.encrypted || image.ByteOrder.Uint32(raw[16:]) != 0
		case loadCodeSignature:
			offset, size := int64(image.ByteOrder.Uint32(raw[8:])), int64(image.ByteOrder.Uint32(raw[12:]))
			if size <= 0 || size > maxSignatureBytes {
				continue
			}
			blob := make([]byte, size)
			if _, err := whole.ReadAt(blob, base+offset); err != nil {
				continue
			}
			found.signed = true
			found.entitlements = entitlementsIn(blob)
		}
	}
	return found
}

func inspectSigning(executable string) (found signing, err error) {
	file, err := os.Open(executable)
	if err != nil {
		return signing{}, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if fat, fatErr := macho.NewFatFile(file); fatErr == nil {
		for _, arch := range fat.Arches {
			slice := inspectSlice(arch.File, file, int64(arch.Offset))
			found.encrypted = found.encrypted || slice.encrypted
			if slice.signed && !found.signed {
				found.signed, found.entitlements = true, slice.entitlements
			}
		}
		return found, nil
	}
	thin, err := macho.NewFile(file)
	if err != nil {
		return signing{}, fmt.Errorf("%w: the bundle executable is not a Mach-O file", ErrBadPackage)
	}
	return inspectSlice(thin, file, 0), nil
}

func (b *Bundle) readSigning(found signing) {
	b.Signed = found.signed
	for key := range found.entitlements {
		if cleaned := plain(key); cleaned == key {
			b.Entitlements = append(b.Entitlements, key)
		}
	}
	sort.Strings(b.Entitlements)
	b.Debuggable, _ = found.entitlements["get-task-allow"].(bool)
	b.Team = teamIn(found.entitlements)
}

func usageNames(keys []string) []string {
	names := make([]string, 0, len(keys))
	for _, key := range keys {
		if meaning, known := usageMeanings[key]; known {
			names = append(names, meaning+"（"+key+"）")
			continue
		}
		names = append(names, key)
	}
	return names
}

func (b *Bundle) findings(encrypted bool) []Finding {
	infoSource := b.contents() + "/" + ipaInfoName
	form, system, unsigned := "iOS 应用包（IPA）", "iOS", "这样的包不能直接装到未越狱的设备上。"
	if b.Desktop {
		form, system, unsigned = "macOS 应用包（.app）", "macOS", "没有签名的应用，系统默认会拦下来。"
	}
	identity := fmt.Sprintf("这是一个 %s：%s，包标识 %s，版本 %s（构建号 %s），要求 %s %s 或更高，主程序是 %s。这些都是包自己的声明，没有核实。",
		form, b.Name, b.Identifier, b.Version, b.Build, system, b.MinimumOS, b.Executable)
	found := []Finding{{
		Category: "identity", Label: clip(b.Name+" "+b.Version, labelRunes), Summary: clip(identity, summaryRunes),
		Evidence:   []Evidence{{Source: clip(infoSource, sourceRunes), Detail: clip("CFBundleIdentifier: "+b.Identifier+"; CFBundleShortVersionString: "+b.Version+"; MinimumOSVersion: "+b.MinimumOS, summaryRunes)}},
		Confidence: "observed",
	}}
	usage := Finding{
		Category: "permission", Label: "没有隐私权限说明", Confidence: "observed",
		Summary:  "Info.plist 里没有任何需要向用户说明用途的隐私权限（相机、麦克风、位置、相册等）。没有说明的权限，系统不会放行。",
		Evidence: []Evidence{{Source: clip(infoSource, sourceRunes), Detail: "没有以 UsageDescription 结尾的键"}},
	}
	if len(b.Usage) > 0 {
		usage.Label = fmt.Sprintf("%d 项隐私权限", len(b.Usage))
		usage.Summary = clip("应用声明了会向用户申请这些隐私权限："+listed(usageNames(b.Usage))+"。声明了不等于一定会用到，要看代码。", summaryRunes)
		usage.Evidence = []Evidence{{Source: clip(infoSource, sourceRunes), Detail: clip(strings.Join(b.Usage, ", "), summaryRunes)}}
	}
	found = append(found, usage)
	signature := Finding{Category: "signature", Label: "没有代码签名", Confidence: "observed",
		Summary:  "主程序里没有代码签名，也就没有权限声明（entitlements）。" + unsigned,
		Evidence: []Evidence{{Source: clip(b.executablePath(), sourceRunes), Detail: "没有 LC_CODE_SIGNATURE 加载命令"}},
	}
	if b.Signed {
		signature.Label = fmt.Sprintf("签名带 %d 项权限", len(b.Entitlements))
		summary := "主程序带有代码签名（只读出了内容，没有验证签名是否有效、由谁签发）。"
		if len(b.Entitlements) > 0 {
			summary += "签名里声明的权限（entitlements）：" + listed(b.Entitlements) + "。"
		} else {
			summary += "签名里没有读到权限声明（entitlements）。"
		}
		if b.Team != "" {
			summary += "签名里写的团队标识是 " + b.Team + "；这是文件自己写的，这里没有验证签名。"
		}
		if b.Debuggable {
			summary += "其中 get-task-allow 为真，说明这是允许调试器附加的开发构建。"
		}
		switch {
		case b.Provisioned && b.Desktop:
			summary += "包里带有描述文件（embedded.provisionprofile），说明它用到了需要苹果单独授权的能力。"
		case b.Provisioned:
			summary += "包里带有描述文件（embedded.mobileprovision），是开发、测试或企业分发的包；App Store 下载的包没有这个文件。"
		}
		if b.Desktop && sandboxed(b.Entitlements) {
			summary += "声明了应用沙盒（com.apple.security.app-sandbox）。"
		}
		signature.Summary = clip(summary, summaryRunes)
		signature.Evidence = []Evidence{{Source: clip(b.executablePath(), sourceRunes), Detail: clip("LC_CODE_SIGNATURE 中的 entitlements："+strings.Join(b.Entitlements, ", "), summaryRunes)}}
	}
	found = append(found, signature)
	if len(b.Frameworks)+len(b.Extensions) > 0 {
		summary := ""
		if len(b.Frameworks) > 0 {
			summary += fmt.Sprintf("应用内嵌了 %d 个框架或动态库：%s。", len(b.Frameworks), listed(b.Frameworks))
		}
		if len(b.Extensions) > 0 {
			summary += fmt.Sprintf("带有 %d 个应用扩展：%s。", len(b.Extensions), listed(b.Extensions))
		}
		summary += "这次只分析主程序，没有分析它们的代码。"
		found = append(found, Finding{
			Category: "component", Label: fmt.Sprintf("%d 个框架与扩展", len(b.Frameworks)+len(b.Extensions)), Summary: clip(summary, summaryRunes),
			Evidence:   []Evidence{{Source: clip(b.contents(), sourceRunes), Detail: clip(strings.Join(append(append([]string{}, b.Frameworks...), b.Extensions...), ", "), summaryRunes)}},
			Confidence: "observed",
		})
	}
	var declared []string
	if len(b.Schemes) > 0 {
		declared = append(declared, "注册了 URL scheme（别的应用或网页可以用它唤起这个应用）："+listed(b.Schemes))
	}
	if len(b.Background) > 0 {
		declared = append(declared, "声明了后台运行模式："+listed(b.Background))
	}
	if b.ArbitraryHTTP {
		declared = append(declared, "关闭了系统对明文 HTTP 的限制（NSAllowsArbitraryLoads）")
	}
	if len(declared) > 0 {
		found = append(found, Finding{
			Category: "behavior", Label: "系统集成声明", Summary: clip("Info.plist 里的声明："+strings.Join(declared, "；")+"。", summaryRunes),
			Evidence:   []Evidence{{Source: clip(infoSource, sourceRunes), Detail: "CFBundleURLTypes、UIBackgroundModes、NSAppTransportSecurity"}},
			Confidence: "observed",
		})
	}
	if encrypted {
		found = append(found, Finding{
			Category: "packer", Label: "主程序已加密",
			Summary:    "主程序的代码段是加密的（App Store 分发的应用都这样，只有在设备上运行时才解密）。代码本身读不到，这次只能分析包的元数据、加载命令和未加密的部分。",
			Evidence:   []Evidence{{Source: clip(b.executablePath(), sourceRunes), Detail: "LC_ENCRYPTION_INFO 的 cryptid 不为 0"}},
			Confidence: "observed",
		})
	}
	return found
}

func sandboxed(entitlements []string) bool {
	for _, entitlement := range entitlements {
		if entitlement == "com.apple.security.app-sandbox" {
			return true
		}
	}
	return false
}

func insideAnotherBundle(parts []string) bool {
	for _, part := range parts {
		if strings.HasSuffix(part, ".app") {
			return true
		}
	}
	return false
}

func bundleDirectory(files []File) (directory string, desktop bool) {
	var phone, mac []string
	for _, file := range files {
		parts := strings.Split(file.Path, "/")
		count := len(parts)
		switch {
		case count == 3 && parts[0] == ipaPayload && strings.HasSuffix(parts[1], ".app") && parts[2] == ipaInfoName:
			phone = append(phone, path.Dir(file.Path))
		case count >= 3 && count <= maxBundleDepth+2 && parts[count-1] == ipaInfoName && parts[count-2] == macContents &&
			strings.HasSuffix(parts[count-3], ".app") && !insideAnotherBundle(parts[:count-3]):
			mac = append(mac, strings.Join(parts[:count-2], "/"))
		}
	}
	switch {
	case len(phone) == 1 && len(mac) == 0:
		return phone[0], false
	case len(mac) == 1 && len(phone) == 0:
		return mac[0], true
	}
	return "", false
}

func (e *extractor) describeBundle() error {
	if e.manifest.Package != nil {
		return nil
	}
	directory, desktop := bundleDirectory(e.manifest.Files)
	if directory == "" {
		return nil
	}
	err := e.describeBundleAt(directory, desktop)
	if desktop && errors.Is(err, ErrBadPackage) {
		return nil
	}
	return err
}

func (e *extractor) describeBundleAt(directory string, desktop bool) error {
	bundle := &Bundle{Directory: directory, Desktop: desktop, Usage: []string{}, Schemes: []string{}, Background: []string{}, Entitlements: []string{}}
	data, size, err := readCapped(filepath.Join(e.root, filepath.FromSlash(bundle.contents()), ipaInfoName), plistMaxBytes)
	if err != nil {
		return err
	}
	if size > plistMaxBytes {
		return fmt.Errorf("%w: Info.plist is larger than %d bytes", ErrBadPackage, plistMaxBytes)
	}
	info, err := parsePlist(data)
	if err != nil {
		return errors.Join(ErrBadPackage, err)
	}
	bundle.readInfo(info)
	if bundle.Identifier == "" || bundle.Executable == "" || strings.ContainsAny(bundle.Executable, "/\\") {
		return fmt.Errorf("%w: Info.plist names no bundle identifier or executable", ErrBadPackage)
	}
	bundle.readLayout(e.manifest.Files)
	if !e.seen[bundle.executablePath()] {
		return fmt.Errorf("%w: the executable Info.plist names is not in the bundle", ErrBadPackage)
	}
	found, err := inspectSigning(filepath.Join(e.root, filepath.FromSlash(bundle.executablePath())))
	if err != nil {
		return err
	}
	bundle.readSigning(found)
	format := FormatIPA
	if desktop {
		format = FormatMacApp
	}
	e.manifest.Package = &Package{
		Format: format, Name: bundle.Identifier, Version: bundle.Version, Depends: []string{}, Scripts: []Script{},
		Bundle: bundle, Encrypted: found.encrypted, MainProgram: bundle.executablePath(), Findings: bundle.findings(found.encrypted),
	}
	return nil
}
