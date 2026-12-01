# 远程沙箱（executor）

一台可选的内网机器（目前是一台 Apple Silicon 的 Mac）替主机的 worker 跑**分析阶段**的沙箱，多出几条并发通道。它不是第二个 worker：领任务、计费熔断、finding 校验、脱敏、入库、账本都仍只在主机的 worker 里。executor 只做一件事——按主机递来的窄请求在本机起一个一次性的 runner 容器，把容器的标准输出（先擦掉它自己的密钥）传回去。

先确认值不值得：生产默认 `REA_CONCURRENCY=1`。主机的内存与 CPU 还有余量时，调大它是零代码的提速；只有主机资源已经不够时远程沙箱才有意义。

## v1 的范围（刻意砍小）

- **只远程跑分析阶段**。压缩包的第一阶段（`unpack -choose`，断网、不调模型、通常不到一秒）留在主机本地跑；协议里没有 phase。
- **沙箱可能已经起来过的运行，失联一律判失败，不放回队列**：没有同一任务跑两份、花两次钱的问题。用户看到「the analysis sandbox failed」，可以自己再试。
- **确定没起过沙箱的运行放回队列，再给 executor 领**（2026-11-30 用户决定）：样本没取到、executor 拒绝、本地额度拒绝、没人领走——这时还没调过模型，一分钱没花，重跑不会重复计费。判定靠协议里的「沙箱即将启动」标记（见「协议」）：executor 必须先把这个标记送达主机、收到确认，才去起容器；主机没收到这个标记就结束的运行，`Run` 返回包着 `sandbox.ErrNotStarted` 的错误。worker 只在这个错误、平台密钥、花费与步数都为 0 时把任务改回 `queued`（`created_at` 不变，仍排在最前），在 `job_returns` 里计数；同一个任务最多放回 3 次，第 4 次仍没起来就判「the analysis sandbox failed」。
- **配了 executor，contabo 就不跑平台密钥的分析**（2026-11-30 用户决定：contabo 的 gVisor 沙箱太慢，二选一）：生产 `REA_CONCURRENCY=0`、`REA_REMOTE_LANES=2`。Mac 离线时平台任务在队列里等它回来（队列上限照旧 50），不退回 contabo。contabo 上仍然跑的只有压缩包的第一阶段（`unpack -choose`，断网、不调模型）与自带密钥的任务（`REA_BYOK_CONCURRENCY`；用户的密钥不出主机）。api 的排队估计按 `-worker-lanes` 加 `-remote-lanes` 算平台通道数。
- 只派**平台密钥**的任务；自带密钥的任务只在主机跑。
- 排队估计（`estimate`、api 的 `-worker-lanes`）不计入远程通道，估计偏保守。

## 为什么这样分

worker 对沙箱只依赖 `Sandbox.Run`（`server/internal/worker/worker.go`）。远程执行是这个接口的另一个实现 `RemoteSandbox`。worker 要改的地方只有：

- 现在一个 `Worker` 只有一个 `Sandbox`，所有通道与 inspect 共用。改成**按通道选沙箱**：本地通道与 inspect 用本地 Docker，远程通道用 `RemoteSandbox`；
- 新增 `store.LaneRemote`：领取查询只含 `key_source = 'platform'`（现有的 `LanePlatform` 也会领自带密钥的任务，不能照搬）；
- `-concurrency 0` 要真的是 0（现在被 `max(w.Concurrency, 1)` 抬成 1），用于「全部走远程」的验收；
- `Run` 需要的不止 `Spec`：`RemoteSandbox` 由 worker 直接给出结构化的分析意图（见下），不从 `Spec.Command` 反推；
- 账本 `cost.Entry` 加 `executor` 字段（`omitempty`），`Meter` 带上它。

其余不动：账本只有一本，单次 / 每日 / 累计上限照常；任务始终归主机 worker 所有，启动时把 `running` 判失败的做法仍然成立；executor 交回的字节走同一套 `dshrun` 解析、校验、脱敏。

## 信任方向

