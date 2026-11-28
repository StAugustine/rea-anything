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

# M1 首次真实分析

2026-11-27，同一镜像加入 dsh 0.2.0-rc.2、`mcp-gate` 与 `/etc/runner/dsh.patch.yml` 后（3.24GB）。

## 命令

```
go build -o /tmp/meter ./server/cmd/meter
/tmp/meter -task m1-first-analysis -max-steps 25 -timeout 8m -container rea-m1 -- \
  docker run --rm --init --name rea-m1 --read-only \
  --tmpfs /tmp --tmpfs /work:uid=10001,gid=10001 --tmpfs /home/runner:uid=10001,gid=10001 \
  --cap-drop ALL --security-opt no-new-privileges --memory 4g --cpus 2 --pids-limit 512 \
  -v "$PWD/samples/fdroid-level:/in:ro" -e ZENMUX_API_KEY \
  --entrypoint dsh rea-runner --profile headless --patch /etc/runner/dsh.patch.yml --json "<任务>"
```

`meter` 先拉 ZenMux 实时价格，再逐行读 dsh 事件，每个 `step_end` 入账并检查四道上限（费用、步数、token、墙钟），任何一道触发即终止并强制删除容器。

## 结果

| 项 | 值 |
| --- | --- |
| 状态 | completed |
| 模型步数 | 6 |
| 工具调用 | 14（package 1、search 1、class 5、method 7），全部成功 |
| 墙钟 | 约 35 秒（不含容器启动） |
| token | 输入 31,986（未命中缓存）+ 94,208（缓存读）+ 输出 4,217 |
| 费用 | $0.0076（按最高档价），上限 $0.50 |
| 输出 | 五段式报告，每条结论标注来源类/方法，见 `docs/reports/m1-level.md` |

单个工具结果 5–9KB（模型自行用了 `detail: "summary"`）。

## dsh 事件流

`--json` 每行一个事件：`session`、`status`（`turn_start`/`step_start`/`step_end`/`turn_end`）、`thinking`、`text`、`tool_call`（`callId`、`tool`、`input`）、`tool_result`（`callId`、`status`、`result`）、`final`。stderr 是 rea 的 pino 日志。API key 未出现在 stdout 或 stderr。

`step_end.usage` 为 `{inputTokens, outputTokens, totalTokens, cacheReadTokens?}`，其中 **`inputTokens` 不含缓存命中部分**，`totalTokens = inputTokens + outputTokens + cacheReadTokens`。

## 坑

1. **计费必须把 `cacheReadTokens` 加回去**。首版熔断器只读 `inputTokens`/`outputTokens`，这次运行漏计 94,208 个缓存 token（$0.00028）；已修复并在账本补记一条 `m1-first-analysis-cache-correction`。第一次调用没有缓存，字段缺失，所以探针没暴露这个问题。
2. **noexec tmpfs 与 dsh 原生绑定**：dsh 默认把 `.node` 拷到 `/tmp` 再加载；设 `NARB_DISABLE_NATIVE_CACHE=1`。
3. **dsh patch 新增条目用 `- insert: [...]`**；已有条目的 `config` 是整体替换而非深合并。
4. **容器需 `--init`**：dsh 作为 PID 1 时不响应 SIGTERM，熔断终止会拖到超时。
5. **出网尚未限制**：本次容器走默认 bridge 网络。M5 用 egress-proxy 收紧到只放行 ZenMux。
6. **rea MCP 子进程的环境是被清洗过的**：`JAVA_HOME`、`REA_JADX_MCP_JAR`、`PATH`、`HOME` 要在 patch 的 `env` 里显式传入；API key 不会传给 rea。

# M2 发现流

2026-11-27。镜像加入 `mcp-findings` 与 `/work/AGENTS.md`（分析流程与输出约定，dsh 从工作目录自动加载）。任务文本只剩一句 `Analyze the Android APK at /in/<file>.`，其余由 `AGENTS.md` 约束。

运行方式同 M1，另挂一个可写目录到 `/out`，`mcp-findings` 把通过校验的 finding 逐行写入 `/out/findings.jsonl`。

| 项 | 值 |
| --- | --- |
| 状态 | completed |
| 模型步数 | 17 |
| 工具调用 | 48：rea 31（2 次参数错误被 rea 拒绝，模型自行改正）、`emit_finding` 17（全部通过校验） |
| finding | 17 条：behavior 8，identity、permission、component、sensor、storage、network、third_party、native、risk 各 1；16 条 observed、1 条 inferred |
| token | 输入 76,450 + 缓存读 706,816 + 输出 14,081 |
| 费用 | $0.0220，上限 $0.50 |

