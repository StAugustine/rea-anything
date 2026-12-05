# 构建计划

每个里程碑都有可用命令验证的验收标准。前一个里程碑验收通过才能开始下一个。任务粒度：一次 loop 迭代能完成并提交的一小步。

## M0 沙箱 spike（不调用模型）✅ 已完成
- [x] `runner/Dockerfile`：多阶段构建；Ghidra 从官方 release、JADX 从 rea 固定的 jadx-headless-mcp release 下载并校验 sha256；基础镜像固定 digest；非 root
- [x] 本地构建成功（arm64），记录镜像大小（2.57GB，压缩后约 829MB）
- [x] 在 runner 内用 `rea` CLI 分析一个开源 APK（来源：F-Droid，记录包名与 sha256），产出 JSON
- [x] `docs/spike.md`：rea 实际支持的格式、命令、输出结构、耗时、坑

验收：`docker run --rm --network none rea-runner <rea 命令>` 输出合法 JSON。

## M1 费用熔断 + 首次模型调用 ✅ 已完成
- [x] `server/internal/cost`：从 ZenMux `/api/v1/models` 拉取实时价格；按 usage 计费；单次 $0.50、累计 $2.00 两道上限
- [x] `.loop/spend.jsonl`：每次模型调用追加一条记录（时间、任务、token、费用）
- [x] runner 内接入 dsh（headless + `--json`），rea 以 MCP 注册，用 ZenMux patch（经 `mcp-gate` 白名单）
- [x] 单元测试覆盖计费与熔断逻辑
- [x] 一次真实分析，花费不超过 $0.50，结果写入 `docs/spike.md`（$0.0076）

验收：熔断测试通过；真实运行的花费记录在 `.loop/spend.jsonl`，累计不超过 $2.00。

## M2 发现流 ✅ 已完成
- [x] `mcp-findings/`：Go MCP server，`emit_finding` 工具（节点类别、标签、证据、可信度），输出 JSONL
- [x] runner 的 `AGENTS.md`：分析流程与输出约定，要求每个发现都调用 `emit_finding`
- [x] 单元测试：schema 校验、非法输入拒绝

验收：一次真实运行产出 ≥5 条合法 finding。

## M3 后端 ✅ 已完成
- [x] `server/`：单二进制，`api` 与 `worker` 子命令；SQLite（任务、结果、花费）
- [x] 上传：大小与类型校验、sha256、私有存储、过期删除
- [x] worker：通过 Docker Engine API 创建 runner，加固参数齐全（见 AGENTS.md），超时与费用熔断即杀
- [x] 结果脱敏：入库前扫描密钥/token/私钥/内网地址，单元测试覆盖
- [x] SSE：实时推送 finding 与状态（排队位次、进度、完成）
- [x] 平台密钥排队、按用户/IP 限流；BYOK 密封暂存（AES-GCM，领取即删），明文仅驻留内存

验收：`go test -race ./...` 通过；curl 上传示例 APK → SSE 收到 finding → 结果可查询且已脱敏。

## M4 前端（B 方案）✅ 已完成
设计与差距见 `docs/design.md`。前四项是前端需要的后端补充。
- [x] 概览工具：`mcp-findings` 增加 `write_overview`（一句话结论 + 结构/连接/权限/值得学的 四个镜头的标题与正文），worker 校验、脱敏、入库；任务表记录脱敏次数
- [x] 任务详情补上传元数据（文件名、大小、类型、sha256、分析时间）；可见性切换接口；公开视图不含属主信息
- [x] 列表接口：公开地图（按完成时间倒序）、我的地图（凭属主令牌）
- [x] 举报接口与 `server takedown` 下架命令
- [x] `web/`：Next.js + TypeScript strict；`lint`、`typecheck`、`test` 脚本
- [x] 首页（B1）、分析中（B2，接 SSE）、报告（B3，镜头）、分享卡（B4，OG 图）
- [x] 手机宽度可用；`prefers-reduced-motion` 生效

验收：本地端到端走通：拖入 → 实时地图 → 报告 → 切换公开。

## M5 本地整体编排与加固 ✅
- [x] `compose.yaml`：web、api、worker、socket-proxy、egress-proxy（只放行 ZenMux）
- [x] runner 网络只能经 egress-proxy 出网，验证访问其他域名失败
- [x] 端到端测试脚本：一条命令跑完 M4 的流程

验收：`docker compose up` 后端到端脚本通过；runner 访问非白名单域名失败。

## M6 上线准备（只产出方案，不执行）✅ 方案已写，待用户确认
- [x] 部署方案：生产沙箱机器选型、gVisor、域名与 Cloudflare 缓存、备份
- [x] 使用条款、隐私政策、举报流程草案

验收：方案写入 `docs/deploy.md`，等用户确认。

---

# 第二阶段：补齐必要功能（M7–M15）

2026-11-28 用户确认的前提：
- **不做账号**。私有结果继续靠浏览器里的匿名令牌。
- **举报走 GitHub Issues**。本仓库之后会公开；站内举报表单换成跳转到 issue 模板。
- 全部里程碑要能由一个新的 agent 会话按 `docs/loop.md` 自主跑完，所以每条验收都是本机可执行的命令，不依赖人工操作。

通用规则（每个里程碑都适用）：
- 样本只用开源、可追溯的发布物。每个样本在 `samples.lock` 里记一行：用途、下载地址、sha256、许可证。`tools/fetch-samples.sh` 按它下载并校验到 gitignored 的 `samples/`。样本本身不进仓库。
- 省钱：能用 rea CLI 或录制的事件流验证的就不调模型。每种格式的真实模型验收最多跑 2 次，跑之前检查累计花费。
- 新格式的接入都走 M9 建好的同一条路：识别类型 → 选分析配置（工具白名单 + 分析约定 + 上限）→ 同一套 finding 校验与脱敏。不为单个格式开旁路。
- 合规边界不因格式变化而放松：只放行静态工具，不执行样本，不产出绕过授权的内容。

## M7 修掉已知缺陷（不调用模型）✅ 已完成
- [x] api 取真实客户端 IP：只信任来自可信代理网段的 `X-Forwarded-For` / `CF-Connecting-IP`，可信网段由参数给出，默认不信任任何转发头；compose 里配成 web 所在网络
- [x] 费用总额改成按自然日重置的额度（`-daily-limit`），保留累计账本；开发期的 $2.00 累计上限仍由 `.loop/spend.jsonl` 把关
- [x] 属主可以删除自己的任务：`DELETE /api/jobs/{id}` 删除结果、发现和未过期的原始文件；前端在报告页和「我的地图」加删除，带二次确认
- [x] 下架时记录样本 sha256；同一 sha256 的任务不能再公开；补 `server restore -job` 撤销下架
- [x] 公开报告响应带 `Cache-Control: public, s-maxage=300`，私有与属主视角的响应带 `private, no-store`
- [x] 脱敏补规则：中国大陆手机号、身份证号、常见云厂商密钥格式（阿里云、腾讯云、AWS、GitHub、Slack）；每条规则有正反例测试
- [x] `tools/e2e.sh` 增加删除、下架后不可再公开两段

验收：`tools/check.sh` 通过；`tools/e2e.sh <apk>` 通过；单元测试证明两个不同的转发 IP 各自计数、伪造转发头的直连请求不被信任。