- executor 只**主动往外连**主机（经 Tailscale），自己不监听任何端口。主机不能控制 executor 机器上的 Docker（不用 `-docker-host tcp://` 指过去）。
- 主机只递 `RunRequest`，不递 `sandbox.Spec`。镜像、挂载、网络、runtime、环境变量都由 executor 本地配置决定。
- **密钥**：executor 用它自己的那把（本地配置，只放在这台机器上，必须在 ZenMux 侧设额度），只注入分析容器。主机**从不**经这条通道发送密钥：`RemoteSandbox` 不读 `Spec.Env`，测试核对平台密钥的字节不出现在发往 executor 的任何请求里。
- **executor 在发出之前擦掉自己的密钥**：每一批 stdout 与结束时的 `diagnostics` 都对密钥字面值做替换（跨批次边界也要擦，保留尾部重叠）。主机的脱敏器不认识这把密钥，只能靠这一步；测试钉住。
- **executor 自己也有花费上限**：它用同一套 `dshrun` / `cost` 在本地读 usage 计数，`-run-limit` 与按 UTC 日的 `-daily-limit` 超了就杀容器、拒领。主机被攻破时，最多也只能花掉 Mac 每日额度那么多。
- 网关开在 worker 进程里，worker 持有平台密钥、封存密钥、数据库，所以网关要尽量窄：令牌不少于 32 字节（短了拒绝启动），常量时间比较；所有路由加 `MaxBytesReader`；任何错误一律 401 或 4xx、不带原因细节。worker 在容器里，「只绑某个地址」靠 compose 的发布地址实现，测试断言 compose 文件里所有发布端口都带地址前缀。
- 样本会离开生产机到 executor 机器上。这改变了 AGENTS.md「原始二进制仅上传者本人与沙箱可访问」的含义（executor 也是沙箱，但在另一台机器上），**接到真机之前要用户确认并改 AGENTS.md 那一条**（待确认 19）。executor 机器要开 FileVault，样本目录不进 Time Machine。

## 协议（executor → worker 网关，HTTP/1.1 + JSON，Bearer 令牌）

`-executor-listen` 打开（默认关），令牌从 `-executor-token-file` 读。

| 方法与路径 | 作用 |
| --- | --- |
| `POST /executor/v1/hello` | 注册：`{protocol, executor, arch, runner_digest, profile_digest, lanes}`，返回会话号。`protocol` 不等于主机的 `executor.Protocol`（现在是 3：加了分开计时的 `transfer_seconds` 与结束时的 `timed_out`，旧 executor 会把下载时间算进分析）或两个摘要与主机期望值不一致就 409：旧的 executor 不会发「沙箱即将启动」标记，混用会让主机把起过沙箱的运行当成没起过而重跑。同名 executor 新的 `hello` 作废旧会话，旧会话的运行判失联 |
| `POST /executor/v1/next` | 带会话号，长轮询（最长 25 秒）领一个 `RunRequest`，没有就 204。每条通道各自轮询，兼作心跳：60 秒既没有轮询、也没有该会话任何运行的输出或结束请求，会话才作废。通道全部占满时没有轮询在跑，存活只能靠运行自己的输出（每 2 秒至少一批）；2026-12-01 以前只认轮询，两条通道同时跑超过 60 秒，下一次调度就把整个会话连同正在正常跑的运行一起判失联（任务 ce9411df…）。未知会话 409，executor 收到就重新 `hello`（主机重启后会这样） |
| `GET /executor/v1/runs/{run}/sample` | 取样本：另需 `RunRequest` 里的一次性 `sample_token`，只能用一次，运行结束或到这次运行的期限时失效（原来是 10 分钟，大样本在慢线路上会过期）。支持 `Range`，公网那条断在半路时从已有的字节接着取 |
| `POST /executor/v1/runs/{run}/output` | 一批标准输出：`{seq, data(base64), sandbox}`，`seq` 从 0 连续递增，重复的幂等忽略，跳号 409。回复 `{cancel: bool}`。没有新输出时至少每 2 秒发一次空批。`sandbox: true` 表示 executor 即将或已经起容器；起容器前 executor 先发一批带它的空批并等到确认，交不出去就不起容器。`fetched`（可省）是样本已经落到 executor 本地的字节数：下载期间每秒有变化就发一批空批报一次，下载完成后置为整个样本的大小；主机把它截在 `sample_bytes` 以内、只增不减，作为任务的「准备」进度（见下） |
| `POST /executor/v1/runs/{run}/exit` | 结束：`{code, out_of_memory, diagnostics}`，`diagnostics` 截到 4KB |

