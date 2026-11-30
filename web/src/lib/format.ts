import type { Category, JobStatus, Limitation, LimitationKind } from "./types";

const units = ["B", "KB", "MB", "GB"] as const;

export function formatBytes(bytes: number): string {
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit += 1;
  }
  const digits = unit === 0 || value >= 100 ? 0 : 1;
  return `${value.toFixed(digits)} ${units[unit] ?? "B"}`;
}

const kindNames: Record<string, string> = {
  apk: "Android 安装包（APK）",
  aab: "Android App Bundle（AAB）",
  xapk: "Android 拆分包（XAPK）",
  apks: "Android 拆分包（APKS）",
  ipa: "iOS 安装包（IPA）",
  jar: "Java 归档（JAR）",
  war: "Java Web 归档（WAR）",
  electron: "Electron 应用",
  zip: "ZIP 压缩包",
  asar: "ASAR 归档",
  elf: "Linux 可执行文件（ELF）",
  appimage: "AppImage",
  pe: "Windows 可执行文件（EXE / DLL）",
  dotnet: ".NET 程序集（EXE / DLL）",
  netbundle: ".NET 单文件程序（EXE）",
  nsis: "Windows 安装程序（NSIS）",
  inno: "Windows 安装程序（Inno Setup）",
  macho: "macOS 可执行文件（Mach-O）",
  tar: "TAR 归档",
  gzip: "GZIP 压缩文件",
  xz: "XZ 压缩文件",
  deb: "Debian 安装包（DEB）",
  rpm: "RPM 安装包",
  "7z": "7z 压缩包",
  dmg: "macOS 磁盘映像（DMG）",
  pkg: "macOS 安装包（PKG）",
  msi: "Windows 安装包（MSI）",
};

export function kindName(kind: string): string {
  return kindNames[kind] ?? kind.toUpperCase();
}

const unsupportedAdvice: Record<string, string> = {
  aab: "AAB 为应用商店分发格式，非可直接安装的 APK；请上传生成的 APK，或 XAPK、APKS 拆分包",
};

export function unsupportedText(kind: string | undefined): string {
  if (!kind) return "无法识别文件类型。仅支持编译后的程序与安装包。";
  const advice = unsupportedAdvice[kind];
  return `检测到 ${kindName(kind)}，暂不支持分析。${advice ? `${advice}。` : "请更换其它格式上传。"}`;
}

const platforms: Record<string, string> = {
  apk: "Android",
  aab: "Android",
  xapk: "Android",
  apks: "Android",
  ipa: "iOS",
  elf: "Linux 程序",
  appimage: "Linux 程序",
  deb: "Linux 安装包",
  rpm: "Linux 安装包",
  pe: "Windows 程序",
  dotnet: ".NET 程序",
  netbundle: ".NET 程序",
  msi: "Windows 安装包",
  nsis: "Windows 安装包",
  inno: "Windows 安装包",
  macho: "macOS 程序",
  dmg: "macOS 安装包",
  pkg: "macOS 安装包",
  jar: "Java",
  war: "Java",
  electron: "Electron 应用",
  asar: "Electron 应用",
};

export function platformOf(kind: string): string {
  return platforms[kind] ?? kind.toUpperCase();
}

const shortKindNames: Record<string, string> = {
  apk: "Android 安装包（APK）",
  elf: "Linux 程序（ELF）",
  pe: "Windows 程序（EXE、DLL）",
  macho: "macOS 程序（Mach-O）",
};

const listedInFull = 4;
const platformOrder = ["Android", "iOS", "Windows 程序", "macOS 程序", "Linux 程序"];

export function acceptedText(accepted: readonly string[], maxUploadBytes: number): string {
  const names = accepted.length > 0 ? accepted.map((kind) => shortKindNames[kind] ?? kindName(kind)) : [shortKindNames.apk ?? "APK"];
  if (names.length <= listedInFull) return `支持 ${names.join("、")}，最大 ${formatBytes(maxUploadBytes)}`;
  const present = new Set(accepted.map((kind) => platforms[kind]));
  const shown = platformOrder.filter((name) => present.has(name));
  return `支持 ${shown.join("、")} 等 ${names.length} 种格式，最大 ${formatBytes(maxUploadBytes)}`;
}

export type Support = "full" | "metadata" | "unsupported";

const supportLabels: Record<Support, string> = {
  full: "完整分析",
  metadata: "仅元数据",
  unsupported: "暂不支持",
};

export function supportLabel(support: Support): string {
  return supportLabels[support];
}

const afterUnpacking = "解包后选取主程序分析，其余文件忽略";
const nativeProgram = "检查加固与依赖并反编译追踪；单次分析仅覆盖部分函数";
const installerPackage = "读取包信息与安装脚本，并分析内置主程序";

