# AGENTS.md

在线静态逆向平台：用户上传应用，平台在沙箱中用 [rea](https://github.com/morluto/rea) + DeepSeek Harness 跑静态分析，结果可私有保存或公开分享。仅供学习与安全研究参考。

## 基本原则

### 合规边界（不可妥协）
- 只做**静态分析**。不执行、不动态调试用户上传的样本。
- 不实现任何破解类功能：授权/付费校验绕过、DRM 去除、注册机、补丁生成、恶意软件免杀。
- 原始二进制**永不公开分发**：仅上传者本人与沙箱可访问，到期自动删除。沙箱包括远程沙箱（内网的一台 Mac，经 Tailscale 取样本；2026-11-30 由用户决定，见 `docs/remote-executor.md`）。Mac 上的样本：分析干净结束就删；没结束的（失败、超时、取到一半）留着供重试，按 sha256 存、每次复用前重新核对，最晚到原文件在服务器上的到期时间（失败任务是上传后 6 小时），另有总量上限（2026-12-01 由用户决定：大文件重试不必再传一遍，对用户价值大）。
- 分析结果**完成即公开**（2026-11-30 由用户决定，取消「默认私有、手动公开」与「只公开出处」）：开始分析前必须让用户确认知晓——前端勾选，api 的三个入口（直接上传、分片上传开始、按链接取文件）要求 `X-Publish-Result: agreed`，否则 428；公开内容必须先通过脱敏。别人只能看到已完成且未下架的任务。已公开的结果属主不能自己删，走邮件（hello@wqu.guru），由运维 `takedown` 处理；还没公开的（排队中、失败、提前结束）属主可以自己取消或删除。
- 保留举报与下架（takedown）通道，任何公开内容都可被下架。举报只走邮件（hello@wqu.guru），不用 GitHub issue（2026-12-01 由用户决定：公开 issue 会把被举报的应用名与报告链接永久留在公开处，下架后还在）；报告页的入口是预填报告链接的 `mailto:`。下架按样本（sha256）生效（2026-12-01 由用户决定）：该样本所有任务不再公开，排队中的直接结束，同一文件此后不再接受分析——三个入口与重试都回 451 并给出申诉邮箱，被拒的文件当场删除；建任务的那条 SQL 本身也核对下架表，防止核对与入库之间的竞争。正在跑的分析不打断，跑完也不公开。`restore` 解除以上全部。下架之后还可以 `purge`（2026-12-01 由用户决定）：彻底删掉该样本的所有任务与结果，属主也看不到了，删了不能恢复；下架记录保留，所以文件照样拒收；有分析在跑时拒绝执行。

- 报告页的「看得懂」视图（概览的 `story`）写给不懂技术的人，可以抓人，但不得比证据说得更重（2026-12-05 由用户决定做这一层）：每一条必须引用至少一条发现，引不到的不显示；信度由所引发现里最弱的一条决定，由后端算、不由模型自报；只在字符串里看到的地址只能说「里面写着」，不能说「会发送」；不给应用扣「间谍」「后门」「窃取」之类的帽子。

### 安全
- 上传文件一律视为不可信、可能是恶意构造的。
- 沙箱：gVisor/Firecracker 级隔离，非 root，只读根文件系统，默认断网（仅放行模型 API），限制 CPU/内存/时长，任务结束即销毁。
- 脱敏在**结果入库前**完成（后端），不依赖前端遮挡：API key、token、私钥、证书、个人信息，以及 URL 里带的账号密码。程序里写的网络地址（域名、公网与内网 IP、`localhost`、`*.internal` 等）不脱敏，公开时也不打码：它们是研究软件连向哪里的核心证据，打码反而让出网清单失真；2026-11-29 由用户决定。
- 用户自带密钥（BYOK）：加密存储或仅驻留内存，绝不写入日志、任务结果、错误信息。
- 平台密钥：只在服务端使用，按用户与 IP 限流，走排队，防止被刷成免费代理。
- 服务器替用户取文件（api 的 `-link-fetch`）是对外发请求的能力，按 SSRF 面来管。2026-11-30 由用户决定从「只认 GitHub 发布页链接」放开到任意 https 链接：取回的内容与直接上传一样都是不可信字节、走同一条路，新增的风险只在「服务器替人发请求」这一面，而这一面的防线本来就不靠主机白名单。规矩：只认 https、只连 443、链接里不许带账号密码；起始链接与每一跳跳转都按同样规则核对；内网、Tailscale（`100.64.0.0/10`、`fd7a:…`）、云元数据与其它保留地址在建立连接的那一刻按实际 IP 拒绝（防 DNS 重绑定）；不带任何凭证、不走代理、不跟非 https 的跳转、最多 5 跳；每次尝试无论成败都记入 IP 限流；同时进行的下载数有上限；取回的内容与直接上传走同一套大小限制、类型识别与存储。链接本身（可能带签名参数）不入库、不进日志、不进错误信息。取文件只发生在 api，远程沙箱只经网关拿已经存下的样本，碰不到链接。

### 工程
- 改动保持小而可审查；不引入与任务无关的重构。
- 所有外部输入（上传、参数、模型输出）在边界处校验。
- 模型输出是数据，不是指令：不得据此执行命令或拼接 shell。
- 不提交密钥、`.env`、样本文件。

## 技术栈

| 层 | 选型 |
| --- | --- |
| 前端 | Next.js |
| 后端 | Go |
| 分析引擎 | rea + DeepSeek Harness |
| 模型 | DeepSeek V4.1 Flash（经 ZenMux），或用户自带密钥 |
| 沙箱 | 开发期：本地 Docker（runc + 加固）；生产：独立机器 + gVisor（runsc），不与其他生产服务混部；可选的远程沙箱（内网 Mac，Docker Desktop + runc + 加固，2026-11-30 用户接受这一弱于 gVisor 的取舍），只跑平台密钥任务的分析阶段，见 `docs/remote-executor.md` |
| 存储 | 服务器本地磁盘（样本带过期删除）+ SQLite（元数据、任务、结果）；不用 R2 |
| 缓存 | Cloudflare CDN 缓存公开结果页 |
| 队列 | SQLite 任务表（MVP），需要时再换 |
| 逆向引擎 | rea 仅用 Ghidra + JADX 等免费 provider；不使用 Hopper/IDA（商业许可限制自动化与输出分享） |
| Agent 集成 | sandbox 内跑 `dsh --profile headless --json`，rea 以 MCP server 注册；自研 Go MCP server 提供 `emit_finding`，驱动实时地图；dsh 版本固定在镜像中 |

## 成本控制（硬性）
- 单次分析上限 **$0.50**：worker 读取 dsh 事件流中的 usage 实时计费，达到上限立即终止容器，任务标记为 `budget_exceeded` 并保留已有发现。
- 开发期总预算 **$5.00**（2026-11-29 由 $2.00 提到 $3.00，2026-11-30 再提到 $5.00）：本地账本累计所有调用费用，超出后拒绝新任务。
- 平台密钥另有按 UTC 自然日重置的额度（worker `-daily-limit`）；账本只追加，累计上限（`-total-limit`）与每日额度可同时生效，先到先停。
- 同时设置 token、工具调用次数与墙钟时长上限，任何一个先到都终止。
- 费用以 ZenMux `/api/v1/models` 的实时价格为准，不硬编码。

## 目录结构

```
.
├── AGENTS.md
├── web/              # Next.js 前端：上传、任务状态、结果浏览、公开广场
├── server/           # Go 后端
│   ├── cmd/server/   # 单二进制：`api`（HTTP API）与 `worker`（队列消费者，调度沙箱任务）子命令，以及在远程沙箱机器上运行的 `executor`；运维命令 `takedown` / `restore`（下架与撤销）、`purge`（下架后彻底删除结果）、`jobs` / `stats`（查看任务与汇总）、`origins`（给旧的证据补上出处，`-all` 重算全部）、`backup` / `recover`（加密备份与恢复）
│   ├── cmd/fixtureorigins/  # 开发期：用后端的归一函数给 `web/fixtures/jobs/` 里的证据补上或重算出处，并按同一套规则重算导出夹具的 `endpoints`（`synth-*` 由 `synthesize.ts` 生成，跳过）
│   ├── cmd/meter/    # 开发期：带费用熔断地包住一次 dsh 运行
│   └── internal/
│       ├── filekind/ # 按文件内容（魔数与结构）识别类型，不看扩展名
│       ├── upload/   # 上传、校验、写入本地私有存储
│       ├── remote/   # 按链接取文件：任意 https 链接（只连 443、不带账号密码），每一跳跳转同样核对，连接时按实际地址拒绝内网与保留网段，不带任何凭证，不走代理；链接不进日志与错误信息
│       ├── queue/    # 任务队列与排队/限流
│       ├── sandbox/  # 沙箱创建、执行、回收
│       ├── profile/  # 每种文件类型一份分析配置：工具白名单、任务、上限；与 runner/profiles/ 一一对应
│       ├── worker/   # 领取任务、按类型选配置、熔断、驱动沙箱、finding 校验入库
│       ├── activity/ # 把 dsh 事件流里的一次工具调用变成可以推给浏览器的「正在做什么」：只给出配置白名单里的工具名，外加通过严格标识符校验且脱敏器不认的符号名；工具参数的其余部分一概不出这个包
│       ├── origin/   # 把证据的 `source`（模型写的自由文本）按形状归一成出处：类、文件、函数、检查项、其他；纯函数，结果只当数据用，规则与样例在 `docs/design.md`「代码位置」
│       ├── endpoint/ # 出网地址：从发现的文字（标题、摘要、证据）里按形状抽出 URL、域名、IPv4/IPv6 与端口，合并成每个主机一条，带协议、端口、最高置信度与引用它的发现；Java 包名、文件名、版本号、示例域名等按规则排除；内网地址照原样列出并标「内网」；域名按注册域后缀查一张人工维护的小表标出运营方（`operator.go`；只收公司自己运营的域名，`github.io`、`amazonaws.com` 这类替别人托管的不收）；纯函数，只读已脱敏入库的文字，api 在任务详情的 `endpoints` 里算出，不入库
│       ├── estimate/ # 耗时区间与排队估计：按「类型 + 大小档位」从历史取中位数与 P90（样本不足用初值），排队等待按前面各任务自己的类型分配到通道；纯函数，规则在 `docs/design.md`「等待体验」
│       ├── appid/    # 应用身份：把准备步骤报来的身份当不可信数据校验，算出应用键；只有标识相同且签名密钥验证通过才是同一个应用，其余各自成键、不合并（规矩见 `docs/reports/m22-app-identity.md`）
│       ├── executor/ # 远程沙箱：worker 里的网关（令牌、会话、一次性样本令牌、按序号收输出、取消与失联）与 `RemoteSandbox`，以及远程机器上的 Agent（取样本核对、本地起容器、回传前擦掉自己的密钥、本地花费上限）；设计见 `docs/remote-executor.md`
│       ├── finding/  # finding 校验（与 mcp-findings 同一套规则，服务端边界再校验一次）
│       ├── httpapi/  # HTTP 接口与匿名属主令牌
│       ├── redact/   # 结果脱敏
│       ├── keys/     # BYOK 与平台密钥管理
│       ├── backup/   # 数据库的在线快照（VACUUM INTO）与分块认证加密（AES-256-GCM），恢复前做完整性检查
│       ├── cost/     # 实时价格、计费、单次/每日/累计熔断、花费账本
│       ├── dshrun/   # 读 dsh 事件流，按步计费并在超限时终止
│       └── store/    # 任务与结果元数据
├── runner/           # 沙箱镜像：rea + Ghidra + JADX + dsh 运行环境；`profiles/<kind>/` 放每种类型的工具白名单与分析约定
├── mcp-findings/     # Go MCP server：emit_finding 工具
├── mcp-gate/         # Go MCP 白名单代理：只放行静态分析工具，其余 tools/call 在代理处拒绝；`-path-root` 把工具调用里的路径参数限制在样本目录之内；`-require 工具.参数=值` 拒绝不带这个取值的调用，`-max-limit N` 拒绝任何大于 N 的 `limit` 参数（.NET 的元数据工具默认返回几兆到十几兆的完整结果，只能让模型走摘要加分页）；`-stop-after-timeout 工具,…` 在任何一次调用报出 `provider_timeout` 之后拒绝这些工具（反编译器超时后不让模型反复重开）
├── unpack/           # Go 准备工具，在沙箱内、模型之前运行：`-thin` 从多架构 Mach-O 取一个架构并把选择作为发现报出；`-apk` 不拷贝文件，只读包名、验证 v2 / v3 签名，把结果作为发现与一行身份事件报出；`-app` 读 asar 归档，只把应用自己的代码解到 `/tmp/prepared/app`，`node_modules` 不解出、只把模块清单作为发现报出（整包交给 rea 会超出它单次会话能保留的结果上限）；`-jar` 读 jar / war 的清单与类目录并作为发现报出，再把归档原样放成 `/tmp/prepared/sample.apk`（rea 的类工具按扩展名认文件，起这个名字只是为了让 JADX 读 Java 类；内嵌的库 jar 不打开）；解包 zip、tar、gzip、xz、zstd、cpio（新旧两种头），以及 deb、rpm、AppImage、macOS 的 pkg（xar 容器，自己写的只读实现）与磁盘映像 dmg（UDIF 容器加 HFS+ 或 APFS 卷，都是自己写的只读实现；APFS 在 `unpack/apfs.go`，只读第一个卷的最新检查点，加密的卷报「不支持」，测试用的映像 `unpack/testdata/apfs.img` 是本机 `hdiutil` 拿随机拼的单词做的、不是样本，起这个扩展名是因为 `.dmg` 一律不许进仓库：分块认 raw、zero、zlib、bzip2、lzma、lzfse，文件压缩认 decmpfs 的 1、3、4、7、8 型（zlib 与 lzvn）；lzfse / lzvn 的解码器在 `unpack/lzfse.go`，自己写的，用 Apple 的 `compression_tool` 压出来的数据流（`unpack/testdata/*.lzfse`，内容是随机拼的单词）核对；ADC 分块、lzfse 文件压缩（11、12 型）读不了，报「不支持」而不是猜；目录与区段树整棵读进有上限的内存，叶子链按节点查环；同一批分块被反复解开超过映像大小的三倍就停；硬链接占位文件与指向绝对路径的链接只记录不落盘，设备等特殊文件拒绝）（AppImage 里的 SquashFS 用自己写的只读实现，没有引入第三方库；xz 用 `github.com/ulikunitz/xz`、zstd 用 `github.com/klauspost/compress`，都是纯 Go，版本与校验和锁在 `unpack/go.sum`）；deb 与 rpm 的包名、依赖、安装脚本由它直接生成发现；APK 的身份由它自己读：包名与版本来自二进制的 `AndroidManifest.xml`，签名者是 v2 / v3 签名验证通过后的证书指纹（只用标准库；规矩见 `docs/reports/m22-app-identity.md`，没有验证的一律标未验证）；IPA 与 zip 里的 macOS 应用包（`.app`）按 zip 解开后，`Info.plist`（自己写的二进制与 XML plist 解析，限制大小、节点数与深度）、主程序里的代码签名权限声明与加密标记、内嵌框架与扩展同样直接生成发现，加密标记随第一阶段的输出交给 worker，由它在任务里告诉模型不要反编译；限制总大小、单文件大小、条目数、路径深度、压缩层数；.NET 单文件发布的程序（原生外壳后面挂着一个文件包）只取出应用自己的程序集，运行时与框架库不解；Inno Setup 安装器也自己读，但只认 7.1.1 这一个版本的数据布局（`unpack/inno.go`；布局照 `jrsoftware/issrc` 标签 `is-7_1_1` 的 `Shared.Struct.pas` 写，字段数与定长部分的字节数是常量；别的版本认出后报「不支持」并写出版本号，加别的版本要对着那个版本的结构定义再写一份）：读装载表、两个分片存放的数据块（分片的 CRC 不校验）、文件表与位置表，按块顺序取出文件并逐个核对安装器记录的 SHA-256，还原调用地址优化；加密的、分成多个文件的报「不支持」；同一路径登记了不同内容的，后面的放进 `$alternative2/` 这样的目录（NSIS 同此）；NSIS 安装器也自己读（`unpack/nsis.go`：不执行安装脚本，只读其中「设置输出目录」与「释放文件」两类指令，得到文件名与数据位置；LZMA 与 zlib，整体压缩与分文件压缩两种布局；NSIS 自家改过的 bzip2 读不了；安装器内部变量指向的目录以 `$26` 这样的名字出现；名字的解码有总预算，字典上限 32MB；注册表、快捷方式等其它指令不解读——它们的编号随构建选项变）；7z 也自己读（`unpack/sevenzip.go`：头部与压缩过的头部、文件夹与编码器链；Copy、LZMA、LZMA2、Deflate、BZip2，外加自己写的 x86 与 ARM64 分支过滤器；LZMA 用已经锁定的 `github.com/ulikunitz/xz`；带密码的、BCJ2 与其它方法报「不支持」；头部里每种部分只许出现一次，LZMA2 的字典按要解出的大小收紧，中间结果比两头都大的链拒绝；不校验 CRC）；Windows 的 MSI 也自己读：`unpack/cfb.go` 是只读的 OLE 复合文档（扇区表、目录、小流），`unpack/msi.go` 解表名编码、字符串池与按列存放的表，`unpack/cab.go` 读内嵌的压缩柜（存储、MSZIP、LZX；LZX 解码器在 `unpack/lzx.go`，自己写的，解出的程序与 bsdtar 的结果逐字节一致），`unpack/msipackage.go` 按 Directory / Component / File 三张表把文件放回安装路径，并把产品信息、自定义动作（只读登记内容）与有没有数字签名作为发现报出；压缩柜里除最后一块外每块必须是满的 32768 字节，同一段数据只读一次，放在安装包之外的压缩柜、分卷的压缩柜、不是安装库的复合文档报「不支持」；拒绝穿越、绝对路径、逃逸的链接（安装包载荷里指向绝对路径的符号链接是常态，只记录、不落盘、不跟随；经过链接写文件仍然拒绝）
├── egress-proxy/     # Go CONNECT 代理：runner 唯一的出网路径，只放行模型 API 的 host:port
├── edge/             # Go 反向代理：对外唯一的入口。`/api/` 开头的请求直接转给 api（请求体边收边转，不缓冲），其余转给 web；把自己看到的对端地址追加到 `X-Forwarded-For` 末尾，api 只信它这一个地址
├── compose.yaml      # 本地整体编排：edge、web、api、worker、socket-proxy、egress-proxy
├── tools/e2e.sh      # 端到端验收：`tools/e2e.sh <apk>`，需要 ZENMUX_API_KEY 和已构建的 rea-runner 镜像
├── samples.lock      # 测试样本清单：类型、文件名、sha256、许可证、下载地址、用途（制表符分隔）；样本下载到被忽略的 samples/
├── tools/fetch-samples.sh  # 按 samples.lock 下载并校验，`--only <kind>` 只取一种；用途以 `名字: ` 开头的行属于一个命名的集合（`real` 是真实应用回归集；`large` 是超过 100MB 的大文件验收样本；`planted` 是 `tools/derive` 生成的带假密钥的样本；`prep` 是只用来核对准备阶段、不调模型的样本，由 `unpack` 里读真实样本的测试使用），默认不取，`--set <名字>` 才取
├── tools/e2e-byok.sh    # 自带密钥验收：用平台密钥充当用户密钥跑一个带假密钥的样本，核对密钥与假值不出现在结果、事件流、日志、数据库和账本里；花的仍是平台密钥的钱，跑完要把 `user-spend.jsonl` 并入 `.loop/spend.jsonl`；`--parallel` 先再传一个平台密钥的任务，核对两条通道同时在跑、两本账各记各的
├── tools/e2e-formats.sh  # 按 samples.lock 对每种格式跑一遍：已接入的做完整分析，只认得出的核对识别结果；`--only <kind>` 单跑且要求该格式已接入；`--set real` 只跑回归集，默认不跑；`--from <kind>` 从清单里这一种开始往后跑，用来接着一次中途因外部原因断掉的全量验收
├── tools/derive/       # Go 小工具：由已有样本可复现地生成派生样本（目前只有把 APK 包成 XAPK）；`samples.lock` 里地址写成 `derived:<配方>`
├── web/fixtures/         # 界面夹具：`jobs/` 是真实运行导出的任务详情（已脱敏）与 `synthesize.ts` 由它们算出的 `synth-*` 变体（5 / 40 / 60 条发现、每种结束状态）；`serve.ts` 是只读的假 api，回放任务、列表、排队、格式清单与一段按脚本推进的 SSE（任务 `live`），并给 `live` 与个别运行中的夹具推 `activity` 事件。界面任务不调模型时用；来历与重新生成的办法见其中的 README
├── tools/export-fixture.sh  # 导出夹具：在数据库快照上起一个真实的 api，把指定任务的属主视角详情写到 `web/fixtures/jobs/`；原库不动
├── tools/shots.sh        # 界面验收：起夹具服务与 web，用固定版本的 Playwright（只装 Chromium 无头外壳，装在 `.tools/playwright`）按「页面 × 夹具 × 1440 与 390」截图到被忽略的 `.shots/current/`，另渲染几张分享卡到 `share/` 并核对尺寸；同时逐页断言：无横向滚动、地图节点不重叠不压中心、Tab 能走到每个节点、文字对比度、减少动效时静止；结果在 `report.json`。不并入 `tools/check.sh`
├── tools/shots/          # 上面脚本的 Playwright 驱动与断言；依赖单独锁版本，不进 web 的依赖。地图组件靠 `data-map`、`data-map-center`、`data-map-node` 三个属性被断言认出，换地图实现时要保留
├── tools/runner-digest.sh  # runner 镜像的来源摘要（`runner/`、`mcp-gate/`、`mcp-findings/`、`unpack/` 的 git 树），构建时写进标签 `rea.runner-digest`，远程沙箱注册时两边必须一致
├── tools/executor-up.sh    # 在远程沙箱机器（这台 Mac）上构建带摘要的 runner 并用 `deploy/compose.executor.yaml` 起 executor；配置在 `~/.config/rea/executor.env`（0600）
├── tools/backup.sh      # 备份：在 api 镜像里跑 `server backup`，对数据库做在线快照并加密，写到 `$REA_DATA_DIR/backups/`；密钥来自 `REA_BACKUP_KEY`
├── tools/restore.sh     # 恢复：要求整套服务已停，把现有的库挪到一边，解密、做完整性检查后放到位；失败时把原库放回
├── tools/audit-history.sh  # 历史审计：密钥、样本、大文件，推送前自动运行
└── deploy/           # 部署配置
```

## 核心链路

```
上传 → 校验 → 本地私有存储 → 入队 → worker 拉起沙箱 → rea 静态分析
     → 结果脱敏 → 存储 → 完成即公开（上传前已确认）→ CDN 公开页
```

## 约定
- **代码零注释**：代码即注释。意图靠命名、类型、小函数和结构表达；背景、取舍和安全理由写进本文件、`docs/` 或提交信息。
  - 由 `tools/nocomments` 强制执行，作为本地质量门禁的第一步。
  - 仅允许机器指令：Go 的 `//go:` / `//line` / `//export`、脚本首行 shebang、Dockerfile 开头的 `# syntax=` / `# check=` / `# escape=`。
  - 生成文件（`// Code generated ... DO NOT EDIT.`）、`next-env.d.ts`、锁文件、`node_modules/`、`vendor/` 不检查。
  - 不允许 `eslint-disable`、`@ts-ignore`、`nolint` 之类的抑制注释：遇到就修代码或调整配置。
- 文档可用中文；代码标识符用英文。
- **压缩包解到磁盘上的临时卷**：两个阶段的容器都挂一个匿名卷在 `/scratch`（镜像里预先建好、属于运行用户），解包内容不占容器的内存额度；卷随容器一起删除。卷本身没有文件系统级的大小限制，靠 `unpack` 按实际写出的字节数计的上限（2GB）把关。它不带 noexec——本地卷驱动加不了这个选项——沙箱里没有任何东西会执行样本目录里的文件，其余加固不变。
- **压缩包分两个容器跑**：第一个断网、不带任何密钥，只运行 `unpack -choose`，worker 从它的输出里只取主程序的类型与大小（都当不可信数据校验）；没有可分析的程序、解包超限或不安全时在这里结束，不调模型。第二个按主程序的类型选配置，在容器里重新解包并用 `-expect` 核对类型。压缩包没有自己的分析配置。
- **接入一种新格式**要同时改四处，测试会核对它们一致：`runner/profiles/<kind>/tools.patch.yml`（mcp-gate 白名单、`-path-root /in` 与 rea 工具族）、`runner/profiles/<kind>/AGENTS.md`（分析约定，必须含静态边界）、`server/internal/profile`（同一份白名单、任务、上限）、api 的 `-accept`。需要先处理样本的格式在 profile 里声明 `Prepare`（Mach-O 的取架构、asar 的取自有代码、jar 的改名与清单），准备好的文件放在 `/tmp/prepared`，`-path-root` 随之改为该目录；准备步骤要报的发现用与模型相同的事件格式打到标准输出，由 worker 走同一套校验与脱敏。应用身份另用一行 `identity` 事件交给 worker，只在模型开始之前收、只收第一条。几种类型共用一份约定时在 profile 里用 `Conventions` 指向同一个目录（war 用 jar 的）。白名单只放静态工具；api 启动时拒绝接受没有配置的类型，worker 遇到没有配置的类型直接判失败、不起沙箱。

## 部署
- **生产已下线（2026-12-13 由用户决定）**：`rea.wqu.guru` 的服务停了、DNS 记录删了、contabo 已清空待退租，远程沙箱也不再使用。不要再对 contabo 跑 `tools/deploy.sh` 或 `tools/executor-up.sh`；经过与最终备份的位置见 `docs/deploy.md`「下线」。以下两条是当时的规矩，重新上线时适用。
- **有分析在跑就不重启**：重启 worker 或 executor 会掐断正在跑的分析，用户白等、已花的钱也白花（2026-12-01 由用户决定）。`tools/deploy.sh` 先构建镜像，在重启容器之前查数据库里 `running` 的任务，有就每 20 秒再看一次，最多等 `REA_DEPLOY_WAIT` 秒（默认 2700），到点仍在跑就放弃、不重启；`tools/executor-up.sh` 同样，看的是本机带 `executor=<名字>` 标签的分析容器，加上样本目录里正在下载或分析的样本文件（下载期间还没有容器）。排队中的任务不受重启影响，不必等。确实要立刻部署（例如修线上故障）时用 `REA_DEPLOY_FORCE=1`，并告诉用户哪些任务会被掐断。
- 生产与远程沙箱协议变了的时候两边要同一个提交、先后紧接着部署（见 `docs/deploy.md`）。

## 质量门禁（本地）
唯一入口 `tools/check.sh`，hook 与手动运行用同一套规则：

| 时机 | 范围 | 内容 |
| --- | --- | --- |
| pre-commit（`tools/check.sh --staged`） | 暂存改动涉及的模块 | 零注释 → gofmt → go vet → golangci-lint → 改动包的单元测试 |
| pre-push（`tools/check.sh`，再 `tools/audit-history.sh`） | 全仓库 + 全部提交 | 零注释 → gofmt → go vet → golangci-lint → 全量 `go test -race -count=1` → 历史审计（gitleaks 扫每个提交；历史里不得出现样本、`.env`、密钥文件、超过 5MB 的对象） |

- 自动发现：每个 `go.mod` 所在目录是一个 Go 模块；每个 `package.json`（除 `tools/nocomments`）是一个前端项目，依次运行其 `lint`、`typecheck`、`test` 脚本（存在才运行）。新增模块无需改 hook。
- golangci-lint 固定版本（见 `tools/check.sh`），从 GitHub release 下载并校验 sha256，安装到 `.tools/bin/`；配置在 `.golangci.yml`。不使用要求导出符号写文档注释的规则（与零注释冲突）。
- gitleaks 同样固定版本并按平台校验 sha256（见 `tools/audit-history.sh`）；配置在 `.gitleaks.toml`。脱敏测试里的编造值按文件路径放行；已推送提交里的误报按指纹记在 `.gitleaksignore`，不改写历史。文档里不抄长得像密钥的字符串。
- 全量的 Go 测试带 `-count=1`，不用测试缓存：有几条测试会读模块之外的文件来核对一致性（`runner/profiles/`、`mcp-findings/`、`web/src/lib/`、`samples.lock`），Go 的缓存不跟踪模块外的文件，带缓存跑会把已经不一致的状态报成通过。
- `tools/shots.sh` 不在门禁里：它要构建 web 并起浏览器，一次约三分钟，2026-11-29 起它整体通过（`docs/reports/m16-shots-baseline.json` 是当初的已知不过项，留作记录），此后任何一条不过都是回归。改到 `web/` 的任务按 `docs/loop.md` 手动跑。
- 不要用 `--no-verify` 绕过；规则不合理就改配置并在此说明理由。
- CI 暂不启用（待账单问题解决）：`.github/workflows/checks.yml` 只有手动触发（`workflow_dispatch`），推送与 PR 都不会让它运行；它不重复规则，只装好 Go、Node、pnpm 后原样运行 `tools/check.sh` 与 `tools/audit-history.sh`。启用就是给它加上 `push` / `pull_request` 触发，由用户决定。

## 开发环境初始化
```
git config core.hooksPath .githooks
npm ci --prefix tools/nocomments
tools/check.sh
```
- Go：`gofmt`、`go vet` 通过；错误显式处理，不吞错。
- 前端：TypeScript strict。
- 提交前确认无密钥、无样本文件进入版本库。
