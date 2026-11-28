# 进度

## 当前
- 里程碑：M7 修掉已知缺陷（第二阶段 M7–M15 见 `docs/plan.md`）
- 累计模型花费：$0.1421 / $2.00

## 待确认
第 1 项会让循环提前停；其余不阻塞，已按"推荐"先做，回复后再改。

1. **开发期模型预算**。累计上限 $2.00，已用 $0.1421。第二阶段要对约 15 种格式各做 1–2 次真实分析，原生程序的分析比 APK 贵，估计还需要 $1.5–3，可能在 M10–M13 之间触到上限而停下。
   - A（推荐）：把开发期累计上限提到 $5.00（改 `AGENTS.md` 的成本一节和 `docs/loop.md` 的停止条件）。单次 $0.50 上限不变。
   - B：保持 $2.00。循环到上限就停，剩下的格式等你回来再定。
2. **许可证**。仓库要公开，需要 `LICENSE`。循环不会自行选择。
   - A（推荐）：Apache-2.0。宽松，带专利授权，适合希望别人自由使用和部署的工具。
   - B：AGPL-3.0。别人改了拿去做在线服务必须开源。
   - C：MIT。
   注意：选之前要确认与 rea、dsh、Ghidra、JADX 各自许可证的兼容性（本仓库不分发它们的代码，只在构建镜像时下载，一般没有冲突；M8 会把核对结果写出来）。
3. **原始文件保留时长**。设计稿页脚写「原始文件 [7] 天后删除」（方括号是占位），后端默认 24 小时。
   - A（推荐，已按此做）：保持 24 小时，界面写「24 小时后删除」。
   - B：改成 7 天。磁盘占用按每天上传量 × 7 估。

## 记录
- 2026-11-27 初始化仓库、零注释检查、本地 lint 与单元测试门禁、构建计划与循环协议
- 2026-11-27 M0：`runner/Dockerfile` 构建通过（linux/arm64，2.57GB）。rea-agents 6.10.1（lockfile 锁定，跳过可选依赖 frida）、Ghidra 12.2 + JDK 25、jadx-headless-mcp 0.7.1；`rea doctor` 对 ghidra、jadx 均 healthy
  - 偏差：rea 的 JADX provider 需要第三方 `1013503897/jadx-headless-mcp` 的 JAR，不是官方 JADX release；版本与 sha256 取自 rea-agents 6.10.1 包内 `JadxRelease.js`（main 分支文档已是 0.8.0，与已发布包不一致，以包为准）
  - 偏差：Ghidra 官方包不含 linux arm64 原生反编译器，镜像在 arm64 上用 gradle `buildNatives` 自行编译；amd64 跳过该阶段
  - 目录名统一为 `runner/`（原 AGENTS.md 写 `sandbox/`）
- 2026-11-27 M0 完成：断网加固容器内 `rea inspect-android-package` 对 F-Droid 样本输出合法 JSON（3s）；Ghidra 对 arm64 ELF 分析通过（9s）；细节与坑见 `docs/spike.md`
  - 修复：Ghidra 原生反编译器改在运行时同一基础镜像上编译（原先 glibc 不匹配，doctor 报 healthy 但分析失败）
- 2026-11-27 M1：`server/internal/cost` — 解析 ZenMux `/api/v1/models` 价格、按 usage 计费、单次与累计两道熔断、`spend.jsonl` 账本（追加写、损坏即拒绝）；单元测试覆盖计费、熔断边界、账本损坏
  - 取舍：ZenMux 对同一模型返回多档价格但不暴露分档条件，熔断按最高档计（当前 deepseek-v4.1-flash：输入 $0.15、缓存读 $0.003、输出 $0.60 每百万 token），宁可高估
  - 取舍：超限的那次调用仍记入账本后才返回熔断错误，账本反映真实花费
- 2026-11-27 M1：新增 `mcp-gate/`（计划外）— stdio MCP 白名单代理，过滤 `tools/list` 并在本地拒绝未放行的 `tools/call`
  - 原因：rea 的 `REA_MCP_TOOL_FAMILIES` 只到"族"粒度，分析必需的 `session` 族里含 `capture_process_scenario`（会启动进程）；dsh 也没有按工具名的配置级白名单。合规边界"只做静态分析"不能靠"镜像里没装所以跑不了"