## M8 举报走 GitHub Issues + 仓库公开前的准备（不调用模型）✅ 已完成
- [x] `.github/ISSUE_TEMPLATE/`：举报与下架模板（报告链接、理由、与应用的关系）、缺陷模板；`config.yml` 关闭空白 issue
- [x] 模板与文档里写明：**不要把泄露的密钥或个人信息贴进公开 issue**，只贴报告链接和位置；敏感举报走 GitHub 的私密漏洞报告（`SECURITY.md` 说明）
- [x] 报告页的「举报」改成跳转到预填好报告链接的 issue 模板；仓库地址由 `REPORT_URL` 配置，未配置时不显示举报入口并在启动日志里告警
- [x] 移除站内举报接口 `POST /api/jobs/{id}/reports`、`reports` 表的写入路径和 `server reports` 命令；保留 `server takedown` / `server restore`
- [x] `docs/legal/report-process.md`、`privacy.md`、`terms.md`、`docs/deploy.md` 同步改成 GitHub Issues 流程
- [x] 公开前审计：用 gitleaks（固定版本、校验 sha256）扫描全部 git 历史；确认历史里没有样本文件、`.env`、真实密钥；结果写入 `docs/progress.md`。发现问题就写进「待确认」，**不改写历史**
- [x] `README.md`：这是什么、合规边界、本地跑起来的最短步骤（构建 runner、`docker compose up`、`tools/e2e.sh`）、目录说明
- [x] `SECURITY.md`、`CONTRIBUTING.md`（零注释约定、质量门禁、样本规则）
- [x] 许可证（Apache-2.0，用户 2026-11-28 选定）：按「待确认」里用户的选择添加 `LICENSE`；没有答复就跳过这一项，不自行决定

验收：`tools/check.sh` 通过；`tools/e2e.sh` 里验证报告页的举报链接指向配置的仓库并带上报告地址；gitleaks 扫描全历史无命中。**把仓库设为公开由用户自己操作，循环不做。**

## M9 多格式的地基 ✅ 已完成
- [x] spike（不调模型）：用 `tools/fetch-samples.sh` 取 ELF、PE、Mach-O、Electron、jar 各一个开源样本，在现有镜像里跑 rea 的 `inspect-artifact` / `inspect` / `decompile` 等静态命令，把每种格式实际可用的工具、输出结构、耗时、内存写进 `docs/spike.md`
- [x] `samples.lock` + `tools/fetch-samples.sh`（下载、校验 sha256、失败即退出）
- [x] 上传按文件内容识别类型（魔数与结构，不看扩展名），`kind` 扩成枚举；不认识的类型在上传时拒绝并说明支持什么
- [x] 分析配置：每种 `kind` 一份（mcp-gate 白名单、rea 工具族、分析约定文件、步数/时长/内存上限），worker 按 `kind` 选择；runner 镜像里放多份约定
- [x] 安全解包工具 `unpack/`（Go，在沙箱内运行）：zip、tar、gzip；限制解出总大小、文件数、嵌套层数、单文件大小；拒绝路径穿越、绝对路径、符号链接逃逸；每条限制有测试
- [x] 解包后选主程序的规则（按类型与大小打分），选择结果作为一条 finding 写出来
- [x] finding 分类扩展到非 Android：导入的系统接口、签名与公证、自启动与持久化、安装脚本、打包器与加壳；`mcp-findings`、`server/internal/finding`、前端分组三处同步，测试保证三处一致
- [x] 识别加壳、强混淆、加密的包，在报告顶部如实提示「结果有限」及原因
- [x] `tools/e2e-formats.sh`：按 `samples.lock` 对每种已支持格式跑一遍端到端，可用 `--only <kind>` 单跑

验收：`tools/check.sh` 通过；`tools/e2e.sh <apk>` 仍通过（APK 走新的分派路径）；解包工具对一组恶意构造的压缩包（炸弹、穿越、符号链接）全部拒绝。

## M10 原生可执行文件：ELF、PE、Mach-O ✅ 已完成
- [x] ELF 分析配置：放开 Ghidra 的静态工具（函数列表、反编译、字符串、导入导出、交叉引用），写原生程序的分析约定
- [x] PE（exe、dll）：同上，补上导入表、资源、签名信息
- [x] Mach-O（含 universal 二进制，选一个架构分析并说明）
- [x] 大型二进制的 Ghidra 分析上限：按文件大小设时长与内存，超限时保留已有发现并说明
- [x] 前端：上传区与说明文字如实列出支持的格式；地图分组对原生程序可读

验收：`tools/e2e-formats.sh --only elf|pe|macho` 各自通过，每种不少于 5 条发现、有概览、单次花费不超过 $0.50；代理日志里只有模型 API 的连接。

## M11 压缩包与 Linux 安装包 ✅ 已完成（AAB、7z 评估后不接入）
- [x] zip、tar.gz、tar.xz：解包 → 选主程序 → 走对应格式的配置
- [x] deb、rpm：解出数据与控制信息；依赖声明与安装脚本作为发现
- [x] AppImage：解出内部文件系统
- [x] Android 拆分包 AAB、XAPK、APKS：取 base APK 走现有流程
- [x] 7z：评估引入解包器的方式（固定版本、校验来源）；做不到就在上传时明确拒绝

验收：`tools/e2e-formats.sh --only zip|deb|rpm|appimage|xapk` 各自通过；包里没有可分析的程序时任务以明确的错误结束，不消耗模型费用。

## M12 Electron、Java、.NET ✅ 已完成
- [x] Electron 与打包的 JS 应用：识别 asar，放开 rea 的静态 JS 分析工具，写分析约定
- [x] jar、war：复用 JADX
- [x] .NET 程序集：先 spike rea 对托管 PE 的静态能力；够用就接入，不够就只做识别并提示「暂不支持深入分析」，把结论写进 `docs/spike.md`

验收：`tools/e2e-formats.sh --only electron|jar` 通过；.NET 要么通过、要么上传后得到明确提示，二者之一并有记录。

## M13 IPA、macOS 与 Windows 安装包 ✅ 已完成
每一项先 spike 再决定做到哪一步；做不到的格式在上传时给出明确指引（「请上传解出来的可执行文件」），不留半成品。

- [x] IPA：解包取主 Mach-O、Info.plist、权限声明、内嵌框架；检测到加密的二进制时只分析元数据并说明
- [x] dmg、pkg：在 Linux 上评估可用的解包工具；能解就接入，不能就拒绝并给指引
- [x] msi、NSIS、Inno Setup：同上，逐个评估
- [x] 上传说明页列出每种格式的支持程度（完整、仅元数据、不支持）

验收：`tools/e2e-formats.sh --only ipa` 通过；dmg、pkg、msi、NSIS、Inno 每一种要么端到端通过，要么有测试证明上传时得到明确指引；支持程度表与实际行为一致（由测试对照）。

## M13b 真实应用回归与补测（2026-11-28 用户提出）✅ 已完成
到 M13 为止的样本几乎都是 1–5MB 的命令行小工具，每种格式一个。这一节用一个真实的、中等大小的跨平台应用把整条链路再走一遍，并补上各里程碑「没覆盖」里最容易在真实上传中碰到的几种。排在 M13 剩余任务之后、M14 之前。

样本：`wquguru/cicada` 的 `v1.10.1` 发布（Apache-2.0，发布页带 `checksums.txt`，GitHub 也给出每个文件的 sha256）。同一个应用的五种形态：