`RunRequest`：

```
{ run, job, kind, inside_archive, origin: "" | "ios_app" | "mac_app", encrypted,
  sample_sha256, sample_bytes, sample_token, memory_bytes, cpus, pids, transfer_seconds, timeout_seconds }
```

- executor 用**它自己**编进去的 `profile` 包，按 `kind`、`inside_archive`（`profile.InsideArchive`）、`origin`（`FromIOSApp` / `FromMacApp`）、`encrypted`（`WithEncryptedCode`）还原出与主机完全相同的命令、任务文字与挂载位置。`encrypted` 丢了等于丢掉「不要反编译」的合规指示，所以它是必填字段、测试钉住。`kind` 不认识就拒绝。
- 资源：`hello` 里带 executor 的资源天花板（内存、CPU、进程数）；低于主机任何一个 profile 可能要求的最高值就 409、不注册。这样派出去的请求一定装得下，executor 不会拒领，也不偷偷调小——调小会把本地能过的任务变成内存不够。executor 仍校验请求不超过自己的天花板，超过就以失败结束这次运行。
- **重试复用样本**（2026-12-01 由用户决定）：`RunRequest` 带上原文件在服务器上的到期时间 `sample_expires`。executor 取完并核对过的样本按 sha256 硬链接到 `$REA_EXECUTOR_SAMPLES/cache/<sha256>`，文件的修改时间设成这个到期时间（最长 24 小时）；取到一半就失败的，剩下的字节存成 `<sha256>.part`。下一次同一个样本的运行先看缓存：完整的直接硬链接过来、重新算一遍 sha256，对上就不下载（日志里路线写 `cache`），对不上就删掉重取；只有一半的挪过来，用 `Range` 从断点接着取。分析干净结束（退出码 0、没超时）立即删掉缓存——完成的任务不会再重试，服务器那边也在完成时删样本；其余情况留到到期。每分钟清一次：到期的、名字不对的、不是普通文件的删掉，总量超过 `-cache-bytes`（默认 8GB，0 关闭缓存）时先删最早到期的。executor 重启不清缓存（启动时清样本目录会跳过 `cache/`），到期规则照旧生效。容器只读挂载样本，就算被改过也会在下次复用前的核对里被发现。属主删除或下架未完成的任务时，Mac 上的副本不会立刻跟着删，最多留到原定到期。
- 时长分两段，各自计时（2026-12-01 起；之前是一个总时长，下载也算在里面：402MB 的 dmg 在约 0.6MB/s 的线路上下了 10 分 40 秒，20 分钟的分析只剩 9 分钟，被杀时还报成「沙箱失败」，任务 b4b194b6…）：
  - `transfer_seconds`：取样本的上限，按大小算（`executor.TransferBudget`：2 分钟加按 160KB/s 下完所需的时间，最多 90 分钟）。公网链接与一次性令牌都只在这段时间内有效。超时 executor 以 `timed_out: true` 结束、不起容器，主机判失败（`the sample did not reach the analysis sandbox in time`，页面写「样本送往分析机太慢，分析未开始」），不放回队列——放回去多半还是一样慢。
  - `timeout_seconds`：分析本身的时长，等于主机这个类型的上限，从容器启动那一刻算起，取样本花多久都不扣它。到点 executor 杀容器并以 `timed_out: true` 结束，主机记为 `timeout`（「分析超时」，保留已有发现），不再落到「沙箱失败」。
  - 主机自己的期限是两段之和再加 2 分钟余量（`Remote.Staging` 加 worker 的 1 分钟），永远晚于 executor 的，所以超时总由 executor 先报、原因准确；主机的期限只兜 executor 失联的底。
  - 主机端读输出的消费者在「沙箱即将启动」之后才开始读，取样本期间没有任何东西在计分析的时间。
- 容器名带 `run`（`rea-job-<job>-<run>`），容器带标签 `executor=<名字>`。

### 准备进度

