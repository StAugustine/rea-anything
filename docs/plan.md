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

## 不在自主范围内（需要用户）
- 购买机器、域名与 DNS、对外部署、在生产 Linux 上验证 gVisor
- 把仓库设为公开、启用 CI、选择许可证
- 运营主体、联系邮箱、法律文本定稿
- 提高开发期模型预算