| 文件 | 大小 | 预期走的路 |
| --- | --- | --- |
| `Cicada-1.10.1-Android.apk` | 17MB | apk（比现有样本大 13 倍） |
| `Cicada-1.10.1-Linux.tar.gz` | 13MB | gzip → 选主程序 → elf 或别的 |
| `Cicada-1.10.1-macOS-AppleSilicon.zip` | 18MB | zip 里的 `.app` → macho（非 Electron 的 mac 应用包第一次测） |
| `Cicada-1.10.1-macOS-AppleSilicon.dmg` | 20MB | 上传时得到 dmg 的指引 |
| `Cicada-1.10.1-Windows-x64.exe` | 90MB | 已看过文件头：不是安装器，是 .NET 单文件发布的程序（10MB 的原生外壳，带 `.CLR_UEF` 节，后面挂着约 80MB 的托管程序包）。现在会被当成普通 PE 只分析外壳，正是下面「.NET Core 单文件」那一项 |

- [x] 把上面五个文件记进 `samples.lock`（哈希取自发布页的 `checksums.txt`，并与 GitHub 给出的摘要核对）。它们是「回归集」，不是每种格式的默认样本：给 `samples.lock` 加一种区分办法（例如用途列的前缀），让 `tools/e2e-formats.sh` 默认跳过它们、`--set real` 才跑，避免每次全量验收多花钱、多下 160MB
- [x] 不调模型的一遍：五个文件各自的类型识别、解包、选主程序、准备阶段在最终镜像里跑通（或得到明确的拒绝），把主程序的类型、大小、解出的文件数和耗时写进 `docs/progress.md`。先看这一步再决定哪些值得花钱跑
- [x] 压缩包里主要是源代码时如实拒绝（不调模型的那一遍发现的）：cicada 的 Linux 包是 Python 源码加两个几十 KB 的辅助库，现在会选中那个辅助库当「主程序」分析，报告讲的不是这个应用。选出的最好候选只是一个被降分的库、而包里有成批的脚本源文件时，在第一阶段以明确的提示结束（「这个包是源代码，不是编译后的程序」），不花模型费用；有测试
- [x] 逐个跑真实分析（apk、tar.gz、mac zip；exe 视上一步结论），每个最多 1 次，跑之前检查累计花费。逐条看发现，重点看：同一个应用在三个平台上的结论是否互相一致；大程序在现有时长与内存分档下跑不跑得完——跑不完就按实测校准 `server/internal/profile` 的分档，并把数据点记下来
- [x] 把「查过了没有」统一从 `risk`、`packer` 里挪出去：jar 与 .NET 的约定已经写了，apk、elf、pe、macho、asar 还没有。五份约定加同一句，再用一次已有样本的运行确认「值得注意」分组里不再出现「未加壳」「无危险调用」
- [x] 补测（都不调模型或各 1 次，按预算取舍，做不了的写明原因；fat jar 与 APKS 没做成，原因见 `docs/progress.md`）：
  - 带安装脚本的 deb 与 rpm 各一个（现有样本都没有脚本，「安装脚本」那条发现只有单元测试）
  - 可执行的 jar 与 Spring Boot 的 fat jar（`BOOT-INF/classes`）
  - APKS（现在只有类型识别）
  - ~~.NET Core 单文件发布的程序~~（已做，而且做到了能分析：新类型 `netbundle`，见 `docs/progress.md`）

验收：cicada 的五个文件每一个要么端到端通过、要么在上传时得到明确指引，结果汇成一张表写进 `docs/progress.md`；`tools/check.sh` 通过；默认的 `tools/e2e-formats.sh` 不因为回归集而多花钱。

## M14 大文件与排队 ✅ 已完成
- [x] 上传上限提到 500MB：api 流式落盘（不整体读进内存）、磁盘水位超过阈值时拒绝上传并返回明确提示（api 这一侧已就绪；默认值仍是 100MB，等下面两项做完再在 compose 里调高）
- [x] 上传绕开 Next：加一个边缘代理把 `/api/*` 直接转给 api（Next 的转发会把请求体整个缓冲在内存里，现在靠 128MB 的上限顶着），顺带由它追加真实对端地址，替换 `web/forwarded.mjs`
- [x] 沙箱的解包空间：现在解到容器内存盘（上限 1GB，算进容器内存，且压缩包要解两遍）；500MB 的包需要一块有大小上限的磁盘临时空间，`unpack` 的总量上限随之调整
- [x] 分片上传与断点续传（单片小于 100MB，适配 CDN 的单请求上限）
- [x] worker 并发数可配（`-concurrency`），每个任务仍是独立的一次性容器
- [x] 排队页显示前面还有几个、按近期任务耗时估的等待时间
- [x] 同一属主重复上传同一 sha256 时直接返回已有结果，可选择强制重跑
- [x] 失败任务一键重试（计入每日次数）

验收：`tools/check.sh` 通过；测试覆盖中断后续传、磁盘水位拒绝、并发为 2 时两个任务同时运行且互不可见；用一个 100MB 以上的开源样本跑通一次端到端。

## M15 结果使用与运营 ✅ 已完成
- [x] 结果导出：JSON 与 Markdown 下载（属主或公开报告）
- [x] 公开广场：搜索（应用名、包名、分类）与分页
- [x] 版本对比：同一属主的两个任务之间，按发现的类别与标签对比增删
- [x] `GET /metrics`（仅内网）：队列深度、最老任务等待时长、当日花费、磁盘占用、最老上传文件的年龄
- [x] `tools/backup.sh`：SQLite 在线备份并加密，配套恢复脚本；测试从备份恢复后 `tools/e2e.sh` 通过
- [x] 管理命令：`server jobs`（列出、按状态筛选）、`server stats`
- [x] 自带密钥在真实任务里跑一次（用平台密钥充当用户密钥），确认密钥不出现在日志、结果、错误信息里
- [x] 脱敏在真实数据上的回归：构造一个含假密钥的开源样本变体（自己构建，记录构建方法），确认入库结果里已被抹掉
- [x] `.github/workflows/checks.yml` 更新到与 `tools/check.sh` 一致（保持不启用，启用由用户决定）
- [x] `docs/deploy.md` 按第二阶段的变化更新

验收：`tools/check.sh` 通过；`tools/e2e.sh` 与 `tools/e2e-formats.sh` 全部通过；备份恢复演练通过。

## M16 设计 v2：验收地基（尽量不调模型） ✅ 已完成
设计说明见 `docs/design.md`，画板在 `docs/design/v2/`。M16–M23 的界面任务都以它们为准；「设计稿与现状的出入」一节优先于画板。
- [x] 夹具：把本地已有的完成任务（APK、asar、Mach-O）与 `docs/reports/m4-level-job.json` 整理成 `web/fixtures/` 下的任务 JSON；只含已脱敏的结果，过一遍 gitleaks
- [x] 夹具补齐：ELF、PE、.NET、jar、IPA、deb 各跑一次真实分析并导出任务 JSON（`tools/e2e-formats.sh --only <kind>`，拆栈之前导出）；这一项合计不超过 $0.20，超了就停在已有的几种并记录
- [x] 合成夹具：由真实夹具可复现地生成 5、40、60 条发现的变体与每一种结束状态，用来压布局和状态卡；生成方法写成脚本
- [x] 夹具服务：一个只读的假 api，按文件回放任务详情、公开列表、我的列表、排队、格式清单，以及一段按脚本推送的 SSE
- [x] `tools/shots.sh`：起夹具服务与 web，用固定版本的 Playwright（只装 Chromium）按「页面 × 夹具 × 1440 与 390」截图到被忽略的目录；不并入 `tools/check.sh`
- [x] 同一脚本里的断言：无横向滚动；地图标签两两不重叠、不压中心；Tab 能走到每个节点且有可读名称；正文对比度不低于 4.5:1；`prefers-reduced-motion` 下相隔一秒的两张截图相同
- [x] 给现有界面跑一遍，存一份基线，把现在就不满足的断言列进 `docs/progress.md`
- [x] `AGENTS.md` 目录结构与 `docs/loop.md` 补上新工具