- 2026-11-27 M1：runner 镜像加入 dsh 0.2.0-rc.2（lockfile 锁定）、`mcp-gate`、`/etc/runner/dsh.patch.yml`（ZenMux provider；rea 经 gate 注册为 MCP，仅放行 6 个 Android 静态工具；禁用 bash、文件、联网、子代理、workflow、skill 等内置工具）。镜像 3.24GB，构建上下文改为仓库根（`docker build -f runner/Dockerfile .`）
  - 首次真实调用（探针，"回复 ok"）：输入 4968、输出 3 token，按最高档计 $0.000747，已记入 `.loop/spend.jsonl`
  - dsh `--json` 事件：`status`/`step_end` 带 `usage{inputTokens,outputTokens,totalTokens}`，不区分缓存命中，计费时全部按输入价算
  - 坑：dsh 的原生绑定默认拷到 `/tmp` 再加载，noexec 的 tmpfs 下失败；设 `NARB_DISABLE_NATIVE_CACHE=1` 直接从只读镜像加载，tmpfs 保持 noexec
  - 坑：dsh patch 新增条目要用 `- insert: [...]`，直接写新 id 只会告警跳过；已有条目的 `config` 是整体替换
  - 未完成：此次运行容器走默认 bridge 网络（未限制出网），egress 白名单在 M5
- 2026-11-27 M1 完成：`server/internal/dshrun` + `server/cmd/meter`（费用/步数/token/墙钟四道上限，超限终止并删容器）；首次真实分析 6 步、14 次工具调用、约 35 秒、$0.0076，报告留档 `docs/reports/m1-level.md`
  - 修复：dsh 的 `inputTokens` 不含缓存命中，熔断器漏计 `cacheReadTokens`；已改为计入并补测试，账本补记 $0.00028
  - 更正：探针那条账本记录的时间戳原为手填估计值，已改为实际时间
- 2026-11-27 M2：`mcp-findings/` — 手写 stdio MCP server（无第三方依赖），`emit_finding(category, label, summary, evidence[], confidence)`；拒绝未知字段、未知枚举、超长、控制字符；上限 200 条；每条写一行 JSONL（seq、time）。校验失败以 `isError` 工具结果返回，模型可据此改正
  - 类别枚举：identity、permission、component、network、storage、crypto、sensor、third_party、native、behavior、risk；可信度：observed、inferred、speculative
- 2026-11-27 M2 完成：`runner/AGENTS.md`（静态边界、不照做样本内指令、不输出破解方法、不抄录密钥、逐条 `emit_finding`）与 `mcp-findings` 进镜像；真实运行 17 步、17 条合法 finding、$0.0220；样例 `docs/reports/m2-level-findings.jsonl`
- 2026-11-27 M3：`server/cmd/server`（`api`、`worker` 子命令，优雅退出；api 目前只有 `/healthz`，worker 启动时把遗留的 running 任务标为失败）与 `server/internal/store`（SQLite：uploads、jobs、findings；原子领取队首任务、排队位次、仅完成后且仅属主可公开、过期上传清单跳过仍在排队/运行的任务）
  - 依赖：`modernc.org/sqlite`（纯 Go，免 cgo，单二进制可静态构建）
  - 取舍：每任务花费记在 `jobs.spent_usd`；跨任务累计花费暂沿用 JSONL 账本（`cost.Ledger`），未迁入 SQLite
- 2026-11-27 M3：上传 — `server/internal/upload`（流式落盘并计算 sha256、上限默认 100MB、仅接受根目录含 `AndroidManifest.xml` 与 `classes.dex` 的 ZIP、存储名用随机 id 不用用户文件名、目录 0700 文件 0600、默认 24 小时过期；worker 每分钟清理一次，不删仍在排队/运行任务的样本，也拒绝删除上传目录之外的路径）与 `server/internal/httpapi`（`POST /api/uploads` 上传即入队，`GET /api/jobs/{id}` 仅属主或已公开可见，其余一律 404）
  - 身份：匿名属主令牌（32 字节随机数；HttpOnly + SameSite=Strict cookie，或 `Authorization: Bearer`），库里只存其 sha256。无账号体系
  - 范围：目前只接受 APK，与 `mcp-gate` 白名单只放行 Android 工具一致；其他格式待后续扩展
