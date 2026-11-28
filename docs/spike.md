# M0 沙箱 spike

2026-11-27，本机 macOS arm64 + Docker 29.6.2（linux/arm64 容器）。未调用模型，花费 $0.00。

## 镜像

`runner/Dockerfile`，`docker build -t rea-runner runner`。未压缩 2.57GB。

| 组件 | 版本 | 来源与校验 |
| --- | --- | --- |
| 基础镜像 | `node:24-bookworm-slim`（Node 24.22.3） | 固定 digest |
| rea | rea-agents 6.10.1 | `runner/rea-package-lock.json` 锁定全部依赖的 integrity；`npm ci --omit=optional --ignore-scripts` |
| JDK | Temurin 25.0.5.1 | 从固定 digest 的 `eclipse-temurin:25-jdk-noble` 拷贝 |
| Ghidra | 12.2 | NSA 官方 release，`ADD --checksum` 校验 sha256 `2c2cd776…a7be67` |
| JADX | jadx-headless-mcp 0.7.1 | `1013503897/jadx-headless-mcp` release，sha256 `6e5eacf5…73ff75` |
| Gradle | 9（仅构建阶段） | 固定 digest 的 `gradle:9-jdk25` |

运行用户 uid 10001，入口 `rea`。

## 样本

| 项 | 值 |
| --- | --- |
| 应用 | Level（`org.woheller69.level`）3.5，versionCode 35，GPL-3.0 |
| 来源 | F-Droid：`https://f-droid.org/repo/org.woheller69.level_35.apk` |
| sha256 | `fbe2fa19b05adc4d1335f7a2456c138b8483b643746c45dee6c6fb14ca7a6db8` |
| 大小 | 1,342,270 字节，1092 个类，无原生库 |

样本放在已忽略的 `samples/`，不入库。Ghidra 验证用的是镜像自带的 Debian coreutils `/bin/true`（arm64 ELF）。

## 验收命令

```
docker run --rm --network none --read-only \
  --tmpfs /tmp --tmpfs /home/runner:uid=10001,gid=10001 \
  --cap-drop ALL --security-opt no-new-privileges \
  --memory 4g --cpus 2 --pids-limit 512 \
  -v "$PWD/samples/fdroid-level:/in:ro" \
  rea-runner inspect-android-package /in/org.woheller69.level_35.apk --json
```

断网、只读根、无 capability、非 root 下输出合法 JSON，退出码 0。

## 命令与耗时

每条命令是一次性进程（冷启动 JVM），墙钟时间含容器启动。

| 命令 | provider | 耗时 | 输出 |
| --- | --- | --- | --- |
| `inspect-android-package APK` | jadx | 3s | 12KB：包名、版本、SDK、权限、完整 manifest、组件、类与资源计数 |
| `search-android-classes APK QUERY` | jadx | 3s | 5KB：匹配的类名 |
| `inspect-android-class APK CLASS` | jadx | 3s | 17KB：方法、字段、内部类 |
| `inspect-android-method APK CLASS METHOD` | jadx | 3s | 15KB：反编译的 Java，失败时回退 smali |
| `trace-android-references APK CLASS` | jadx | 3s | 12KB：静态入向引用 |
| `inspect-apk-signature APK` | 内置 | <1s | 6KB：签名方案、签名者、摘要 |
| `inspect-artifact APK` | 内置 | 2s | 533KB：归档成员清单、观察、后续探针建议 |
| `analyze ELF --provider ghidra` | ghidra | 9s | 9KB：二进制概览 |
| `doctor --provider ghidra\|jadx --json` | — | 1s | 就绪检查 |

rea 6.10.1 共 206 个 CLI 命令，`rea --help` 列出全部，`rea <cmd> --schema` 给出参数 schema。

## 输出结构

所有分析命令返回同一种 Evidence 信封（`evidence_format: 2`）：

- `evidence_id`：内容寻址 ID
- `subject`：目标身份（sha256、格式、架构）
- `provider`、`operation`、`parameters`
- `normalized_result`：按操作而定的结构化结果，后端与前端应消费这一层
- `raw_result`：provider 原始输出
- `confidence`（如 `observed`）、`authority`（如 `shipped-artifact`）
- `limitations`：该结论不能说明什么（例如"静态观察不代表运行时行为"）
- `evidence_links`、`locations`、`relationship_coverage`

失败时 stdout 仍是 JSON：`{error, code, category, message, retryable, remediation, details}`，退出码 1。

## 支持的格式（本镜像内可用）

- Android APK：manifest、类、方法反编译、引用、签名、JNI 绑定、Flutter 识别
- 原生二进制（ELF、PE、Mach-O 等）：经 Ghidra 反编译、调用与交叉引用；内置的头部、依赖、加固标志检查
- JavaScript / Electron 应用目录与 ASAR、.NET 程序集、PyInstaller、Deno、deb、nupkg、vsix 等：内置静态检查，无需外部引擎

未装、因此不可用：Apktool（资源解码）、WABT、YARA、Binwalk/Unblob、TShark、Rizin。按需再加。

## 坑

1. **JADX 不是官方 JADX**。rea 的 jadx provider 只接受 `jadx-headless-mcp` 这个第三方 JAR，并在包内固定版本与 sha256（`dist/android/JadxRelease.js`）。rea main 分支文档已写 0.8.0，但已发布的 6.10.1 只认 0.7.1；以安装的包为准，升级 rea 时同步核对。
2. **Ghidra 官方包没有 linux arm64 原生反编译器**，需用 release 自带的 `support/gradle` 跑 `gradle buildNatives`。amd64 生产机不需要这一步，Dockerfile 按 `TARGETARCH` 跳过。
3. **原生反编译器必须在与运行时相同的发行版上编译**。在 Ubuntu 26.04 上编译、拿到 Debian 12 上运行会因 glibc/libstdc++ 版本不符而启动失败。`rea doctor` 只检查 ELF 头，此时仍报 healthy，真正分析才失败（`Ghidra decompiler could not open the imported Program`）。所以就绪检查不能只看 doctor，要跑一次真实分析。
4. **`ADD` 远程文件默认权限 0600**，非 root 读不到 JAR，需 `--chmod=644`。
5. **rea 需要 procps 的 `ps`**，slim 镜像默认没有。
6. **只读根文件系统下需要两处可写 tmpfs**：`/tmp`（Ghidra 工程、bridge socket）与 `$HOME`（rea 状态与缓存）。
7. **断网无影响**：Ghidra 启动时 log4j 解析主机名失败只打日志，不影响结果。
8. **rea 含大量非静态命令**（`debug-with-gdb`、`capture-process`、`capture-browser-scenario`、adb 系列等）。镜像里没装 frida、gdb、浏览器，多数跑不起来，但 M1 把 rea 注册为 MCP 时必须用 `REA_MCP_TOOL_FAMILIES` 之类的白名单只暴露静态分析工具，不能依赖"没装所以跑不了"。
9. **`package.json` 会被质量门禁当成前端项目**，所以 rea 的依赖清单命名为 `rea-package.json`，构建时再拷成 `package.json`。
10. **Ghidra 默认堆 2G、JADX 默认堆 1G**（`REA_JADX_HEAP_MIB` 可调），容器内存上限至少 4G。