验收：`tools/check.sh` 通过；`tools/shots.sh` 对现有界面跑完并产出截图与断言报告（断言允许失败，但要有清单）。

## M17 外壳：令牌、顶栏、页脚（不调模型） ✅ 已完成
- [x] 深色令牌进 `globals.css`，全站替换浅色；不保留浅色主题
- [x] 顶栏与导航；工作台页面的顶栏菜单里放条款与举报入口
- [x] 完整版页脚（首页、`/maps`、`/terms`、`/formats`）与报告版页脚；删除时间取自接口；举报指向 GitHub issue；没有对应页面的链接不放
- [x] `/mine`、`/compare`、`/terms`、`/formats` 换到新令牌，版式不重做

验收：`tools/check.sh` 通过；`tools/shots.sh` 里对比度与横向滚动两项在所有页面通过；页脚与 B10 对照无未说明的差异。

## M18 后端前置：代码位置与活动事件（不调模型） ✅ 已完成
- [x] 统计夹具里证据 `source` 的形状，按文件类型写出归一规则与样例表，记进 `docs/design.md`
- [x] `server/internal/finding`（或新包）实现归一：纯函数，表驱动测试覆盖每种类型与认不出的形状；结果只当数据用
- [x] worker 入库时给每条证据写上代码位置键，走同一套脱敏；任务详情与公开视图带出
- [x] 旧数据回填：一条运维命令或启动时迁移，二选一并说明理由
- [x] 活动事件：worker 从 dsh 事件流取当前工具调用，映射成固定短语的键；符号名只有通过严格标识符校验并脱敏后才带上；SSE 新增 `activity`，不入库
- [x] 测试：工具参数里放假密钥，确认它不出现在 SSE、日志、数据库里

验收：`tools/check.sh` 通过；夹具服务与真实 api 的任务详情形状一致（有测试核对）。

## M19 三种布局（不调模型） ✅ 已完成
- [x] 簇与三组的映射覆盖 16 个类别（`clusters.ts`）；`map.ts` 里旧的四组与槽位表在下面「地图组件」一项和 M20、M21 换用新布局时删掉
- [x] 证据图 C 的布局函数
- [x] 缩进树 B 的数据函数
- [x] 轨道图 A 的布局函数
- [x] 单元测试：5、20、40、60 条发现下标签不重叠、不压中心；追加发现时已有坐标不变；每种真实夹具都能排出来；内圈超过 12 处时并入「其他」
- [x] 地图组件：节点是按钮，选中发现点亮代码位置，选中代码位置列出发现；看到与推断的两种画法

验收：`tools/check.sh` 通过；`tools/shots.sh` 的重叠与键盘两项在所有夹具上通过。

## M20 分析中、排队中、状态卡（不调模型） ✅ 已完成
- [x] 从代码里列出真实的任务状态与结束原因表，对应到状态卡，写进 `docs/design.md`
- [x] 核对任务详情里有没有步数、用时、花费；核对删除排队任务是否连原始文件一起删；缺的补上或在界面上不显示
- [x] B6 排队中：流程条、轨道、主文案、右栏三张卡、取消并删除
- [x] B2 分析中：左栏筛选与图例、旁白、证据图与列表切换、检查器、单行进度栏
- [x] B7 状态卡，用在分析页右栏与 `/mine`
- [x] B5 手机：手风琴加缩进树、底部抽屉
- [x] 等待体验（`docs/design.md`「等待体验」）：api 按「类型 + 档位」从历史任务给耗时区间（样本不足用初值），任务详情与状态事件带出；排队估计改为按前面各任务的类型分配到通道
- [x] 分析页底栏的阶段条与剩余时间；「在建索引」面板与状态卡；「跑完提醒我」与标签页标题

验收：`tools/check.sh` 通过；每种状态夹具在两个宽度下截图，对照 B2、B5、B6、B7 无未说明的差异；用夹具的 SSE 脚本走一遍排队 → 生长 → 完成。

## M21 首页、报告、分享卡（不调模型） ✅ 已完成
- [x] B1 首页：首屏、产品窗口、数字条、特性卡、上传区（拖放、链接、续传、密钥切换）、公开地图
- [x] B3 报告：标题区、计数、镜头标签页加证据图、没覆盖到的、折叠的完整输出
- [x] 分享卡换成深色与轨道图；`/mine`、`/compare` 的缩略图换成轨道图

验收：`tools/check.sh` 通过；对照 B1、B3 无未说明的差异；分享卡在本地能渲染出 1200×630 的图。

## M22 按应用聚合：只做 APK 与 IPA（不调模型） ✅ 已完成
- [x] 身份从哪来：APK 的包名与签名证书、IPA 的 bundle id 与团队标识，各自能不能在准备阶段静态取到、能不能验证，写一段结论。**证书只是读出来而没有验证签名时，界面必须写「未验证」，不得据此把两个上传显示成同一个开发者**
- [x] 准备阶段把身份作为发现报出，worker 存成任务的应用键
- [x] 公开的应用列表与应用详情接口：只含已公开且未下架的任务；身份不一致的分开列
- [x] B9 广场：按应用 / 按每次分析切换、筛选与计数、按代码位置搜索
- [x] B8 应用页：平台标签按实际数据生成、版本列表、两个公开版本的对比

验收：`tools/check.sh` 通过；测试覆盖「包名相同但签名不同」不合并；对照 B8、B9 无未说明的差异。

## M23 设计 v2 总验收 ✅ 已完成
- [x] `tools/shots.sh` 全部断言通过，剩下的差异都记成有意出入
- [x] `tools/e2e.sh` 跑一次真实分析，确认实时链路在新界面上走通（约 $0.02）
- [x] 用一个不带上下文的子代理逐张对照画板与截图，差异清单附在 `docs/progress.md`
- [x] `README.md` 的截图与说明更新

验收：`tools/check.sh`、`tools/shots.sh`、`tools/e2e.sh` 全部通过。

## 用户少费一道手（2026-11-29 用户要求：「我想都支持」）

背景：上传 DMG 得到一长段话，要用户自己在 Mac 上打开、重新打包。用户的要求是「尽量少费心」，并对当时列出的全部项目说「都支持」。下面 M24–M32 就是那份清单。共同的规矩：

- 解包仍然只在沙箱里、只读、不执行；每一种容器都自己写只读实现（像 SquashFS、xar 那样），带总大小、单文件大小、条目数、路径深度、压缩层数的上限；不引入 7-Zip、innoextract、bundletool 这类外部程序（解包会跑到我们的检查之外）。确实要引入纯 Go 的解压库时，版本与校验和锁在 `unpack/go.sum`，并在 `AGENTS.md` 写明。
- 每一种都要有：来源清楚的开源样本（记入 `samples.lock`）、读真实样本的测试（`prep` 集合，不调模型）、构造的恶意输入测试（越界、环、超大计数、穿越路径）、一次不带上下文的安全评审。
- **预算**：上限 2026-11-29 提到 $3.00（用户），提高时累计 $1.6880。优先用不调模型的准备阶段测试来验证；每种格式最多一次真实分析（约 $0.02–0.05），做之前先看累计花费。到 $3.00 就停。
- 某一种评估后确实做不了（或只能做一部分），如实写进 `docs/progress.md`，保留指引，不硬做。
- **顺序**（2026-11-29 用户澄清：「我的意思是能不能我们直接支持，而不要客户去操作」）：先做各种格式的直接支持（M25–M30），提示文案与流程（M24）排在它们后面。编号不改，按本文件里出现的先后做。