样例留档：`docs/reports/m2-level-findings.jsonl`（模型输出，未经人工核对）。

观察：

- 模型按约定边分析边调用 `emit_finding`，没有攒到最后，适合驱动实时地图。
- 加了发现流后步数与上下文明显增长（6 步 → 17 步，总 token 约 3.6 万 → 约 80 万），但绝大部分是缓存读，费用只到 $0.022。token 上限要按"含缓存"来定，默认 300 万够用。
- `tool_call` 事件里已带 `emit_finding` 的完整入参，后端既可以读 `/out/findings.jsonl`，也可以直接从事件流取；以 `mcp-findings` 校验过的 JSONL 为准。

# M9 多格式 spike

2026-11-28，同一镜像（rea-agents 6.10.1、Ghidra 12.2、jadx-headless-mcp 0.7.1），本机 macOS arm64 上的 linux/arm64 容器。未调用模型，花费 $0.00。

样本按 `samples.lock` 下载。每条命令是一个独立容器：断网、只读根、去掉全部 capability、非 root、4GB 内存（禁 swap）、2 CPU、512 进程。耗时是含容器启动的墙钟时间，内存是 cgroup 的 `memory.peak`。

## 原生可执行文件：ELF、PE、Mach-O

内置检查不需要外部引擎，每条约 1 秒、150–240MB：

| 命令 | ELF | PE | Mach-O | 输出 |
| --- | --- | --- | --- | --- |
| `inspect-artifact` | ✓ | ✓ | ✓ | 6–7KB：格式、架构、观察 |
| `inspect-binary-hardening` | ✓ | ✓ | ✓ | 约 5KB：PIE、NX、canary、RELRO、签名等加固标志 |
| `inspect-byte-entropy` | ✓ | ✓ | ✓ | 12–30KB：整体与分块熵，可用来判断加壳 |
| `inspect-native-exports` | ✓ | ✓ | — | 约 2KB：导出表 |
| `inspect-native-initializers` | ✓ | — | ✓ | 3–4KB：初始化与终结函数 |
| `inspect-elf-dependencies`、`inspect-elf-notes` | ✓ | | | 依赖库与符号版本；note 段（38KB） |
| `inspect-pe-imports`、`inspect-pe-resources`、`inspect-pe-certificates`、`inspect-pe-load-config` | | ✓ | | 导入表（27KB）、资源、Authenticode 证书表、TLS 回调与加载配置 |
| `trace-dylib-resolution` | | | ✓ | 5KB：dyld 加载路径解析 |
| `inspect-binary-layout` | ✗ | ✗ | ✗ | 需要 pwntools，镜像里没有，返回错误 |

Ghidra 的命令（`--provider ghidra`）三种格式都能用，但**每次 CLI 调用都从头做一遍自动分析**：

| 样本 | 大小 | 函数 / 字符串 | `analyze`、`search`、`decompile`、`function`、`procedure-references` 每次 | 内存峰值 |
| --- | --- | --- | --- | --- |
| ELF（x86-64，静态链接） | 2.3MB | 1670 / 2779 | 约 230–240 秒 | 1.5–1.6GB |
| PE（x86-64） | 1.0MB | 1248 / 1914 | 约 55–60 秒 | 1.4–1.5GB |
| Mach-O（arm64） | 0.8MB | 1701 / 2054 | 约 28–32 秒 | 1.3–1.4GB |

- `analyze` 返回概览（段、函数数、字符串数），`search` 按字符串或函数名查，`decompile <地址>` 返回伪代码，`function <地址>` 返回一个函数的完整分析（18KB），`procedure-references` 给出入向或出向引用。
- 函数要用 Ghidra 清单里实际存在的名字或地址来指：Mach-O 的入口在清单里没有 `_main` 这个名字，`decompile _main` 报「未知的函数」，换成 `search --kind procedures main` 查到的地址才行。
- `--snapshot` 不能省掉重新分析：同一个容器里带上快照文件连续调用，每次仍是 28–29 秒。
- 耗时与文件大小不成比例，静态链接的 ELF 比另外两个慢 4–8 倍。

## jar