模型开始之前的那段时间（压缩包在 contabo 上的第一阶段、派给 executor、下载样本、核对指纹、起容器）以前在页面上只有一句「正在初始化沙箱」，大文件要等好几分钟。现在 worker 把这段的进度写进 `job_prep`（`unpack` / `transfer` 带已收与总字节数 / `sandbox`），与 `job_activity` 同生命周期，api 的事件流按变化推 `prep` 事件，页面据此显示步骤、按实际到达的字节点亮的块图、速度与剩余时间（速度与剩余时间由浏览器按最近几秒的进度算，不是服务端估的）。只是字节数与阶段，不含样本内容与地址。`fetched` 是新增的可省字段，`Protocol` 不变：旧的 executor 不发它，页面会停在「送入沙箱 0%」直到容器起来，不影响分析。

### 版本一致

- `profile_digest`：`profile` 包对所有类型算出的命令、任务、工具白名单、上限的摘要（`profile.Digest()`），两边的 server 二进制各算一次。
- `runner_digest`：runner 镜像的标签 `rea.runner-digest`，构建时由构建参数写入，值是 `runner/`、`mcp-gate/`、`mcp-findings/`、`unpack/` 四个目录（正是 `.dockerignore` 放进构建上下文的四个）的 git 树哈希的摘要，由 `tools/runner-digest.sh` 算出（只改文档不会变）。executor 读自己本机镜像的标签；主机的期望值由部署时传给 worker 的 `-runner-digest` 给出——为空时拒绝所有 executor（失败即关闭）。主机的 socket-proxy 不必开放 `/images`。

## 故障

| 情况 | 处理 |
| --- | --- |
| 主机 30 秒收不到某次运行的任何批次 | `Run` 返回 `ErrExecutorLost`；收到过「沙箱即将启动」标记的任务判「the analysis sandbox failed」，没收到的放回队列 |
| executor 连续 15 秒交不出批次（主机不可达） | executor 自己杀容器、删样本（必须早于主机的 30 秒，否则失联后 Mac 还在花钱）。还在取样本时（没起容器）主机按「没起过沙箱」把任务放回队列 |
| 取样本时网络断了又恢复（2026-11-30 线上实际遇到：Mac 断网一秒，两条路同时断，任务判了失败） | 公网链接按退避（1 秒起、翻倍、最多 15 秒）重试，带 `Range` 从已下好的字节接着取；每 30 秒一个窗口，窗口内收到的字节低于 64KB/s 就算卡住（不只是完全没有字节：2026-12-01 实测，四路并行时有一路在 7 分钟里只收到 14MB、约 34KB/s，旧的「30 秒没新字节」永远不会触发），断开后从已有的字节接着取；连续 5 次没有进展、链接过期（404）或内容对不上摘要，才退回 tailnet 的一次性令牌（也带 `Range`）。整个过程有心跳，主机只要还连得上就不判失联；最终仍取不到就按「没起过沙箱」放回队列。服务器不认 `Range`（回 200）就从头写；回来的 `Content-Range` 与请求的起点或总长不符就删掉重来；最后照样核对大小与 sha256 |
| 熔断（主机取消） | 下一批的回复带 `cancel`，executor 停容器并交 `exit`；主机最多等 20 秒。取消时正在进行的那一步的花费不计入主机账本——与本地沙箱一致（本地熔断时容器被直接杀掉，进行中那一步同样读不到） |
| `next` 的回复在路上丢了（任务已领、executor 没收到） | 30 秒内没人取走就按失联处理（没起过沙箱，放回队列）。远程通道先在 executor 上预留一个空位（`Reserve`，按主机记的已分配数，不信 executor 报的空闲数）再去领任务，没有在线的 executor 就不领，任务留在队列里 |
| executor 重启 | 启动时只清带 `executor=<自己名字>` 标签的容器与自己的样本目录，不碰别人的 |
| 主机 worker 重启 | 现有逻辑把 `running` 判失败；executor 的下一批收到 404，停容器 |
| 输出过大 | 每次运行的累计上限与本地相同，超过就取消 |

## executor 机器上的部署

2026-11-30 用户决定：executor 就是开发用的这台 Mac（M2 Pro，10 核，32GB）；沙箱用 **Docker Desktop + runc**，沿用开发期的加固（非 root、只读根、cap_drop ALL、资源上限、internal 网络只经 egress-proxy 出网），**不装 colima / runsc**；**暂不配 pf**。这比生产主机的 gVisor 弱：样本解析器被打穿、再逃出容器时，落点是这台 Mac 与它所在的内网。这是用户接受的取舍，写在这里以免被当成疏漏。