## M25 DMG ✅ 已完成
- [x] UDIF 容器：读尾部的 koly 与分块表，解 raw、zero、zlib、bzip2 四种分块；lzfse、lzma 分块评估后决定自己写还是继续给指引
- [x] HFS+ 只读：卷头、目录 B 树、区段溢出、文件压缩（decmpfs，资源叉里的 zlib / lzvn 评估）、符号链接只记录不跟随
- [x] 取出 `.app` 后走已有的应用包流程（`Info.plist`、签名里的权限声明、主程序），接成分析配置与 api 的 `-accept`
- [x] APFS：评估只读实现的规模；能做就做，做不了就把提示改成「这个映像用的是 APFS，暂时读不了」，与 HFS+ 的情况分开说

验收：Cicada 的 DMG（`samples.lock` 已有）端到端通过；恶意输入测试与安全评审做完。

## M26 MSI ✅ 已完成
- [x] OLE 复合文档只读：扇区表、目录、流；MSI 的表名解码，读出 `File`、`Component`、`Directory`、`Media` 几张表
- [x] CAB 解包：MSZIP；LZX 评估后决定自己写还是只支持 MSZIP 并如实说明
- [x] 按表还原安装路径，挑主程序，接成分析配置

验收：`samples.lock` 里的 starship MSI 端到端通过，或有测试与记录说明它用的压缩方式做不了。

## M27 7z ✅ 已完成
- [x] 7z 容器：签名头、压缩的头、文件夹与编码器链；支持 Copy、LZMA、LZMA2、BCJ（x86）、Deflate、BZip2；带密码的与其它编码器拒绝并说明
- [x] 接到现有的压缩包两阶段流程里（解开后挑主程序）

验收：一个来源清楚的开源 7z 样本端到端通过。

## M28 NSIS ✅ 已完成（注册表与快捷方式没做，见 `docs/progress.md`，第 2 项不打勾）
- [x] 认出安装器外壳后面的数据块：首部、整体或分块压缩（zlib、bzip2、LZMA）、文件表；只取文件，不解释安装脚本里的指令
- [ ] 挑主程序，接成分析配置；安装脚本里读得出的注册表与快捷方式信息作为发现报出（只读出来，不执行）

验收：`samples.lock` 里的 Notepad++ 安装器端到端通过，或有记录说明哪一步做不了。

## M29 Inno Setup ✅ 已完成
- 支持范围（2026-11-29）：只读 7.1.1 的布局，其它版本认出后报不支持；见 `docs/progress.md`
- [x] 找到安装数据的位置与版本；解首部（LZMA / zlib）、文件位置表、数据块；先支持样本所用的版本，其它版本认出后给指引
- [x] 挑主程序，接成分析配置

验收：`samples.lock` 里的 Inno Setup 安装器端到端通过，或有记录说明支持到哪些版本。

## M30 AAB
- 结论（2026-11-29）：没有接入，保留指引；评估与原因见 `docs/progress.md`。两项都不打勾：评估只做到纸面，样本没找到
- [ ] 评估：不用 bundletool，能不能把 base 模块里的 dex 与清单交给现有的 Android 工具（清单是 protobuf，要自己读出包名、版本、权限；dex 原样可读）
- [ ] 找一个来源清楚的开源 AAB 样本；能做就接入，做不了保留指引并写明原因

验收：样本端到端通过，或有评估记录。

## M24 提示与流程（不调模型） ✅ 已完成
- [x] 拒绝提示收成两句：这是什么、该怎么办；支持的格式只留一个到 `/formats` 的链接。六种「认得出但不分析」的类型一起改
- [x] 同一个文件已经有一张公开地图时，上传后提示「直接打开」或「仍然重新分析」（按 sha256 查，只看已公开且未下架的；不泄露私有任务是否存在）
- [x] 给还在排队的任务补挂自己的密钥、给因额度或密钥而没开始的任务换密钥重试：接口（只对属主、只对平台额度的任务）、排队顺序与限流怎么算、界面上的入口（待确认 9 的方案 A，用户 2026-11-29 同意）

验收：`tools/check.sh`、`tools/shots.sh` 通过；三项各有测试；对照后无未说明的差异。

## M31 看得更深、少重跑
- 结论（2026-11-29）：两项都评估了，都没有做；原因与下一步见 `docs/progress.md`。两项不打勾
- [ ] 到上限提前收尾的任务「接着读」：评估能不能把已有的发现交给下一次运行，让它不从头开始；能做就做，并说明花费怎么算
- [ ] .NET 程序读方法体：评估镜像里现有工具能不能反编译托管代码而不执行；能做就把 .NET 从「仅元数据」提到完整分析

验收：两项各有结论；做了的有测试与一次真实分析。

## M32 总验收 ✅ 已完成
- [x] `/formats` 页、`README.md` 的格式表、`AGENTS.md` 与实际行为一致（由测试对照）
- [x] `tools/e2e-formats.sh` 对新增的每种格式跑通（看预算，跑不完的列出来）
- [x] 不带上下文的子代理通读新增的解包代码做一次安全评审，结论附在 `docs/progress.md`

验收：`tools/check.sh`、`tools/shots.sh`、`tools/e2e.sh` 全部通过。

## M33 自带密钥通道 ✅ 已完成（2026-11-29 用户要求：「自带密钥能否有一个专门通道，并行两个分析，自带密钥一个，系统密钥一个」）
- 规则：不插队，分通道。平台通道只领平台额度的任务，自带密钥通道优先领自带密钥的任务；平台通道空着且没有平台任务时也可以领自带密钥的任务（不花平台的钱），反过来不行——自带密钥通道永远不跑平台任务，平台的花费和并发上限不因此变多。同一个属主同时最多一个自带密钥任务在跑，后面的等，防止一个人占住通道。
- [x] store：按密钥来源领任务（`key_source` 已在 `jobs` 表里），领取仍是一条原子 `UPDATE … RETURNING`；属主已有运行中的自带密钥任务时跳过他的任务。带竞态检测的测试覆盖：两条通道同时领、不重复；自带密钥通道永远领不到平台任务；同一属主的第二个自带密钥任务在第一个结束前领不到
- [x] worker：`-concurrency` 仍是平台通道数，新增 `-byok-concurrency`（compose 里 `REA_BYOK_CONCURRENCY`，默认 1；0 表示不单开、自带密钥任务只能等平台通道空出）。每个任务仍是自己的一次性容器，各自的内存与 CPU 上限不变
- [x] 排队估计：`estimate` 按任务的密钥来源分到对应通道算；api 的 `-worker-lanes` 拆成两个；排队页与补挂密钥卡的文案从「排队顺序不变」改成「改走自带密钥通道」，并给出那条通道的等待时间
- [x] 资源：两个沙箱同时跑最高一档各 6GB，本机 Docker 虚拟机约 19.5GB 够用；`docs/deploy.md` 的机器规格表与「沙箱机器的内存按最高一档乘以并发数来留」改成按两条通道之和来算
- [x] 一次真实的并行运行：一个平台任务和一个自带密钥任务同时在跑（`tools/e2e-byok.sh` 那套做法，用平台密钥充当用户密钥），两个容器互不可见，账本分开记，事后把 `user-spend.jsonl` 并入 `.loop/spend.jsonl`