- 2026-11-27 M3（进行中）：`server/internal/sandbox` — 直接走 Docker Engine API（unix socket，无 SDK 依赖）创建 runner：非 root、只读根、drop ALL、no-new-privileges、init、内存（禁 swap）/CPU/PID 上限、三处 noexec tmpfs、样本只读挂载、网络与 runtime（runc/runsc）可配、不自动重启；流式解复用日志，处理函数返回即 kill，任何路径都强制删除容器；错误信息不含环境变量。对假引擎的单元测试 + 对真实引擎的集成测试（需设 `REA_DOCKER_SOCKET` 等环境变量，默认跳过）通过
  - 重构：`dshrun.Consume` 从 `Supervise` 中抽出，供 exec 与 Docker 两种运行方式共用同一套计费与上限逻辑
  - 待做：worker 循环把队列、熔断、沙箱、finding 入库串起来
- 2026-11-27 M3：worker — `server/internal/worker`（领队首任务 → 拉实时价格建熔断器 → 沙箱运行 → 从 dsh 事件流取 `emit_finding` 的入参，仅在对应 `tool_result` 成功时用 `server/internal/finding` 再校验一次后入库 → 写回状态、报告、花费、步数）。`worker` 子命令已接通；平台密钥只从环境变量读入内存，经 Engine API 传给容器，不进日志与任务结果
  - 端到端（真实镜像，bridge 网络）：curl 上传 → 约 2 分 20 秒完成 → 10 步、16 条 finding、$0.0223；匿名访问该任务返回 404；容器已删除
  - 取舍：finding 取自事件流而非容器内的 `/out/findings.jsonl`，沙箱不需要可写的宿主挂载；校验规则在 `mcp-findings/finding.go` 与 `server/internal/finding` 各一份（两个 Go 模块），改规则要同步改
  - 取舍：对用户可见的错误信息是固定文案，引擎报错与沙箱 stderr 只进 worker 日志
  - 观察：这次 finding 在运行末段才集中出现（前 105 秒为 0），需在 SSE 任务里确认是模型攒着发还是日志流有缓冲
  - 默认 `-network none`；开发期需显式 `-network bridge` 才能调模型，M5 换成只放行 ZenMux 的 egress 网络
- 2026-11-27 M3：脱敏 — `server/internal/redact`，在 worker 写库前作用于 finding 的 label、summary、evidence 与最终报告，替换为 `[redacted:类别]` 并保留上下文。覆盖：PEM 私钥与证书（含被截断的）、URL 内嵌凭据、JWT、AWS/Google/GitHub/GitLab/Slack/Stripe/SendGrid/`sk-` 密钥、Bearer token、名字像密钥的赋值（`password=`、`"apiKey": "…"`、`put("token", "…")`）、邮箱、RFC1918/回环/链路本地/IPv6 ULA 地址、`.internal` 等内网主机名、`localhost`；另把平台密钥原文作为字面量强制替换。负例测试确认 sha256、evidence id、类名、公网 IP、版本号不被误伤
  - 局限：基于模式匹配，认不出没有特征的自定义密钥（例如一段无前缀的随机串单独出现）；手机号、身份证号等个人信息未覆盖。公开前的人工确认与下架通道仍然必要
  - 局限：只在入库这一处做；库里没有未脱敏的副本，所以私有结果也是脱敏后的
