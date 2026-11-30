# 远程沙箱（executor）

一台可选的内网机器（目前是一台 Apple Silicon 的 Mac）替主机的 worker 跑**分析阶段**的沙箱，多出几条并发通道。它不是第二个 worker：领任务、计费熔断、finding 校验、脱敏、入库、账本都仍只在主机的 worker 里。executor 只做一件事——按主机递来的窄请求在本机起一个一次性的 runner 容器，把容器的标准输出（先擦掉它自己的密钥）传回去。

先确认值不值得：生产默认 `REA_CONCURRENCY=1`。主机的内存与 CPU 还有余量时，调大它是零代码的提速；只有主机资源已经不够时远程沙箱才有意义。

## v1 的范围（刻意砍小）

- **只远程跑分析阶段**。压缩包的第一阶段（`unpack -choose`，断网、不调模型、通常不到一秒）留在主机本地跑；协议里没有 phase。
- **失联一律判失败，不放回队列**。不加列、不做 `RequeueJob`、不做重跑前的清理，也就没有同一任务跑两份、花两次钱的问题。用户看到「the analysis sandbox failed」，可以自己再试。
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

- executor 只**主动往外连**主机（经 SSH 隧道），自己不监听任何端口。主机不能控制 executor 机器上的 Docker（不用 `-docker-host tcp://` 指过去）。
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
| `POST /executor/v1/hello` | 注册：`{executor, arch, runner_digest, profile_digest, lanes}`，返回会话号。两个摘要与主机期望值不一致就 409。同名 executor 新的 `hello` 作废旧会话，旧会话的运行判失联 |
| `POST /executor/v1/next` | 带会话号与空闲通道数 `free`，长轮询（最长 25 秒）领一个 `RunRequest`，没有就 204。通道占满时也照常轮询（`free: 0`），它兼作心跳：60 秒没轮询的会话作废。未知会话 409，executor 收到就重新 `hello`（主机重启后会这样） |
| `GET /executor/v1/runs/{run}/sample` | 取样本：另需 `RunRequest` 里的一次性 `sample_token`，只能用一次，运行结束或 10 分钟后失效 |
| `POST /executor/v1/runs/{run}/output` | 一批标准输出：`{seq, data(base64)}`，`seq` 从 0 连续递增，重复的幂等忽略，跳号 409。回复 `{cancel: bool}`。没有新输出时至少每 2 秒发一次空批 |
| `POST /executor/v1/runs/{run}/exit` | 结束：`{code, out_of_memory, diagnostics}`，`diagnostics` 截到 4KB |

`RunRequest`：

```
{ run, job, kind, inside_archive, origin: "" | "ios_app" | "mac_app", encrypted,
  sample_sha256, sample_bytes, sample_token, memory_bytes, cpus, pids, timeout_seconds }
```

- executor 用**它自己**编进去的 `profile` 包，按 `kind`、`inside_archive`（`profile.InsideArchive`）、`origin`（`FromIOSApp` / `FromMacApp`）、`encrypted`（`WithEncryptedCode`）还原出与主机完全相同的命令、任务文字与挂载位置。`encrypted` 丢了等于丢掉「不要反编译」的合规指示，所以它是必填字段、测试钉住。`kind` 不认识就拒绝。
- 资源：`hello` 里带 executor 的资源天花板（内存、CPU、进程数）；低于主机任何一个 profile 可能要求的最高值就 409、不注册。这样派出去的请求一定装得下，executor 不会拒领，也不偷偷调小——调小会把本地能过的任务变成内存不够。executor 仍校验请求不超过自己的天花板，超过就以失败结束这次运行。
- 时长从样本就绪、容器开始时起算，下载不占分析时间；下载另有自己的超时。
- 容器名带 `run`（`rea-job-<job>-<run>`），容器带标签 `executor=<名字>`。

### 版本一致

- `profile_digest`：`profile` 包对所有类型算出的命令、任务、工具白名单、上限的摘要（`profile.Digest()`），两边的 server 二进制各算一次。
- `runner_digest`：runner 镜像的标签 `rea.runner-digest`，构建时由构建参数写入，值是 `runner/`、`mcp-gate/`、`mcp-findings/`、`unpack/` 四个目录（正是 `.dockerignore` 放进构建上下文的四个）的 git 树哈希的摘要，由 `tools/runner-digest.sh` 算出（只改文档不会变）。executor 读自己本机镜像的标签；主机的期望值由部署时传给 worker 的 `-runner-digest` 给出——为空时拒绝所有 executor（失败即关闭）。主机的 socket-proxy 不必开放 `/images`。