验收：`tools/check.sh`、`tools/shots.sh` 通过；并行运行有 worker 日志与两份账本记录（实际以脚本轮询接口看到两个任务同时处于 running 为准，见 `docs/progress.md`）。

## M34 中途失败要说清原因 ✅ 已完成（2026-11-29 用户问：「各种边界场景例如内存爆了等，用户能收到合适提示吗」）
- 现状：分析开始前的拒绝、上传错误、各种上限都有专门的提示；但分析中途的失败在 `server/internal/worker/worker.go` 里只落成两句（`the analysis sandbox failed` / `the analysis stopped because of an internal error`），界面只能说「这里没有记下具体原因」并给「再试一次」。内存不够时再试必然再失败，这个建议是错的
- 规矩：新的错误句子仍是英文常量，界面按常量配中文卡片（`web/src/lib/state-card.ts`）；不把 dsh 或 Docker 的原始输出给用户，只给分类；不知道原因的仍走现有的通用卡片
- [x] 内存不够：sandbox 在容器结束时从 Docker 读 `State.OOMKilled`（退出码 137 只作旁证，不单凭它判定），worker 记成 `the analysis ran out of memory`；卡片写「这个程序太大，分析时沙箱的内存不够」、「再试多半也一样」、建议只传主程序或换小一点的版本；不给「再试一次」。测试用假的 sandbox 覆盖；真实验证用一个小内存上限（例如 `-memory-bytes` 调到 512MB）跑一个已有样本，不调模型也能触发的话优先这样做
- [x] 密钥被拒、余额不足（待确认 8 的方案 A）：先用一个格式正确但无效的密钥真跑一次，看 dsh 的事件流与退出信息里到底是什么（不产生模型费用），据此认出鉴权与额度错误，记成 `the model key was rejected` / `the model key has no credit left`；卡片按平台额度与自带密钥分开写：自带密钥的给「换一个密钥重试」，平台密钥的写「平台这边出了问题，稍后再试」并在 worker 日志里大声记一笔
- [x] 模型服务连不上：出网代理或 dsh 报告连接失败、超时、5xx 时记成 `the model service could not be reached`；卡片写「模型服务暂时连不上，过几分钟再试」。验证可以把 `-runner-proxy` 指到一个不放行的地址
- [x] 回归：`tools/shots.sh` 给三张新卡各加一个夹具（`synth-oom`、`synth-key-rejected`、`synth-model-down`）；`docs/design.md` 的状态卡一节补上这三张
- 不在本里程碑：Docker 虚拟机整体内存不够、worker 自己被杀（现在标成 `worker restarted while the job was running`，保持通用卡片）

验收：`tools/check.sh`、`tools/shots.sh` 通过；内存不够与坏密钥两种各有一次真实（或不调模型的真实容器）运行，看到对应的卡片。

## M35 出网地址清单 ✅ 已完成（2026-11-29 用户问：「分析过程能分析出出口域名和 ip 吗，这个对于研究软件安全性很重要」；并决定「公开也不需要打码」）
- 规则：只做静态分析能给的——程序里写着的 URL、域名、IP 与端口，以及是否读到了发请求的代码；不解析域名、不由服务端按样本内容对外发任何请求。运行时拼出、服务端下发、加密的地址看不到，界面上写明
- [x] 脱敏：去掉四条内网地址规则（RFC 1918、回环、链路本地、ULA、`*.internal` 等、`localhost`），私有与公开结果都照原样保留地址；密钥、令牌、证书、个人信息与 URL 里的账号密码照旧。`AGENTS.md`、`README.md`、首页、条款、页脚同步改
- [x] 后端 `internal/endpoint`：从发现文字按形状抽地址、每主机合并一条（协议、端口、最高置信度、引用的发现），排除 Java 包名、文件名、版本号、示例域名；任务详情多一个 `endpoints`（读时算、不入库，旧任务也有）；`cmd/fixtureorigins` 给导出夹具补上，测试核对夹具与规则一致
- [x] 七种分析约定要求把地址写全（协议、主机、端口、路径），内网的也写；原生程序用 `search_strings` 搜一次 `://`
- [x] 报告页「它连向哪里」一节、复制清单、Markdown 与 JSON 导出
- [x] 一次真实分析看清单是否完整

验收：`tools/check.sh`、`tools/shots.sh` 通过；一次真实分析的 `endpoints` 列出样本里的服务地址。

