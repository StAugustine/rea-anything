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
  "7z": "这里解不了 7z；请先在自己电脑上解压，把里面的程序单独上传，或者重新打包成 zip 或 tar.gz",
  nsis: "这里拆不开这种安装程序，分析它本身只能看到安装器的外壳；请先在自己的电脑上安装（或用解压工具打开它），把装出来的主程序 exe 单独上传，或者把安装目录打成 zip 上传",
  inno: "这里拆不开这种安装程序，分析它本身只能看到安装器的外壳；请先在自己的电脑上安装（或用解压工具打开它），把装出来的主程序 exe 单独上传，或者把安装目录打成 zip 上传",
  msi: "这里拆不开 MSI 安装包；请先安装（或用 msiexec /a 解出文件），把里面的主程序 exe 单独上传，或者把解出的目录打成 zip 上传",
  aab: "AAB 是提交给应用商店的发布格式，里面不是可以直接安装的 APK；请上传由它生成的 APK，或者 XAPK、APKS 拆分包",
};

export function unsupportedText(kind: string | undefined, supported: readonly string[]): string {
  const accepted = supported.length > 0 ? supported.map(kindName).join("、") : "Android 安装包（APK）";
  if (!kind) return `认不出这是什么文件。目前支持：${accepted}。`;
  const advice = unsupportedAdvice[kind];
  return `这是${kindName(kind)}，认出来了，但目前还不能分析。${advice ? `${advice}。` : ""}目前支持：${accepted}。`;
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

const afterUnpacking = "解开后选出一个主程序来分析，其余文件不看";
const nativeProgram = "检查加固与依赖，反编译并追踪代码；一次分析只读得完一部分函数";
const installerPackage = "读出包信息、安装脚本，再分析里面的主程序";

const analysisNotes: Record<string, string> = {
  apk: "清单、权限、组件，以及反编译后的代码",
  xapk: "取其中的 base APK 分析，其余拆分包与扩展数据不看",
  apks: "取其中的 base APK 分析，其余拆分包不看",
  ipa: "读出包的声明、隐私权限与签名里的权限，再分析主程序；内嵌的框架与扩展不看，App Store 的加密包只能看元数据",
  jar: "反编译归档自己的类；内嵌的库 jar 不打开",
  war: "反编译归档自己的类；内嵌的库 jar 不打开",
  electron: "只分析应用自己的 JavaScript；node_modules 里的第三方模块只列清单",
  asar: "只分析应用自己的 JavaScript；node_modules 里的第三方模块只列清单",
  zip: afterUnpacking,
  tar: afterUnpacking,
  gzip: afterUnpacking,
  xz: afterUnpacking,
  elf: nativeProgram,
  pe: nativeProgram,
  macho: `${nativeProgram}；多架构的文件只看其中一个架构，签名在这里无法核验`,
  appimage: "解出内部的文件系统，再分析主程序",
  deb: installerPackage,
  rpm: installerPackage,
  pkg: `${installerPackage}；只读出签名证书上的名字，不验证签名`,
  dmg: "读出磁盘映像里的文件，再分析其中 .app 的主程序；目前只读得了 HFS+ 文件系统与 zlib、bzip2、lzma 压缩的映像，用 APFS 或 lzfse 的读不了",
  netbundle: "从打包的文件里取出应用自己的主程序集，只读它的元数据（类型、引用、调用关系、字符串）；随包的运行时与框架库、其余自有程序集不看，方法体不会反编译成 C#",
  dotnet: "只读元数据：类型、引用的程序集、调用关系、字符串、本地接口声明；方法体不会反编译成 C#",
};

export function supportNote(kind: string, support: Support): string {
  if (support === "unsupported") return unsupportedAdvice[kind] ?? "认得出这种文件，但目前还不能分析";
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
  failed: "分析没有完成",
  budget_exceeded: "到达费用上限，已提前结束",
  step_limit: "到达步数上限，已提前结束",
  token_limit: "到达用量上限，已提前结束",
  timeout: "到达时间上限，已提前结束",
};

export function stoppedReason(status: JobStatus): string | undefined {
  return stopped[status];
}

export function confidenceText(confidence: string): string {
  if (confidence === "observed") return "直接读到";
  if (confidence === "inferred") return "由观察推断";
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
  packed: "加了壳",
  obfuscated: "代码被混淆",
  encrypted: "内容被加密",
  incomplete: "只看了一部分",
};

export function limitationName(kind: string): string {
  return (limitationNames as Record<string, string>)[kind] ?? "分析受限";
}

export function limitedResultTitle(limitations: readonly Limitation[]): string {
  const names = Array.from(new Set(limitations.map((item) => limitationName(item.kind))));
  return `结果有限：这个应用${names.join("、")}`;
}

export function reportLimitations(status: JobStatus, declared: readonly Limitation[] | undefined): Limitation[] {
  const limitations = [...(declared ?? [])];
  const reason = stoppedReason(status);
  if (reason) {
    limitations.unshift({ kind: "incomplete", detail: `${reason}。下面只是结束之前已经找到的发现，没看到的部分不代表没有。` });
  }
  return limitations;
}

export function waitText(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return "";
  if (seconds < 90) return "大约还要等 1 分钟";
  const minutes = Math.round(seconds / 60);
  if (minutes < 60) return `大约还要等 ${minutes} 分钟`;
  return `大约还要等 ${Math.round(minutes / 6) / 10} 小时`;
}

const secondsPerHour = 3600;
const hoursPerDay = 24;

export function retentionText(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return "到期";
  const hours = Math.max(1, Math.round(seconds / secondsPerHour));
  if (hours >= 2 * hoursPerDay && hours % hoursPerDay === 0) return `${hours / hoursPerDay} 天后`;
  return `${hours} 小时后`;
}