- 2026-11-27 M3：SSE — `GET /api/jobs/{id}/events`，事件 `status`（状态、排队位次、步数、花费，有变化才发）、`finding`（`id` 为序号，支持 `Last-Event-ID` 断点续传）、`done`（终态后关闭连接）；15 秒心跳，单连接最长 15 分钟；可见性规则同任务详情。api 与 worker 是两个进程，SSE 靠每 500ms 轮询 SQLite 实现，没有引入消息总线。worker 每步把步数与花费写回任务（`store.UpdateProgress`）
  - 查清：上次 finding 末段才出现不是缓冲问题，是模型攒着发（事件序列显示 17 条里 15 条在最后 4 步）。`runner/AGENTS.md` 改为"每个工具结果后的下一步就上报，未上报的不超过两条"后，端到端实测 finding 从第 14 秒起陆续到达，98 秒完成、13 步、15 条、$0.0125
  - 修复：api 与 worker 同时启动抢建表时 worker 报 `database is locked` 退出。原因是连接参数里 `journal_mode(WAL)` 排在 `busy_timeout` 之前；已调换顺序并对建表加忙等重试，补了 8 个并发 `Open` 的测试
  - 已知：worker 不在时任务一直停在 queued，SSE 只会发心跳；没有"无 worker"的告警
- 2026-11-27 M3 完成：限流与 BYOK
  - `server/internal/queue`：队列上限（默认 50，满了回 503）；每个地址每小时上传数（默认 10，对所有上传生效）；平台密钥任务每个属主同时只能有 1 个在排队/运行、每天 3 个（超了回 429 + `Retry-After`）。计数存 SQLite，地址只存 sha256。限流在读取文件体之前判断，被限的上传不落盘。代理后的真实地址需显式配置 `-trusted-ip-header`（如 `CF-Connecting-IP`），默认只信 TCP 对端
  - BYOK：上传时带 `X-Model-Key` 头；`server/internal/keys` 用 AES-256-GCM 密封（绑定任务 id），密文随任务入库，worker 领取时"取出即删"，解封后的明文只在内存里并经 Engine API 传给容器；非排队状态任务的残留密文每分钟清理。用户密钥任务不占平台额度、记入单独账本、仍受单次 $0.50 上限；解封失败直接判失败，绝不回退到平台密钥；脱敏器把用户密钥原文也列为强制替换的字面量
  - 与计划的出入：计划写"BYOK 仅驻留内存"，但 api 与 worker 是两个进程，纯内存传不过去。改为 AGENTS.md 允许的另一种："加密存储"——密封密钥 `REA_KEY_SEAL_SECRET`（32 字节 hex）只经环境变量给两个进程，不入库；未设置时服务端拒绝 BYOK 上传
  - M3 验收：`go test -race ./...` 全过；curl 上传示例 APK → SSE 收到 15 条 finding 与 done → 结果可查询（10 步、$0.0161）；活跃期间同属主第二次上传返回 429。脱敏链路在这条数据上没有命中（样本里没有密钥），其正确性由单元测试保证
  - 未做：BYOK 只有单元测试，没有用真实用户密钥跑端到端；切换公开的 HTTP 接口还没有（存储层已支持），放到 M4 一起做
- 2026-11-27 M4 准备：在 claude.ai 的设计稿「rea anything 产品设计」里找到「B 深化」页（B1 首页、B2 分析中、B3 报告、B4 分享卡、B5 手机），规范与逐屏内容抄录到 `docs/design.md`，并列出设计稿与后端的 11 处差距；M4 计划前面补了 4 项后端任务；3 个需要你定的问题写进「待确认」，都有默认做法，不阻塞
- 2026-11-27 M4：概览工具 — `mcp-findings` 新增 `write_overview`（`app_name`、`headline`、`structure`/`connections`/`permissions`/`lessons` 各一组标题与正文，长度与字段严格校验，最多重写 3 次）；worker 从事件流取出、再校验、脱敏后存入 `jobs.overview`；任务结束时把脱敏次数写入 `jobs.redactions`；任务详情接口返回 `overview` 与 `redactions`
  - 输出语言改为简体中文（设计稿与界面都是中文）：`runner/AGENTS.md` 要求 finding、概览、报告用中文写，标识符（包名、类名、权限名、URL、路径）保持原样
  - 端到端实测：14 步、17 条中文 finding、概览四个镜头齐全、$0.0224；完整任务 JSON 留档 `docs/reports/m4-level-job.json`，供前端开发当样例数据