## M36 上线 contabo 内测 ✅ 已完成（2026-11-30 用户要求：「新建一个 loop，把整个跑通，域名已经配置好了 rea.wqu.guru」）
- 决定（2026-11-30 用户）：入口用 Caddy 直连（不接 Cloudflare，`rea.wqu.guru` 灰云直接解析到 `77.216.153.16`），公开广场开放；开发预算提到 $5.00，生产关掉累计上限、每日 $2.00
- 机器：Contabo Cloud VPS 8 Core（8 vCPU / 24GB / 300GB SSD，x86_64，Ubuntu 24.04，德国），ssh 别名 `contabo`（用户 `ubuntu`，免密 sudo）。代码在 `~/rea-anything`，密钥在 `~/.config/rea/env`（0600），数据目录属主 65532
- [x] 机器加固：SSH 只认密钥、禁 root、`AllowUsers ubuntu`；ufw 默认拒绝入站；fail2ban；自动安全更新（不自动重启）
- [x] Docker 29 + gVisor（runsc，systrap，`--network=sandbox`），日志轮转，live-restore
- [x] runsc 下沙箱出网：gVisor 自带网络栈，到不了 Docker 内置 DNS（127.0.0.11），`egress-proxy` 解析不出来，第一次 `tools/e2e.sh` 以 `the model service could not be reached` 失败。改成给 `rea-sandbox` 固定网段、egress-proxy 固定地址（`REA_EGRESS_ADDRESS`，默认 172.30.251.10），worker 按地址传代理；e2e 的出网探针改用与沙箱相同的 runtime（原来固定用 runc，测不出这个问题）
- [x] runsc 下验收（e2e 与 e2e-byok 在机器上通过；格式改为对线上跑 `tools/e2e-live.sh`：APK、ELF、.NET、zip 通过，另有六个 APK 与三个原生程序的真实分析）：`tools/e2e.sh`、`tools/e2e-byok.sh` 通过；`tools/e2e-formats.sh` 按预算挑每个已接入格式一个样本（不够就先跑原生、压缩包、.NET 各一个），记下各自耗时与 macOS 上 runc 的对比；确认 Ghidra 原生反编译器、JADX、dsh 原生绑定能加载，`/scratch` 卷属主与写入正常，bind mount 的属主（65532 写 `/data`、10001 读样本）正常
- [x] 生产编排 `deploy/compose.prod.yaml`（叠在 `compose.yaml` 上）：Caddy 在 edge 前面，自动申请 `rea.wqu.guru` 的证书，开 80/443，请求体不缓冲、上限大于 32MB，SSE 不缓冲；`-trusted-proxies` 加上 Caddy 的固定地址；`REA_RUNNER_RUNTIME=runsc`、`REA_TOTAL_LIMIT_USD=0`、`REA_DAILY_LIMIT_USD=2.00`、`REA_SITE_URL=https://rea.wqu.guru`、`REA_REPORT_URL` 指向仓库；edge 不再发布到宿主端口；ufw 改为 80/443 对所有人开放，删掉 Cloudflare 那 22 条。注意 Docker 发布的端口不经过 ufw，除 80/443 外不得发布任何端口
- [x] 发布方式：没有镜像仓库，暂在服务器上按 commit 构建并打 tag（与 `docs/deploy.md`「只拉取不构建」的出入写进文档）；`tools/deploy.sh <commit>` 把仓库同步过去、构建、`up -d`，回滚是用上一个 commit 再跑一次；开机自启
- [x] 备份（异地存放 2026-11-30 用户答复不需要）：systemd timer 每小时跑 `tools/backup.sh`，本机保留最近 48 份；花费账本一起拷；`REA_BACKUP_KEY` 生成后只放在 timer 的环境文件里，并提醒用户另存一份；异地存放见「待确认」；在这台机器上做一次恢复演练
- [x] 监控（最小可用）：一个定时脚本读 `/metrics` 与磁盘水位，超阈值时写日志并发通知（通知方式见「待确认」）；`server stats` 可用
- [x] 机器初始化脚本化（2026-11-30 用户问「devops 脚本是否完善」）：现在 SSH 加固、ufw、fail2ban、Docker 与 runsc 的安装和 `daemon.json`、`/etc/rea/*.env` 都是手工在机器上做的，换一台机器无法照做。写成可重复运行的 `tools/provision.sh <ssh 目标>`：已经是目标状态的步骤跳过；改 SSH 之前先确认新的密钥登录可用；`ZENMUX_API_KEY` 从标准输入读，封存密钥与备份密钥不存在才生成、存在不覆盖。在 contabo 上再跑一遍，结果应当是「全部已是目标状态」
- [x] 生产恢复脚本：`tools/restore.sh` 只认开发的 compose。加 `deploy/restore.sh`（装成 `rea-restore <备份名>`）：先解到旁边的目录并做完整性检查，通过后才停服务、把现有库挪开、换上、再起服务；失败时放回原库。演练模式（`--drill`）只解到旁边、不停服务
- [x] 清理：每次发布都留下一套按 commit 打 tag 的镜像（runner 3.2GB，层大多共用）。发布时只保留与 `/srv/rea/releases` 里那 5 个版本对应的镜像，其余 `docker image rm`，再清掉悬空的镜像与构建缓存里超过 7 天的部分；不动别的项目的镜像（这台机器只跑本项目，但仍按名字前缀删）
- [x] runsc 下原生程序（ELF）失败（原因已查清并修复，部署后 jq 验收通过）：`jq-linux-amd64` 在 `open_binary` 后约 10 分钟被 SIGKILL（137），没有 OOM 记录；单独用 runc 跑同一份 Ghidra 分析 867 秒、峰值 1.36GB 正常结束。查清是谁杀的、修掉，再用 `tools/e2e-live.sh samples/elf/jq-linux-amd64` 验收
- [x] 公开时可以只保留证据出处（2026-11-30 用户同意；已上线，完整的 rea 输出一并收起）：发布时选「只保留出处，不公开证据原文」，匿名视图去掉每条证据的 `detail`，属主照常看全文；默认仍是全文
- [x] 第一批公开数据（2026-11-30 用户同意；九个都已公开）：六个开源 APK（NewPipe、KeePassDX、Termux、LocalSend、Bitwarden、Element X）按官方 GitHub release 链接私有分析；逐份过一遍脱敏与内容后，等「待确认」18 解决、条款等页面上线再公开。第二批（Syncthing、ripgrep、KeePassXC、Joplin 或 Mullvad）等 ELF 修好。闭源应用（如微信）不由循环上传，用户自行私有分析
- [x] 排队状态对所有人可见（2026-11-30 用户要求：「排队状态，是不是所有用户都能看到，如果不能的话需要实现一下并验证」）：`GET /api/queue` 原来只给排队总数；加上正在跑的个数、两条通道各自「现在上传要等多久」，只给汇总，不给任何单个任务的类型、大小、属主；首页上传区每 30 秒刷新一次
- [x] 出网清单的误报（2026-11-30 第一批真实 APK 里看到；包名这半已修，`ios.live` 那种文字片段没改，见 `docs/progress.md`）：Element X 的清单里有 `im.vector.app`（`<queries>` 里声明的旧版包名，`.app` 恰好是顶级域）与 `ios.live`（模型文字里的片段）。`server/internal/endpoint` 要认出包名语境（`package android:name=`、`<queries>`、「包名」、与 manifest 里的 `package` 相同的名字）与后面紧跟文字的点分词，不当作域名；用这份真实输出加测试
- [x] 公开广场开放前补齐（2026-11-30 用户：运营主体「先不做这么复杂」）：条款、隐私政策、举报流程页面（草案在 `docs/legal/`）；运营主体与联系邮箱见「待确认」，没有答复之前公开广场保持关闭、站点不允许收录
- [x] 文档：`docs/deploy.md` 改成实际做法（单机、Caddy 直连、runsc 的 DNS 问题与固定地址、构建与回滚、备份与监控）
- [x] 线上验收：经 `https://rea.wqu.guru` 走一遍上传 → 分析 → 公开 → 下架 → 删除（`tools/e2e.sh` 支持指向外部地址，或另写一个只走公网接口的脚本）；证书有效、HTTP 跳 HTTPS、`/metrics` 与 9090 从外网不可达、沙箱容器的 runtime 是 runsc

验收：`tools/check.sh` 通过；runsc 下 `tools/e2e.sh`、`tools/e2e-byok.sh` 通过；线上验收通过；备份 timer 产生过备份且恢复演练通过。