- `inspect-artifact` 可用（1 秒，521KB）：把 jar 当 ZIP 列出成员并识别根 manifest。
- JADX 一族的命令（`inspect-android-package`、`search-android-classes`、`inspect-android-class`）与 `analyze` 对 jar 一律返回 `capability_unavailable`。rea 的 JADX provider 只接受 APK，**现有镜像里没有办法反编译 jar 里的类**。
- **M12 更正**：这个结论只对「按原名交给 rea」成立。rea 按扩展名决定用不用 JADX；同一个 jar 换成以 `.apk` 结尾的名字后，`search-android-classes`、`inspect-android-class`、`inspect-android-method`、`trace-android-references` 都能用（commons-lang3：加载 246 个顶层类，每次调用 2–3 秒），war 里 `WEB-INF/classes` 下的类同样能读。`inspect-android-package` 会因为没有 `AndroidManifest.xml` 失败，`inspect-android-jni-bindings` 没有意义，这两个不放行。内嵌的库 jar（`WEB-INF/lib` 等）JADX 不会打开。

## Electron（zip 里的 `.app`，内含 `app.asar`）

- 对 zip 本身：`inspect-artifact` 可用（3 秒，320KB）；`analyze-javascript-application` 拒绝，它只接受目录或 `.asar`。
- `extract-artifact <zip> --output-root <不存在的目录>`：8 秒，解出 255MB。
- 对解出的 `app.asar`：默认的完整性策略会失败（`artifact_integrity_mismatch`：asar 声明的摘要与解包后的原生模块不符，打包工具签名时常见）；加 `--integrity-policy record-and-continue` 后成功。
- `analyze-javascript-application` 的完整输出有 **259MB**，必须用 `--detail summary --evidence_output <文件>`，再用 `inspect-analysis-view` 或 `inspect-evidence-bundle` 分页看。
- `inspect-desktop-application <解出的 .app 目录>`：1 秒，100KB，识别运行时。
- 解包加分析整段的内存峰值 1.9GB。

## 镜像里缺的

- 没有 `unzip`、`jq`、`file`；解包只能靠 rea 的 `extract-artifact` 或自己写的工具。
- 没有 pwntools（`inspect-binary-layout`）、Apktool、YARA、Binwalk、Rizin。

## 对后续里程碑的影响

1. **M10 原生程序的可行性取决于 MCP 会话能不能复用一次 Ghidra 分析。** CLI 每次调用都重做分析；如果 MCP 模式也是这样，一个 2MB 的静态 ELF 每次工具调用要 4 分钟，10 分钟的任务时限里只够两三次，做不出 5 条有依据的发现。M10 的第一件事是在 MCP 模式下实测同一个会话里的第二次调用耗时。不能复用的话，方案是：先用内置检查（导入、导出、加固、熵、依赖、证书、资源）出发现，Ghidra 只留给少数几次定向反编译，并按文件大小放宽时限。
2. **内置检查足够支撑不依赖 Ghidra 的发现**：导入的系统接口、签名、加固、依赖、初始化函数、熵（加壳提示）都是 1 秒级。
3. **jar（M12）在现有镜像里做不了类级别的分析**，与计划里「复用 JADX」的假设不符。要么给镜像加一个能读 jar 的反编译路径并核实它是纯静态的，要么只做成员清单与 manifest 级别的发现并如实提示。
4. **Electron（M12）可行**，但要先解包取出 `app.asar`，放宽完整性策略并把这一点作为发现写出来，输出必须走摘要与分页。
5. **内存**：Ghidra 约 1.6GB，Electron 约 1.9GB，现有 4GB 上限够用；压缩包解到 tmpfs 会占内存额度，255MB 的解包结果要算进去。

# M10 准备：MCP 会话里的 Ghidra

2026-11-28，同一镜像与样本。在断网的加固容器里直接用 JSON-RPC 驱动 `rea mcp`（不经过模型，花费 $0.00），一个会话里依次调用并计时。

| 调用 | Mach-O（0.8MB） | ELF（2.3MB，静态链接） | 返回大小 |
| --- | --- | --- | --- |
| `open_binary`（`provider_id: ghidra`） | 1.2 秒 | 1.0 秒 | 0.5KB |
| `binary_overview`（会话里第一个要用 Ghidra 的调用） | 27.7 秒 | 220.2 秒 | 15–19KB |
| `search_strings`（`detail: summary`） | 0.0 秒 | 0.0 秒 | 15KB |
| `search_procedures`（`detail: summary`） | 0.0 秒 | 0.0 秒 | 14KB |
| `list_procedures` | 0.2 秒 | 0.1 秒 | **750–790KB** |
| `inspect_binary_hardening`（内置，不经 Ghidra） | 0.0 秒 | 0.0 秒 | 9KB |
| 再次 `binary_overview` | 0.0 秒 | 0.0 秒 | 15–19KB |