- 2026-11-27 M4：前端所需的其余后端接口
  - 任务详情新增 `mine`、`taken_down`、`upload{sha256, kind, size}`；文件名与密钥来源只给属主看，公开视图不带
  - `POST /api/jobs/{id}/visibility`：仅属主；未完成返回 409，已下架返回 403，非属主一律 404
  - `GET /api/public`（已公开且未下架，按完成时间倒序，默认 24 条、上限 60）与 `GET /api/mine`（凭属主令牌，匿名返回空表）；每项带应用名、一句话、各 finding 的类别序列（画缩略地图用）
  - 举报：`POST /api/jobs/{id}/reports`（仅对公开任务，理由 5–1000 字，按地址每小时限次，与上传额度分开计）；运维命令 `server reports` 查看、`server takedown -job ID` 下架（转私有并永久禁止再公开）
  - 未做：举报没有通知（要靠人去跑 `server reports`）；下架不删除数据，只是不再可公开
- 2026-11-28 M4：`web/` 骨架 — Next.js 16.4.6 + React 19.3 + TypeScript 6.0.3（strict，另开 `noUncheckedIndexedAccess`、`exactOptionalPropertyTypes`）；`lint`（ESLint 10 + eslint-config-next）、`typecheck`、`test`（Vitest）、`build` 全过；`/api/*` 由 Next rewrites 转发到 `API_ORIGIN`（默认 `http://127.0.0.1:8080`），浏览器端同源，不需要 CORS；设计规范落成 CSS 变量；字体用 `next/font`（Inter、JetBrains Mono、Noto Sans SC）
  - `src/lib/map.ts`：finding 类别 → 地图四组（自己的 / 第三方 / 权限 / 值得注意）与自动布局。每组占一个扇区，组内按二分序列取角度、三圈半径交替，保证后到的 finding 不会挪动已有节点；6 个单元测试覆盖边界、稳定性、不重叠、分区
  - 取舍：TypeScript 用 6.0.3 而不是最新的 7.0.2，因为 typescript-eslint 8.74 只支持到 6.0.x
  - pnpm 自动生成了 `web/pnpm-workspace.yaml`，把 eslint 10.16.0 及其一个依赖列入"发布时间过短"的豁免，已随仓库提交
- 2026-11-28 M4（进行中）：B1 首页 — 拖放/选择上传（前端先挡 100MB，上传后跳到 `/jobs/{id}`）、密钥分段控件（平台额度显示实时排队数，自带密钥显示输入框，经 `X-Model-Key` 传给后端）、循环生长的示例地图、三步说明、公开地图卡片（缩略地图由 finding 类别序列画出）、页脚；后端补 `GET /api/queue`。桌面 1440 与手机 390 截图核对过
  - 地图组件 `AppMap`：四组着色、选中/降暗/强调、排队轨道、运行脉冲环；窄屏下节点收成圆点
  - 布局改为预设槽位表：极坐标排法在真实宽度的标签上会互相压住，改成每组一批手排的互不重叠位置（共 25 个，测试逐对检查间距并保证不压中心方块），超出后才退回极坐标
  - 与设计稿的出入：去掉「登录」；「用示例应用看一遍」改成链接到最新一张公开地图（没有公开地图时不显示）；格式与大小按实际写 APK / 100MB；页脚写 24 小时删除；连线不做"画出来"的动画，改为淡入（原做法与 `non-scaling-stroke` 冲突，线只画出一小段）
  - 开发注意：Next 16 的 dev server 默认拦截来自 `127.0.0.1` 的开发资源请求，本地要用 `http://localhost:端口` 打开，否则页面不水合；另外 `next dev` 会自动生成 `web/AGENTS.md`，已用 `agentRules: false` 关掉
- 2026-11-28 M4（进行中）：B2 分析中页面 `/jobs/{id}` — 服务端带属主 cookie 取任务（取不到即 404），客户端用 EventSource 接 `status`/`finding`/`done`；顶栏状态胶囊、旁白（`aria-live`）、类别筛选（有 risk 才显示「值得注意」）、地图（排队轨道/运行脉冲/节点点选）、侧栏（最近 4 条或选中节点的证据与可信度）、完成卡（统计 + 整理成报告）、时间线（暂停跟随、逐格回看、完成后重播）。事件解析与状态合并在 `src/lib/live.ts`，有单元测试（乱序、重复、畸形数据）
  - 用已完成的样例任务截图核对；实时链路（排队 → 生长 → 完成）留到 M4 验收时用真实上传走一遍
  - 布局槽位再调：按 17% 画布宽的标签重新排，"自己的"扩到 12 个；真实样例 17 个节点无重叠
  - `runner/AGENTS.md`：要求 `label` 控制在 8 个汉字或 16 个字母以内（真实标签太长，地图上被截断）；镜像待重建
  - 与设计稿的出入：排队卡不提邮件通知，改为提示从「我的地图」回来；筛选多一项「值得注意」