## 故障

| 情况 | 处理 |
| --- | --- |
| 主机 30 秒收不到某次运行的任何批次 | `Run` 返回 `ErrExecutorLost`，任务判「the analysis sandbox failed」 |
| executor 连续 15 秒交不出批次（主机不可达） | executor 自己杀容器、删样本（必须早于主机的 30 秒，否则失联后 Mac 还在花钱） |
| 熔断（主机取消） | 下一批的回复带 `cancel`，executor 停容器，但继续把剩下的输出发完直到 `exit`（最多 10 秒），主机在这 10 秒里继续读 usage 记账，取消后的那一步花费不漏记 |
| `next` 的回复在路上丢了（任务已领、executor 没收到） | 30 秒没有批次，按失联判失败。远程通道只在有 executor 正挂着 `next` 且 `free > 0` 时才去领任务，领到就在同一个回复里交出去，把这种窗口压到最小 |
| executor 重启 | 启动时只清带 `executor=<自己名字>` 标签的容器与自己的样本目录，不碰别人的 |
| 主机 worker 重启 | 现有逻辑把 `running` 判失败；executor 的下一批收到 404，停容器 |
| 输出过大 | 每次运行的累计上限与本地相同，超过就取消 |

## executor 机器上的部署

2026-11-30 用户决定：executor 就是开发用的这台 Mac（M2 Pro，10 核，32GB）；沙箱用 **Docker Desktop + runc**，沿用开发期的加固（非 root、只读根、cap_drop ALL、资源上限、internal 网络只经 egress-proxy 出网），**不装 colima / runsc**；**暂不配 pf**。这比生产主机的 gVisor 弱：样本解析器被打穿、再逃出容器时，落点是这台 Mac 与它所在的内网。这是用户接受的取舍，写在这里以免被当成疏漏。

- `server executor` 子命令；`deploy/compose.executor.yaml` 编排 executor、socket-proxy（开放 `CONTAINERS`、`POST`、`IMAGES` 只读）、egress-proxy，加固与主机相同。沙箱网络的名字与网段参数化，同一台机器上和开发 compose 并存时不冲突。
- 样本以宿主路径 bind 进 runner 容器，所以要 `-host-samples`（对应 worker 的 `-host-uploads`），文件让 uid 10001 可读。
- runner 镜像在 Mac 上本地构建（arm64），标签 `rea.runner-digest` 由 `tools/runner-digest.sh` 按同一个提交算出，与 contabo 上的一致才能注册。
- 开机常驻：autossh 与 executor 的 compose 各一个 launchd 用户代理（`~/Library/LaunchAgents/`），登录后自动起来。Mac 睡眠或关机时 executor 离线，远程通道自动关闭，任务照常由 contabo 本地通道跑。
- 主机侧：worker 网关只发布在 `127.0.0.1:端口` 上（`127.0.0.1:端口:端口`）。Docker 发布的端口不经过 ufw，所以绝不能写成 `端口:端口`。contabo 不多开任何端口。

### 连接方式：SSH 隧道（2026-11-30 用户决定，不装 Tailscale）

- executor 机器用 autossh 常驻一条本地转发：`autossh -M 0 -N -o ServerAliveInterval=15 -o ServerAliveCountMax=2 -o ExitOnForwardFailure=yes -L 127.0.0.1:端口:127.0.0.1:端口 ubuntu@contabo`，executor 连本机的这个端口。
- 用一把**只能做这一条转发**的专用密钥：在 contabo 的 `~ubuntu/.ssh/authorized_keys` 里写成 `restrict,port-forwarding,permitopen="127.0.0.1:端口",command="/usr/sbin/nologin" ssh-ed25519 …`。它开不了 shell、不能转发到别的地址、不能反向转发、不能分配终端。不改 sshd 配置、不加用户（`AllowUsers ubuntu` 不变）。
- 隧道之上仍然用 Bearer 令牌：隧道只解决「怎么到达」，不代替认证。
- executor 机器的出网规则只放行 contabo 的 22 端口与模型 API（经本机 egress-proxy），其余内网与公网一律拒绝。
- 隧道断开时 executor 的批次交不出去，15 秒后自己停容器；autossh 重连后 executor 重新 `hello`。