## M37 远程沙箱 ✅ 已完成（2026-11-30 用户要求：「用可选的内网的 macOS 作为 worker，提升解析效率」；并要求「全自主开始 loop」）
- 设计在 `docs/remote-executor.md`（已经过一次独立评审并按评审收窄成 v1：只远程跑分析阶段、失联一律判失败不放回队列、只派平台任务）。动手前读它；实现与它不一致时先改文档并在 `docs/progress.md` 写明理由
- 规矩，每条都要有测试钉住：executor 只往外连；主机只递 `RunRequest`、从不递密钥；executor 发出前擦掉自己的密钥；远程通道领不到自带密钥的任务；`encrypted` 等意图字段不丢；executor 交回的字节当不可信数据
- 范围（2026-11-30 用户扩大）：代码、本机验收，以及部署到 contabo 与这台 Mac 的联调与线上验收（用户：「你来负责全自主完成和 rea.wqu.guru 的部署、联调和验收」）。连接用 Tailscale（用户已配好）；Mac 用 Docker Desktop + runc；不配 pf。contabo 上只允许把网关端口发布到 Tailscale 地址 `100.97.183.100`；不改 sshd、不动 ufw、不加用户
- [x] worker 按通道选沙箱：`Worker` 的本地 `Sandbox` 之外可以有一个远程的，通道决定用哪个，inspect 永远本地。纯重构加测试，行为不变
- [x] store 与 worker：`LaneRemote`，领取只含 `key_source = 'platform'`；worker 加 `Remote Sandbox` 与 `-remote-lanes`（远程沙箱还没有实现时不接到命令行）；`-concurrency 0` 在有远程通道时真的是 0，两者都为 0 时拒绝启动；带 `-race` 的测试：远程通道永远领不到自带密钥的任务，与本地两条通道同时领不重复
- [x] 账本：`cost.Entry` 与 `Meter` 加 `executor`（`omitempty`），旧行照常读
- [x] profile：`profile.Digest()`（所有类型的命令、任务、白名单、上限的摘要）与「从意图还原分析配置」的函数（`kind`、`inside_archive`、`origin`、`encrypted` → `Profile`）；测试核对它与 worker 现在的组装方式（`archive.go` 里的 `InsideArchive` / `FromIOSApp` / `FromMacApp` / `WithEncryptedCode`）对每种组合得出同样的配置
- [x] runner 镜像标签 `rea.runner-digest`：构建参数写入（`ARG` 与 `LABEL` 放在最后，不让前面的层失效），值由 `tools/runner-digest.sh [commit]` 从 `runner/`、`mcp-gate/`、`mcp-findings/`、`unpack/` 的 git 树算出（不带参数时按工作区，含未提交改动）；`tools/deploy.sh` 写进 `release.env` 并传给构建；开发构建命令同步。worker 的 `-runner-digest` 挪到网关那一项（那时才有用处）。**本机还没有构建验证**：磁盘只剩 1.5GB，见待确认 20
- [x] 网关：`server/internal/executor` 的服务端（worker 加 `-runner-digest`，compose 传 `${REA_RUNNER_DIGEST:-}`，为空时拒绝所有 executor）：路由、令牌（短于 32 字节拒绝启动、常量时间比较）、`MaxBytesReader`、会话（hello 校验两个摘要与资源天花板、新 hello 作废旧会话、未知会话 409、60 秒无轮询作废）。测试覆盖每一种拒绝
- [x] 网关：运行状态机：一次性样本令牌（重放、过期）、`seq` 幂等与跳号、2 秒心跳与 30 秒失联、`cancel` 之后再收 10 秒直到 `exit`、输出上限
- [x] `RemoteSandbox`：只在有 executor 挂着 `next` 且 `free > 0` 时领任务并在同一回复交出；把批次接成 `io.Reader`；ctx 取消转成 `cancel`；失联返回 `ErrExecutorLost`。测试用进程内的假 executor 覆盖正常、熔断（取消后的 usage 仍入账）、失联，并核对平台密钥的字节不出现在任何发往 executor 的请求里
- [x] executor：`server executor` 子命令的主循环（hello、next、重新 hello、启动时只清带自己 `executor=` 标签的容器与样本目录）
- [x] executor：一次运行：取样本核对大小与 sha256、`-host-samples`、按意图还原配置起容器（容器名带 `run`）、批次里擦掉自己的密钥（跨批次边界）、15 秒交不出批次就杀容器删样本、本地 `-run-limit` / `-daily-limit` 熔断。测试覆盖密钥被切在两批之间的情况
- [x] 编排与文档：`deploy/compose.executor.yaml`（网络名与网段参数化，能与开发 compose 并存）；`compose.yaml` 的 worker 加网关开关（默认关）；测试断言 compose 文件里所有发布端口都带地址前缀；`AGENTS.md` 目录结构与技术栈加上 executor；`docs/deploy.md` 加一节远程沙箱（只写做法，不在任何机器上执行）
- [x] 本机验收（改为直接在线上做，见下一项与 `docs/progress.md`：用户要求全自主上线，同机验收能核对的全部在线上核对过了）：开发 compose 里 worker `-concurrency 0 -remote-lanes 1`，executor 用 `deploy/compose.executor.yaml` 在同一台机器上作为另一个 compose 项目，经宿主地址连网关。注意同机验收时 executor 用的就是平台密钥。跑 `samples.lock` 里最小的 APK（一次模型调用，预计 ≤ $0.10，账本按 `docs/loop.md` 拷进拷出）：任务完成、发现入库、账本那一行带 `executor`、executor 的容器名与标签对；再跑一次，分析中途 `docker compose stop` 掉 executor 进程，确认 30 秒内任务判「the analysis sandbox failed」、Mac 侧的 runner 容器在 15 秒内被杀、主机本地通道的容器不受影响

- [x] Mac 侧常驻：`deploy/compose.executor.yaml` 在这台 Mac 上起来（`restart: unless-stopped`），executor 直连 `http://100.97.183.100:端口`；令牌与平台密钥从 `~/.config/rea/executor.env` 读（0600，不进仓库）；安装脚本 `tools/executor-up.sh` 幂等；账本仍记在 contabo
- [x] contabo 侧：`compose.prod.yaml` 打开 worker 网关，发布在 `100.97.183.100:端口`，令牌放 `/etc/rea/secrets.env`；`-remote-lanes 1`；`REA_RUNNER_DIGEST` 随发布写入；`tools/deploy.sh` 发布。核对：从公网连这个端口不通，从 tailnet 能连；外网扫 contabo 仍只有 22/80/443
- [x] 线上验收（经 `https://rea.wqu.guru`，调模型，预计 ≤ $0.20，按 `docs/loop.md` 的远程账本规矩只把验收任务的行并回本地）：Mac 在线时上传一个小 APK，确认它在 Mac 上跑（Mac 上能看到 `rea-job-*` 容器，生产账本那一行带 `executor`），结果在网站上正常展示；停掉 Mac 的 executor 后再传一个，确认由 contabo 本地通道跑完；分析中途停掉 Mac 上的 Tailscale（或 executor 容器的网络），确认任务判失败、Mac 上的容器 15 秒内停下

验收：`tools/check.sh` 通过；本机验收与线上验收通过，记录写进 `docs/progress.md`。

## M38 看得懂的报告（2026-12-05 用户要求：「我们想看到产品功能细节」「抓住人性喜欢秘密、喜欢八卦的弱点，用户大多是弱技术群体」「有个 toggle 可以看到技术向，默认是当前设计的这种」；只改报告页与它的关联页面，主页不改）
- 设计稿：画布「rea 报告页：揭秘式重设计」的「报告页（桌面）」与「分享卡（手机）」。看得懂视图是新加的一层，技术向就是现在的报告页，不改
- 规矩（每条都要有测试钉住）：看得懂视图里每一条都必须引用至少一条发现，引不到的不显示；它的信度由所引发现里最弱的一条决定，由后端算，不由模型自报；所有文字和发现一样在入库前脱敏；旧任务没有这部分，页面照旧只显示技术向
- [ ] 概览加可选的 `story`：大白话结论、功能、没说的事、按顺序做的事、可能知道你的事；每条带 `cites`（所引发现的标签）。`mcp-findings` 与 `server/internal/finding` 同一套规则，测试核对两份一致
- [ ] worker：按标签把 `cites` 换成发现序号，引不到的条目丢掉；算出每条的信度；文字过脱敏
- [ ] 分析约定：各类型的 `AGENTS.md` 加「找出功能」一步与 `story` 的写法（不得比所引发现说得更重）；原生类型的调用次数上限放宽
- [ ] 出网地址带归属：按注册域后缀查一张人工维护的小表，api 详情的 `endpoints` 多一个 `owner`
- [ ] web：「看得懂 / 技术向」切换（有 `story` 才出现，默认看得懂，`?view=tech` 可直接打开技术向）；看得懂视图照设计稿
- [ ] 分享图与页面元信息：有 `story` 时用大白话结论
- [ ] 夹具与截图：合成一个带 `story` 的夹具，`tools/shots.sh` 加上两种视图，整体通过
- [ ] 真实验收：用 `samples.lock` 里的一个 Mach-O 样本跑一次（预计 ≤ $0.10），核对 `story` 有产出、引用对得上、措辞没有比发现更重，本机页面验收

验收：`tools/check.sh` 通过；`tools/shots.sh` 通过；真实验收记录写进 `docs/progress.md`。

## 不在自主范围内（需要用户）
- 购买机器、域名与 DNS（M36 只部署到 contabo 与 `rea.wqu.guru`，其他机器与 DNS 记录仍不碰）
- 把仓库设为公开、启用 CI、选择许可证
- 运营主体、联系邮箱、法律文本定稿
- 提高开发期模型预算（2026-11-30 已提到 $5.00）