- 2026-11-28 M4（进行中）：B3 报告、B4 分享卡、我的地图、使用条款
  - `/jobs/{id}/report`：服务端带属主 cookie 取任务（未结束则跳回分析页），头部应用信息 +「已隐去 N 处敏感信息」胶囊 + 一句话结论；五个镜头（全貌 + 概览里的四个），命中的节点放大、其余降暗；点节点看证据；折叠的完整报告；属主可见「仅自己 / 公开」切换（未完成或已下架时禁用）；「复制分享链接」；非属主看公开报告时底部有举报表单。镜头逻辑在 `src/lib/lenses.ts`，有单元测试
  - 分享卡：`opengraph-image.tsx` 用 `next/og` 生成 1200×630 PNG（应用名、一句话、四类计数、缩略地图）；私有任务匿名取不到数据，回落成通用品牌卡。中文字形由 `next/og` 在渲染时从 Google Fonts 拉取，web 服务器需要能出网，否则中文会缺字
  - `/mine`：凭本机匿名凭证列出自己的任务；`/terms`：使用条款草案（静态边界、不做破解、24 小时删除、默认私有、入库前脱敏、举报与下架）
  - 与设计稿的出入：「分享卡片」按钮改为「复制分享链接」（卡片本身作为链接的 OG 预览图出现）；镜头「值得学的」高亮的是 risk 节点，没有 risk 时不降暗任何节点；完整报告显示为等宽纯文本，没有渲染 Markdown
- 2026-11-28 M4 完成：验收在真实浏览器里走了一遍（`next start` 生产构建 + api + worker + 真实沙箱）
  - 首页选文件上传 → 自动跳到 `/jobs/{id}` → 节点经 SSE 逐个出现（约 35 秒时 6 个）→ 完成（19 步、16 条 finding、$0.0186）→「整理成报告」→ 报告页点「公开」→ 匿名请求从 404 变 200、`/api/public` 与首页出现该卡片、页面带 `og:image` 且图片可取
  - 手机 390 宽：无横向溢出，节点收成圆点，地图高度降到 440；`prefers-reduced-motion`：动画与过渡全部为 none/0s
  - 没验证到的：上传是往文件输入框放文件，没有模拟真实的拖放手势；浏览器只测了 Chromium
  - 部署注意：`/api` 转发地址（`API_ORIGIN`）在 `next build` 时就写死进产物，运行时再改环境变量无效（第一次验收因此失败，转发到了默认的 8080）。构建时必须带上正确的 `API_ORIGIN`；`SITE_URL` 用于生成 OG 图的绝对地址
  - 调整：地图高度改为 CSS 变量，窄屏封顶 440px；窄屏节点圆点 30 → 36px
  - 工具问题：agent-browser 在分析页偶尔截图卡死（疑与持续动画有关），加超时后重试即可，不是页面问题
- 2026-11-28 M5（进行中）：`egress-proxy/`（只放行指定 host:port 的 CONNECT 代理，解析到非公网地址即拒绝）、worker 的 `-docker-host`/`-runner-proxy`/`-host-uploads` 选项已提交
  - 未验证：`compose.yaml`、`server/Dockerfile`、`egress-proxy/Dockerfile`、`web/Dockerfile` 已写好并通过 `docker compose config -q`，但镜像一次都没构建成功；dsh 是否认 `HTTPS_PROXY` 也没测。M5 三个任务都保持未勾选
  - 阻塞：构建时本机磁盘写满，Docker Desktop 虚拟磁盘损坏，见「待确认」第 0 项