const analysisNotes: Record<string, string> = {
  apk: "清单、权限、组件及反编译代码",
  xapk: "仅分析其中的 base APK，其余拆分包与扩展数据忽略",
  apks: "仅分析其中的 base APK，其余拆分包忽略",
  ipa: "读取包声明、隐私权限与签名权限，并分析主程序；忽略内嵌框架与扩展，App Store 加密包仅分析元数据",
  jar: "反编译归档自有类，不打开内嵌库 JAR",
  war: "反编译归档自有类，不打开内嵌库 JAR",
  electron: "仅分析应用自有 JavaScript；node_modules 第三方模块仅列清单",
  asar: "仅分析应用自有 JavaScript；node_modules 第三方模块仅列清单",
  zip: afterUnpacking,
  "7z": `${afterUnpacking}；不支持加密及冷门压缩算法`,
  tar: afterUnpacking,
  gzip: afterUnpacking,
  xz: afterUnpacking,
  elf: nativeProgram,
  pe: nativeProgram,
  macho: `${nativeProgram}；多架构仅选其一，暂不校验签名`,
  appimage: "解出内部文件系统后分析主程序",
  deb: installerPackage,
  rpm: installerPackage,
  pkg: `${installerPackage}；仅读取签名证书名称，不校验签名`,
  nsis: "读取安装脚本中的释放文件与目录并分析主程序；不执行脚本，不解析注册表/快捷方式，不支持 bzip2 压缩",
  inno: "读取文件表并逐一校验 SHA-256 后分析主程序；仅支持 Inno Setup 7.1.1，不支持加密、分卷及脚本执行",
  msi: "读取产品信息、自定义动作与文件清单，解开内嵌 CAB 压缩包并分析主程序；不支持外置 CAB，不校验签名",
  dmg: "读取磁盘映像并分析其中 .app 的主程序；不支持加密映像",
  netbundle: "提取主程序集并仅分析元数据（类型、引用、调用关系、字符串）；忽略运行时与框架库，不反编译方法体",
  dotnet: "仅分析元数据：类型、引用程序集、调用关系、字符串与本地接口声明；不反编译方法体",
};

export function supportNote(kind: string, support: Support): string {
  if (support === "unsupported") return unsupportedAdvice[kind] ?? "可识别该格式，但暂不支持分析";
  return analysisNotes[kind] ?? "";
}

export function describedKinds(): string[] {
  return Object.keys(analysisNotes);
}

export function advisedKinds(): string[] {
  return Object.keys(unsupportedAdvice);
}

export function initialOf(name: string): string {
  const first = Array.from(name.trim())[0];
  return first ? first.toUpperCase() : "?";
}

export function formatDate(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "";
  return `${date.getMonth() + 1} 月 ${date.getDate()} 日`;
}

const stopped: Partial<Record<JobStatus, string>> = {
  failed: "分析未完成",
  budget_exceeded: "已达费用上限，提前结束",
  step_limit: "已达步数上限，提前结束",
  token_limit: "已达用量上限，提前结束",
  timeout: "已达时间上限，提前结束",
};

export function stoppedReason(status: JobStatus): string | undefined {
  return stopped[status];
}

export function confidenceText(confidence: string): string {
  if (confidence === "observed") return "实证";
  if (confidence === "inferred") return "推断";
  return "猜测";
}

const categoryNames: Record<Category, string> = {
  identity: "身份",
  permission: "权限",
  component: "组件",
  network: "网络",
  storage: "存储",
  crypto: "加密",
  sensor: "传感器",
  third_party: "第三方",
  native: "原生库",
  behavior: "行为",
  risk: "值得注意",
  system_api: "系统接口",
  signature: "签名与公证",
  persistence: "自启动与持久化",
  install_script: "安装脚本",
  packer: "打包与加壳",
};

export function categoryName(category: string): string {
  return (categoryNames as Record<string, string>)[category] ?? category;
}

const limitationNames: Record<LimitationKind, string> = {
  packed: "已加壳",
  obfuscated: "代码已混淆",
  encrypted: "内容已加密",
  incomplete: "仅覆盖部分代码",
};

export function limitationName(kind: string): string {
  return (limitationNames as Record<string, string>)[kind] ?? "分析受限";
}

export function limitedResultTitle(limitations: readonly Limitation[]): string {
  const names = Array.from(new Set(limitations.map((item) => limitationName(item.kind))));
  return `结果有限：该应用${names.join("、")}`;
}

export function reportLimitations(status: JobStatus, declared: readonly Limitation[] | undefined): Limitation[] {
  const limitations = [...(declared ?? [])];
  const reason = stoppedReason(status);
  if (reason) {
    limitations.unshift({ kind: "incomplete", detail: `${reason}。以下仅包含中止前已检出的发现，未覆盖部分不代表不存在。` });
  }
  return limitations;
}

export function waitText(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return "";
  if (seconds < 90) return "预计约 1 分钟";
  const minutes = Math.round(seconds / 60);
  if (minutes < 60) return `预计约 ${minutes} 分钟`;
  return `预计约 ${Math.round(minutes / 6) / 10} 小时`;
}

const secondsPerHour = 3600;
const hoursPerDay = 24;

export function retentionText(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return "到期";
  const hours = Math.max(1, Math.round(seconds / secondsPerHour));
  if (hours >= 2 * hoursPerDay && hours % hoursPerDay === 0) return `${hours / hoursPerDay} 天后`;
  return `${hours} 小时后`;
}
