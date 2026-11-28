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

## M6 上线准备（只产出方案，不执行）
- [x] 部署方案：生产沙箱机器选型、gVisor、域名与 Cloudflare 缓存、备份
- [x] 使用条款、隐私政策、举报流程草案

验收：方案写入 `docs/deploy.md`，等用户确认。
