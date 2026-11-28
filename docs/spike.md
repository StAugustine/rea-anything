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