- `server executor` 子命令；`deploy/compose.executor.yaml` 编排 executor、socket-proxy（开放 `CONTAINERS`、`POST`、`IMAGES` 只读）、egress-proxy，加固与主机相同。沙箱网络的名字与网段参数化，同一台机器上和开发 compose 并存时不冲突。
- 样本以宿主路径 bind 进 runner 容器，所以要 `-host-samples`（对应 worker 的 `-host-uploads`），文件让 uid 10001 可读。
- runner 镜像在 Mac 上本地构建（arm64），标签 `rea.runner-digest` 由 `tools/runner-digest.sh` 按同一个提交算出，与 contabo 上的一致才能注册。
- 开机常驻：executor 的 compose 用 `restart: unless-stopped`，随 Docker Desktop 起来。Mac 睡眠或关机时 executor 离线，远程通道自动关闭；生产上本地平台通道是 0，平台任务在队列里等 Mac 回来。
- 主机侧：worker 网关只发布在 contabo 的 Tailscale 地址上（`100.97.183.100:端口:端口`）。Docker 发布的端口不经过 ufw，所以绝不能写成 `端口:端口`；测试断言 compose 文件里所有发布端口都带地址前缀。contabo 不对公网多开任何端口。

### 连接方式：Tailscale（2026-11-30 用户决定并已配好）

- contabo（`100.97.183.100`）与这台 Mac（`100.103.94.104`）在同一个 tailnet 里直连；已核对 Mac 上 Docker Desktop 的容器能直接连到 contabo 的 Tailscale 地址，executor 不需要 SSH 隧道。
- 网关上的 HTTP 在 WireGuard 里传输；之上仍然用 Bearer 令牌：Tailscale 只解决「谁能到达」，不代替认证。
- 发布在 Tailscale 地址上的端口要求 docker 起容器时 `tailscale0` 已经有这个地址；开机时 Tailscale 晚于 Docker 起来的话，worker 的端口绑定会失败，靠 `restart: unless-stopped` 重试，部署时核对一次重启后的情况。
- **样本走公网 HTTPS，不走 tailnet**（2026-11-30 实测）：这台 Mac 在国内，到德国的 tailnet 是 UDP 直连，只有约 30KB/s（1.3MB 的样本要 38 秒）；经本机 Clash 代理走 HTTPS 约 230KB/s。所以 `RunRequest` 另带一个 `sample_url`：`https://rea.wqu.guru/api/executor/samples/{upload}/{过期时间}/{签名}`，签名是以「样本密钥」对「上传 ID + 过期时间」做的 HMAC，过期时间就是这次运行的期限（api 接受的最长是 executor 允许的最长运行，3 小时）；2026-12-01 以前固定 15 分钟，这条线路约 230KB/s，几百 MB 的样本下载超过 15 分钟后断点续传会被拒绝；请求还必须以样本密钥作 Bearer。样本密钥是由 executor 令牌单向派生的 64 位十六进制值（`executor.SampleKey`：`sha256("rea sample link\n" + 令牌)`），api 只拿到它（`REA_EXECUTOR_SAMPLE_KEY`），**拿不到网关令牌**：面向公网的 api 被攻破时，攻击者只能取样本（api 本来就有），不能冒充 executor 注册、领任务、回填发现；网关令牌也不再经公网传输（2026-11-30 安全审计后改）。api 只在配置了样本密钥时开这条路由，任何不对都回 404。executor 只在链接以它**本地配置**的站点地址加这个固定路径开头时才去取（主机给不了别的地址，样本密钥不会发到别处），经 `-public-proxy`（这台 Mac 上是 Clash）下载，支持 `Range` 断点续传（见「故障」），失败时退回 tailnet 上的一次性样本令牌。公网链接在这次运行结束前可以重复使用，这一点弱于 tailnet 那条（只能用一次）；持有链接还必须同时持有样本密钥。
- 隧道或 tailnet 断开时 executor 的批次交不出去，15 秒后自己停容器；恢复后 executor 重新 `hello`。15 秒以内的闪断：容器在跑时批次重试补上，取样本时下载按上面的规则续传。