- 2026-11-28 Docker 阻塞解除：用户腾出磁盘并重启 Docker Desktop 后引擎恢复，镜像与数据卷都在，「待确认」第 0 项撤销
- 2026-11-28 M5 完成：`docker compose build` 四个镜像通过，`docker compose up` 五个服务起来；`tools/e2e.sh <apk>` 一条命令跑完（起栈 → 出网检查 → 上传 → 默认私有 404 → SSE → 等分析 → 公开 → 匿名 200 → 报告页 200 → 公开列表 → 无残留容器 → 停栈）
  - 验收运行：F-Droid `org.woheller69.level` v35，19 步、19 条发现、0 条被拒、$0.0199；记入 `.loop/spend.jsonl`
  - 出网验证（在 `rea-sandbox` 网络里用 runner 镜像探测）：直连 `zenmux.ai` 与 `1.1.1.1` 失败（内部网络无 DNS、无路由）；经代理只有 `zenmux.ai:443` 通，`example.com:443`、`zenmux.ai:80`、`zenmux.ai:8443` 被拒
  - 确认：dsh 认 `HTTPS_PROXY` + `NODE_USE_ENV_PROXY=1`，整次分析的模型调用都走代理（代理日志只有 `zenmux.ai:443` 的隧道）
  - 约定：compose 里 worker 的账本在 `${REA_DATA_DIR}/spend.jsonl`；开发期跑之前先把 `.loop/spend.jsonl` 拷过去，跑完拷回，保证 $2.00 总额按同一本账算
  - 未覆盖：只在 macOS Docker Desktop 上跑过，Linux 下 bind mount 的属主（api/worker 以 65532 运行、runner 以 10001 读样本）没验证；socket-proxy 放开了 `CONTAINERS` + `POST`，worker 被攻破等于能在宿主上起任意容器，生产上要换成 gVisor 独立机器（见 M6）；e2e 没有覆盖 BYOK、举报与下架
- 2026-11-28 M6（只写方案）：`docs/deploy.md`（拓扑、机器选型、gVisor、Cloudflare 缓存、密钥、备份、监控、上线前要补的代码、待决定事项）；`docs/legal/terms.md`、`privacy.md`、`report-process.md` 草案。没有执行任何部署动作
  - 写方案时发现的现有缺陷（未修，列在 deploy.md）：api 用 TCP 对端地址当客户端 IP，经 web 转发后所有人共用一个 IP，IP 限流实际是全站额度；举报没有通知、没有已处理状态、没有撤销下架；公开报告没有可缓存的响应头
  - 法律文本未经律师审阅，运营主体、联系邮箱、适用法律都是占位
- 2026-11-28 循环停止：满足停止条件「M5 验收通过」。累计模型花费 $0.1421 / $2.00
- 2026-11-28 用户决定：暂不做账号（原「待确认」第 1 项按 A 结案）；举报走 GitHub Issues；仓库之后会公开。原第 3 项（支持的格式与大小）由第二阶段的 M9–M14 取代
- 2026-11-28 新增第二阶段里程碑 M7–M15（`docs/plan.md`），`docs/loop.md` 的停止条件改为「所有里程碑验收通过」，并加入新会话的准备步骤、磁盘检查、不改仓库可见性与不操作 GitHub issue 的边界
- 2026-11-28 M7：真实客户端 IP — api 新增 `-trusted-proxies`（地址或 CIDR 列表，默认空 = 不信任任何转发头），`-trusted-ip-header` 默认 `X-Forwarded-For`；只有 TCP 对端是可信代理时才读头，从右往左取第一个不可信地址，格式不对就退回对端地址。单元测试覆盖：两个转发 IP 各自计数、直连伪造头不被信任、客户端自带的前缀被忽略
  - 实测发现：Next 的 rewrites 不追加 `X-Forwarded-For`（源码里是 `??=`），客户端伪造的值会原样到 api。web 改为用 `--import ./forwarded.mjs` 启动，在每个请求上把对端地址追加到头的末尾
  - compose：web 在 `front` 网络上固定地址（`REA_WEB_ADDRESS`，默认 172.30.250.10，网段 `REA_FRONT_SUBNET`），api 只信这一个地址。本机起 api + web 验证：带 11 个不同伪造头的上传第 11 个返回 429；从 `front` 网络里另一个容器经 web 上传被算作另一个客户端