内存峰值 1.4–1.6GB。

## 结论

1. **MCP 会话会复用分析结果。** 自动分析只在第一次需要 Ghidra 的调用时做一遍，之后的搜索、概览、反编译都是即时的。上一节担心的「每次调用都重做」只是 CLI 的行为，M10 可以按原计划用 Ghidra。
2. **第一次调用可能超过现有的工具超时。** dsh 里 rea 的 `toolCallTimeoutMs` 是 180 秒，而 2.3MB 的静态 ELF 第一次调用要 220 秒。原生程序的配置要把工具超时和任务时限都放宽，并按文件大小设上限。
3. **不能放行会返回整张清单的工具。** `list_procedures` 一次返回近 800KB（`list_strings`、`list_names` 同理），会把上下文和费用撑爆。原生程序的白名单用 `search_*`、`binary_overview`、`analyze_function`、`procedure_pseudo_code` 这类有界的工具，并要求 `detail: summary`。
4. **流程上要先 `open_binary`**，之后的 Ghidra 工具才有目标；内置的 `inspect_*` 工具各自带 `path` 参数，不依赖会话。
5. **`path` 参数是模型给的。** 这些工具能读容器里任意路径的文件头。容器里没有别人的数据，但环境变量里有模型密钥；现有的 Android 工具同样如此。M10 在 `mcp-gate` 里加一条：`path` 一类的参数必须落在 `/in/` 之下，否则在代理处拒绝。
6. rea 的 MCP 一共暴露 263 个工具，其中有会改动分析数据库的（`set_address_name`、`unset_bookmark`）、会启动桌面环境的（`start_build_computer`、`act_on_build_computer`）和会往磁盘写文件的（`extract_artifact`、`decompile_all`、`export_evidence_bundle`）。这些一律不进白名单。

# M12：.NET 程序集（托管 PE）

样本：Newtonsoft.Json 13.0.3 的 `net45` 程序集（712KB，500 个类型、4213 个方法）与 Paket 12.0.0 的 `paket.bootstrapper.exe`（79KB，58 个类型、371 个方法）。全部在断网、只读的容器里跑，没有调模型。

- rea 有 `managed` 工具族，都不加载、不执行目标：`inspect_managed_artifact`（运行时、目标框架、架构、入口点、强名称、引用的程序集、资源、特性）、`inspect_managed_members`（类型、字段、方法签名、成员引用、调用边、`ldstr` 字符串）、`inspect_managed_native_boundaries`（P/Invoke 声明）。每个 1–3 秒。
- **不能反编译成 C#**。方法体只给出指令锚点、操作码计数和它引用了谁；镜像里没有 ILSpy 一类的反编译器。能回答「它引用了什么、哪个方法调了什么、带着哪些字符串」，回答不了「这个方法里的判断是怎么写的」。
- 输出体积：对 Newtonsoft.Json，完整结果分别是 2.7MB、19MB（超过 MCP 单次 10MB 上限，返回 `resource_constraint`）、25KB。`detail: summary` 时前两个各 5–7KB，完整结果留在会话里，凭 `parent_evidence_id` 用 `inspect_analysis_view` 分页：`{kind: "managed", collection: references|resources|attributes}` 与 `{kind: "managed-members", collection: types|exported_types|fields|methods|member_refs|call_edges|field_accesses|user_strings|unresolved_definitions}`。
- 分页没有筛选和搜索，行也很啰嗦：类型约 450 字节一行、成员引用约 560 字节、方法约 2.8KB、字符串约 36 字节加内容。`limit` 没有上限，要 500 行成员引用会一次返回 282KB。
- `inspect_analysis_view` 在 `application` 工具族里，不在 `managed` 里；配置要同时开这两个族。
- 结论：够用，按「元数据级」接入。两条护栏放在 `mcp-gate`：强制 `detail: summary`，`limit` 不超过 64。报告里固定写一条 `incomplete`，说明方法体没有反编译。
