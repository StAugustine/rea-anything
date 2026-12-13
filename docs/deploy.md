# 上线方案

**已下线（2026-12-13，用户决定）。** `https://rea.wqu.guru` 不再提供服务，需要的人按 README 在本地自己跑。下面各节留作当初怎么部署的记录，见「下线」一节。

2026-11-30 起按「方案一」单机上线内测（M36）：`https://rea.wqu.guru`，Contabo 一台，入口是 Caddy 直连，没有接 Cloudflare。下面第一节是当时实际的做法；后面各节是当初的方案，与实际不同的地方在第一节里写明。

## 下线（2026-12-13）

为什么：上线以来共 143 个任务（完成 95 个，平台密钥共花 $2.89）；12-06 之后没有一个任务跑完，8 个任务排队等了最长约 6 天——平台分析只在 Mac 上跑，而 Mac 上的 executor 不在线；下线前一周只有 37 个不同的 IP 访问过。维持一个公开接收不可信二进制、完成即公开结果的站点，其费用与下架、合规上的责任都不随访问量变少，用户决定下线，需要的人自己跑。

做了什么：
- 下线时没有正在跑的分析；排队中的 8 个任务没有运行，没有花钱。
- 最终加密备份（数据库与两本账）连同备份密钥拷到了用户 Mac 上的 `~/rea-final-backup/`（密钥文件 0600），拷贝前后 sha256 一致，并用生产镜像的 `server recover` 解开过一次、通过完整性检查。
- 停止整套服务（`rea-compose down`），停用并删除 `rea-backup`、`rea-watch` 两组 systemd 单元。
- 清理 contabo：删除所有容器、镜像、卷与构建缓存，`/srv/rea`（数据、上传样本、各版本）、`/etc/rea`（全部密钥）、`/usr/local/bin/rea-*`、家目录里的仓库副本与验收日志，并清空 journal。机器随后由用户退租。
- 删除 Cloudflare 上 `rea.wqu.guru` 的 A 记录。
- 公开报告的链接全部失效，没有做静态存档。

下线后要另外做的：作废平台的 ZenMux 密钥与 executor 令牌（`~/.config/rea/executor.env` 里也有一份）。

## 现在的部署（M36）

| 项 | 实际 |
| --- | --- |
| 机器 | Contabo Cloud VPS 8 Core：8 vCPU（AMD EPYC，KVM，无嵌套虚拟化）/ 24GB / 300GB SSD，Ubuntu 24.04，德国。ssh 别名 `contabo`，用户 `ubuntu`（免密 sudo），只认密钥、禁 root 与密码 |
| 防火墙 | ufw 默认拒绝入站；22、80/tcp、443/tcp、443/udp 放行，但排在最前面的一条拒绝来自沙箱网段（`REA_SANDBOX_SUBNET`，默认 172.30.251.0/24）的一切入站：否则沙箱能连到宿主的 sshd（2026-11-30 巡检实测连得通）。这条只管发往宿主本身的流量，沙箱到 egress-proxy 走网桥转发、不受影响。Docker 发布的端口不经过 ufw，所以除 Caddy 的 80/443 外不得发布任何端口；fail2ban 管 sshd |
| 入口 | `deploy/compose.prod.yaml` 里的 Caddy（版本按摘要固定）自动向 Let's Encrypt 申请证书，HTTP 308 跳 HTTPS，反代到 edge，不缓冲（`flush_interval -1`），并加上 HSTS、`nosniff`、禁止被嵌入框架（`X-Frame-Options` 与 CSP `frame-ancestors`）和 `Referrer-Policy`；api 以 `-secure-cookies`（`REA_SECURE_COOKIES=true`）给属主 cookie 加 `Secure`——TLS 在 Caddy 终止，api 自己看不到 TLS，不开这个开关 cookie 会在明文 HTTP 上发出；edge 不再发布到宿主。api 信 edge 与 Caddy 两个固定地址（`REA_EDGE_ADDRESS`、`REA_FRONT_PROXY_ADDRESS`） |
| 沙箱 | gVisor `runsc`（systrap，`--network=sandbox`）。gVisor 的网络栈到不了 Docker 内置 DNS，所以 `rea-sandbox` 用固定网段、egress-proxy 用固定地址（`REA_EGRESS_ADDRESS`，默认 172.30.251.10），worker 按地址把代理交给沙箱；模型域名由代理解析 |
| 设置与密钥 | 非机密在 `deploy/prod.env`（每日额度 $2.00、不设累计上限、并发各 1、`REA_SITE_INDEXABLE=1`：2026-11-30 由用户决定对搜索引擎与链接预览全部开放，`/robots.txt` 只挡 `/api/`、`/mine`、`/compare`；不设时整站禁止，X 等链接预览也会因此没有卡片）；机密在机器上的 `/etc/rea/secrets.env`（root 0600：`ZENMUX_API_KEY`、生产自己的 `REA_KEY_SEAL_SECRET`）；备份密钥在 `/etc/rea/backup.env`，只给备份用，必须在机器之外另存一份 |
| 发布与回滚 | 没有镜像仓库：`tools/deploy.sh [commit]` 把该 commit 的 `git archive` 放到 `/srv/rea/releases/<commit>`，在机器上构建、镜像按 commit 打 tag，`up --wait`，`/srv/rea/current` 指向它，保留最近 5 个版本。回滚就是对上一个 commit 再跑一次（镜像还在，不用重建）。容器 `restart: unless-stopped`，随 Docker 开机自启 |
| 运维入口 | `rea-compose`（生产项目 `rea-prod` 的 compose）：`rea-compose logs worker`、`rea-compose exec api /usr/local/bin/server stats -db /data/app.db` 等 |
| 备份 | `rea-backup.timer` 每小时：加密快照写到 `/srv/rea/data/backups/`，账本一起拷，各留 48 份。异地存放还没做（见 `docs/progress.md` 待确认）。恢复演练：`server recover` 可以解到旁边的目录，不必停服务 |
| 监控 | `rea-watch.timer` 每 5 分钟检查指标、磁盘、服务与备份，告警写 journal（`journalctl -t rea-watch`），装了 `/usr/local/bin/rea-notify` 时同时调用 |
| 验收 | 上线前在这台机器上 `tools/e2e.sh`、`tools/e2e-byok.sh --parallel` 以 runsc 通过；上线后 `tools/e2e-live.sh` 只走公网接口通过。验收脚本（项目 `rea-anything`）与生产共用 `rea-sandbox` 网络，在这台机器上跑之前要先 `rea-compose down` |

与下面原方案的出入：没有 Cloudflare（所以没有边缘缓存，也不需要下架时清缓存，源站 IP 是公开的）；在生产机上构建镜像，没有「只拉取不构建」；只有一台机器，runner 逃逸能碰到数据库与上传文件（原方案一的代价）。

## 远程沙箱（M37）

设计与取舍见 `docs/remote-executor.md`。部署上要知道的：

- contabo：worker 打开网关（`REA_EXECUTOR_LISTEN`），端口只发布在 Tailscale 地址 `REA_EXECUTOR_BIND`（`deploy/compose.prod.yaml`；Docker 发布的端口不经过 ufw，测试断言除 Caddy 的 80/443 外所有发布端口都带地址）。令牌 `REA_EXECUTOR_TOKEN` 在 `/etc/rea/secrets.env`，只给 worker；api 只拿由它派生的样本密钥 `REA_EXECUTOR_SAMPLE_KEY`（同一个文件，换令牌时一起换：`printf 'rea sample link\n%s' "$REA_EXECUTOR_TOKEN" | sha256sum | cut -d' ' -f1`）。`REA_RUNNER_DIGEST` 由 `tools/deploy.sh` 按发布的提交算出写进 `release.env`，网关只接受 runner 摘要相同的 executor。`REA_REMOTE_LANES` 是远程通道数，只在 executor 在线时打开；它也传给 api 的 `-remote-lanes`，排队估计把它算进平台通道。2026-11-30 起生产 `REA_CONCURRENCY=0`：平台密钥的分析只在 Mac 上跑，Mac 离线时排队等待，不退回 contabo（见 `docs/remote-executor.md`）。
- Mac：`tools/executor-up.sh`，配置 `~/.config/rea/executor.env`（0600）：`ZENMUX_API_KEY`、`REA_EXECUTOR_TOKEN`、`REA_EXECUTOR_NAME`、`REA_EXECUTOR_CONNECT=http://100.97.183.100:8470`、`REA_EXECUTOR_SAMPLES`（绝对路径，Docker Desktop 能共享的目录；脚本把它设成 0711，别的本地账户列不出正在分析的样本）、`REA_EXECUTOR_LANES`。脚本要求 runner 相关目录没有未提交改动，按 HEAD 的摘要构建 `rea-runner:executor`。**两边必须是同一个提交**：先 `tools/deploy.sh`，再在同一个提交上 `tools/executor-up.sh`，否则网关以 409 拒绝注册（executor 日志里能看到），任务全部留在 contabo 本地跑。
- 开机：Mac 上的容器 `restart: unless-stopped`，随 Docker Desktop 起来；Mac 睡眠时 executor 离线，远程通道自动关闭。
- 查看：contabo 的 worker 日志里有 `executor mac joined` / `handed to executor` / `lost the run`；生产账本里远程跑的行带 `executor` 字段。`server stats` 的 `platform key` 与 `platform lanes open` 两行给出平台密钥是否暂停、开着几条平台通道；平台密钥被拒或没额度时 worker 日志有 `ALERT platform key paused`，恢复时有 `the platform key answered again`（见 `docs/design.md`「平台密钥暂停与分析机离线」）。

## 现状与上线之间的差距

本地 `compose.yaml` 已经能跑完全流程（`tools/e2e.sh`），但它不能直接搬上生产，差在四处：

| 差距 | 本地 | 生产需要 |
| --- | --- | --- |
| 沙箱隔离 | runc + 加固（只读根、非 root、无能力、断网） | gVisor（runsc）。上传文件可能是针对 Ghidra/JADX 解析器构造的，runc 下解析器被打穿就是宿主内核面 |
| Docker 控制面 | socket-proxy 放开 `CONTAINERS` + `POST` | worker 被攻破等于能起任意容器。生产上沙箱机器只跑沙箱，且不放任何别的服务和密钥 |
| 对外入口 | `edge` 监听 `127.0.0.1:3000`，`/api/` 直达 api，其余给 web | 前面再加 TLS 与 Cloudflare；edge 本身可以原样用 |
| 数据 | 本地目录；`tools/backup.sh` 手动跑 | 定时备份与异地存放、监控抓取 `/metrics`、磁盘水位告警 |

## 拓扑

两台机器，职责分开。AGENTS.md 的约束是沙箱不与其他生产服务混部。

```
用户 ── Cloudflare ── [A 应用机] web + api + SQLite + 上传文件
                          │  内网（WireGuard 或云厂商私网）
                      [B 沙箱机] worker + socket-proxy + egress-proxy + runner(runsc)
```

- **A 应用机**：web、api、SQLite、上传文件。对公网只开 443（只接受 Cloudflare 的回源地址）。
- **B 沙箱机**：worker、socket-proxy、egress-proxy、runner。不开任何公网入站端口，出站只有 egress-proxy 能到 `zenmux.ai:443`。
- **共享状态**：worker 需要读写 SQLite 和读样本。两个做法：
  - 方案一（推荐，MVP）：A、B 合成一台专用机器，这台机器只跑本项目。满足"不与其他生产服务混部"，省掉跨机共享。代价是 runner 逃逸后能碰到数据库和所有上传文件。
  - 方案二：真正分两台。worker 留在 A，经内网 TLS 访问 B 上的 Docker API（客户端证书），样本通过只读 NFS 或在任务开始时推到 B。逃逸只影响 B，B 上没有数据库和密钥。需要改 worker：样本分发、`-docker-host` 走 mTLS。工作量约 2–3 天。

  先用方案一上线、公开范围扩大前切到方案二，是比较稳的顺序。

`hetzner3` 上有别的生产服务，不用它。

## 机器选型

第二阶段之后的实测（都在 macOS Docker Desktop 上，runc）：小样本 1–3 分钟；20MB 的 Mach-O 要十几到二十几分钟，Ghidra 启动加导入就占掉大半；244MB 的 Electron 压缩包跑通过一次。runner 镜像 3.25GB。gVisor 下 I/O 密集的反编译会更慢，按 1.5–2 倍估。

每个并发任务要留的资源：

| 资源 | 一个任务最多占 | 来源 |
| --- | --- | --- |
| 内存 | 6GB | 原生程序最高一档的容器内存上限 |
| 临时磁盘 | 2GB | 压缩包解到 `/scratch` 匿名卷，`unpack` 按写出的字节数封顶；卷随容器删除 |
| 墙钟 | 60 分钟 | 原生程序最高一档；APK 最高 30 分钟 |

另外，上传目录要放得下「上传上限 × 6 小时内的上传数」，分片上传中的临时文件也在这里；api 在剩余空间低于 `REA_MIN_FREE_BYTES`（默认 2GB）时拒绝新上传（507）。

磁盘不会被刷满的几道闸：
- 水位按「已承诺」算：剩余空间先减去正在写入的直传（按上传上限算）与所有未完成分片上传还没传完的字节，再减本次要写的，低于 `REA_MIN_FREE_BYTES` 就拒绝（507）。多个地址同时开会话、各自都「刚好放得下」的情况因此不会叠加越线；分片写入时自己的承诺算在自己名下，只在磁盘被别的东西占掉时才暂停（客户端按 5xx 重试续传）。
- 过期：分析完成的任务，样本在完成时就到期（下一次清理即删）；失败、超时、超预算的留到原定到期（默认 6 小时）以便重试；未完成的分片会话 1 小时后删除。
- 崩溃残留：worker 每分钟顺带清掉上传目录里一小时以上没动过、又没有记录认领的文件（写到一半的 `incoming-*`、没有会话的 `part-*`、没有有效上传记录的样本）；不认识的文件名不碰。
- 沙箱残留：worker 启动时及此后每 10 分钟删掉带 `app=rea-anything` 标签、且属于本库中不在运行的任务的容器，连同它的 `/scratch` 匿名卷（每个最多 2GB）。worker 被重启时正在跑的容器原本会一直留着，`live-restore` 下还会继续跑。别的部署的容器（任务不在本库）不碰。
- 日志与备份：Docker 日志轮转（`deploy/host/daemon.json`，20MB × 5）；备份保留最近 48 份；`rea-watch` 在磁盘 85%、上传盘低于两倍水位、备份目录超过 `REA_BACKUP_WARN_BYTES`（默认 10GB）时告警。

| 用途 | 规格 | 说明 |
| --- | --- | --- |
| 方案一（单机），只有平台通道 | 4 vCPU / 16GB / 160GB SSD，x86_64 | `REA_BYOK_CONCURRENCY=0`。6GB 给沙箱，其余给 web/api、Docker 与页缓存。8GB 的机器跑最高一档会很紧 |
| 方案一，平台 1 + 自带密钥 1（compose 默认） | 8 vCPU / 32GB / 240GB | 两个沙箱同时跑最高一档共 12GB；平台通道加到 2 时（`REA_CONCURRENCY=2`）再加 6GB |
| 方案二 A 机 | 2 vCPU / 4GB / 80GB | 磁盘主要给上传文件 |
| 方案二 B 机 | 4 vCPU / 16GB / 80GB | 每加一个并发加 6GB 内存、2GB 磁盘 |

- 价格没有重新核对，下单前看厂商页面。
- Docker 自己的数据盘（镜像、匿名卷）和上传目录最好不在同一个分区：api 只看上传目录所在分区的水位，看不到 Docker 那边。

- 选 x86_64：Ghidra 官方包自带 amd64 原生反编译器，镜像不用自己编译；gVisor 对 amd64 支持最成熟。
- gVisor 不需要嵌套虚拟化（用 systrap 平台），普通云主机就行。Firecracker 需要 KVM，普通 VPS 多半没有，所以不选。

## gVisor

1. 安装 `runsc`，在 `/etc/docker/daemon.json` 注册 runtime：
   ```json
   {"runtimes": {"runsc": {"path": "/usr/local/bin/runsc", "runtimeArgs": ["--platform=systrap", "--network=sandbox"]}}}
   ```
2. compose 里设 `REA_RUNNER_RUNTIME=runsc`（worker 的 `-runtime` 已经支持，本地留空用 runc）。
3. 上线前必须在目标机器上重跑的验证，本地都没法替代：
   - `tools/e2e.sh` 在 runsc 下通过，记录耗时（预期变慢，可能要调 `-timeout`）。
   - dsh 的原生绑定、Ghidra 的原生反编译器、JADX 在 runsc 下都能加载。
   - Linux 下 bind mount 的属主：api/worker 以 uid 65532 写 `/data`，runner 以 uid 10001 读样本（目前靠目录 0700 + 文件 0644，只在 macOS Docker Desktop 上验证过）。
   - 出网白名单在 runsc 的网络栈下依然生效。

## 域名与 Cloudflare

- 域名走 Cloudflare 代理（橙云），源站只接受 Cloudflare IP 段，TLS 用 Origin Certificate，模式 Full (strict)。
- 缓存规则：

  | 路径 | 策略 |
  | --- | --- |
  | `/_next/static/*` | 长缓存（文件名带哈希） |
  | `/jobs/*/report`、`/jobs/*/report/opengraph-image` | 仅当响应是公开报告时缓存，边缘 TTL 5 分钟 |
  | `/api/*`、`/jobs/*`（实时页）、`/mine` | 不缓存 |

- 公开报告页的缓存有三个前提，第 1、3 个代码里已做，第 2 个上线前要补：
  1. （已做）缓存头由 `web/src/proxy.ts` 统一决定：对 `/jobs/{id}/report` 及其分享图，先不带任何凭证去问 api——匿名能读到且是公开的，响应带 `Cache-Control: public, s-maxage=300`，否则带 `private, no-store`。`/api/*` 的 JSON 一律 `private, no-store`。
  2. （未做）下架和取消公开时调 Cloudflare API 清掉对应 URL。否则下架后边缘最多还会再吐 5 分钟。
  3. （已做）可缓存的页面不含属主信息：公开报告的 HTML 永远按匿名视角渲染（不带文件名、不带「仅自己 / 公开」和删除按钮），属主的控件由浏览器再请求一次 `/api/jobs/{id}` 后补上。所以缓存键不需要带 `rea_owner` cookie，属主拿到边缘缓存的页面也能正常操作。`x-rea-view` 请求头由 proxy 每次覆盖，客户端伪造无效。
- SSE（`/api/jobs/{id}/events`）经 Cloudflare 可以用，但要确认不被缓冲。Cloudflare 对空闲连接 100 秒断开，现有事件流每 15 秒发一次心跳，够用。
- 上传不再经过 Next：`edge` 把 `/api/` 的请求边收边转给 api，不缓冲。在 edge 前面再加的任何一层（Caddy、nginx）也必须关掉请求体缓冲，并把请求体上限放到 32MB 以上。
- 按链接取文件（`REA_LINK_FETCH`，compose 里默认开；api 的 `-link-fetch`）：用户给一个文件的 https 下载链接（2026-11-30 起不限于 GitHub），api 自己去取。这要求 **api 所在的机器能出网访问公网的 443**（内网与保留地址在连接时拒绝）；不想给 api 出网就把它关掉，网页上的输入框会随之消失。请求是同步的：服务器取完文件才回复，而 Cloudflare 对 100 秒内没有响应的请求会断开，所以经 Cloudflare 时它只适合服务器在 100 秒内取得完的文件（本机实测 118MB 用了 8 秒）；超时上限 `-link-timeout` 默认 10 分钟，同时下载数 `-link-concurrency` 默认 2。
- 上传上限默认 500MB（`REA_MAX_UPLOAD_BYTES`）。浏览器对大文件走分片上传（`/api/uploads/sessions`，每片 32MB，可续传，会话 1 小时过期），所以 Cloudflare 免费版单请求 100MB 的限制不再卡住产品上限。不走分片的单次上传（`POST /api/uploads`，脚本和小文件用）仍受那 100MB 限制。
- 限流：应用层已有（每属主同时 1 个、每天 3 个（`-owner-daily`，生产 2026-11-30 调到 20），每 IP 每小时 10 个，平台额度的任务每 IP 每天 20 个（`-ip-platform-daily`，生产 2026-11-30 由 5 调到 20，不论带的是哪个属主令牌、带不带令牌），队列上限 50）。Cloudflare 再加一层对 `POST /api/uploads` 的速率规则。客户端 IP 的取法：最外层是 `edge`（Go 反向代理），它把自己看到的对端地址追加到 `X-Forwarded-For` 末尾，`/api/` 的请求不经过 Next 直接到 api；api 只在 TCP 对端属于 `-trusted-proxies` 时才读 `-trusted-ip-header`（默认 `X-Forwarded-For`），从右往左跳过可信代理，取第一个不可信地址。compose 里可信代理只有 edge 的固定地址（`REA_EDGE_ADDRESS`），不是整个网段——网关也在网段里，信任整段会让伪造的头生效。生产上在 edge 前面每加一层代理（Caddy、Cloudflare），都要把它的出口地址或网段加进 `-trusted-proxies`，否则所有人会共用那层代理的 IP。
- 分享图里的中文字形要从 web 服务器访问 Google Fonts；生产上改成把字体文件打进镜像，去掉这条出网依赖。

## 密钥与配置

| 密钥 | 放在哪 | 说明 |
| --- | --- | --- |
| `ZENMUX_API_KEY` | 只在 worker 所在机器的环境文件（0600，root） | 给它单独建一个 key，设月度额度上限 |
| `REA_KEY_SEAL_SECRET` | api 与 worker | 32 字节随机数，封存用户自带密钥。轮换会让排队中的 BYOK 任务失败，可接受 |
| `REA_BACKUP_KEY` | 只在跑备份的地方，不放进服务的环境 | 64 位十六进制（32 字节）。只从环境变量读。**丢了备份就打不开**，要在机器之外另存一份 |
| Cloudflare API token | api（清缓存用） | 权限只给单个 zone 的 Cache Purge |

- 原生程序的时长与内存按上传文件大小分三档（`server/internal/profile`）：8MB 以内 25 分钟 / 4GB，40MB 以内 45 分钟 / 6GB，再大 60 分钟 / 6GB。APK 的时长分三档：4MB 以内 10 分钟，40MB 以内 20 分钟，再大 30 分钟；内存一律 6GB，其中 JADX 的堆固定 4GB（`runner/profiles/apk/tools.patch.yml` 的 `REA_JADX_HEAP_MIB`）。不设时 JVM 只取容器的四分之一，4GB 的容器只给 1GB，几十个 dex 的大应用在读清单那一步就会堆溢出；4GB 堆之外留 2GB 给 JVM 的堆外开销、rea 与 dsh（实测 95MB、1.7 万类的 APK 整个容器峰值 1.5GB）。几十万个类的超大应用（例如 40 个 dex、29 万类）4GB 仍然不够。
- 并发分两种通道。平台通道数由 `REA_CONCURRENCY` 定（worker 的 `-concurrency`、api 的 `-worker-lanes`），默认 1；自带密钥通道数由 `REA_BYOK_CONCURRENCY` 定（worker 的 `-byok-concurrency`、api 的 `-byok-lanes`），compose 里默认 1。api 那两个只用来估排队时间，要与 worker 的取值一致。自带密钥通道只跑用户自己密钥的任务，所以平台的花费与平台并发不因它变多；平台通道没有平台任务可做时也会领自带密钥的任务。同一个属主同时只有一个自带密钥任务在跑。沙箱机器的内存按最高一档（6GB）乘以两种通道数之和来留。
- 接受哪些格式由 `REA_ACCEPT` 定，api 启动时拒绝没有分析配置的类型。`/formats` 页面与 `GET /api/formats` 按这个设置如实显示支持程度。
- 生产的费用上限：单次 `$0.50` 不变；worker 的 `-daily-limit`（默认 `$5.00`）按 UTC 自然日重置，只统计平台密钥的账本，当天用完后新任务以 `budget_exceeded` 结束并提示明天再试。`-total-limit` 是整本账的累计上限，默认 0（关闭），生产不设；compose 里默认仍是开发期的 `$5.00`（`REA_TOTAL_LIMIT_USD`），上线时设成 0 并用 `REA_DAILY_LIMIT_USD` 定每日额度。账本只追加，不随日期清空。
- 密钥不进仓库、不进镜像、不进日志。

## 备份与数据保留

- SQLite：`tools/backup.sh` 对数据库做在线快照（不用停服务）并加密，写到 `$REA_DATA_DIR/backups/app-<UTC 时间>.db.enc`。加密分块带认证，截断、调换、追加、改动都会在恢复时被发现。数据库里有私有报告，所以只存加密后的文件。
- 恢复：`tools/restore.sh <备份文件>`。它要求整套服务已停，把现有的库挪到 `before-restore-<时间>/`，解密并做完整性检查后才放到位，失败时把原库放回。
- **脚本没有做的，要在部署时补**：定时（建议每小时一次，cron 或 systemd timer）；把备份传到异地；保留策略（建议 30 天，本机只留最近几份——备份目录和数据库在同一块盘上）。
- 花费账本 `spend.jsonl` 与 `user-spend.jsonl` **不在备份里**，要另外拷。丢了账本不影响已有结果，但每日额度会从零算起。
- 上传文件：不备份。它们 6 小时后就该删，备份反而延长了保留期。
- 恢复演练：在本机做过一次（备份 → 恢复 → 行数一致 → 在恢复出来的库上 `tools/e2e.sh` 通过）。上线前要在目标机器上再做一次。
- 用户删除或下架的内容会在备份里再留最多 30 天，隐私政策里要写明（草案已写）。

## 监控与告警

api 在单独的监听地址上提供 Prometheus 文本格式的 `/metrics`（`-metrics-addr`，compose 里是容器内的 9090，没有映射到宿主）。它没有鉴权，只能让内网的采集器访问，不能经 edge 或 Cloudflare 暴露。

| 指标 | 建议的告警 |
| --- | --- |
| `rea_upload_disk_free_bytes` | 低于 `REA_MIN_FREE_BYTES` 的两倍时告警；到 `REA_MIN_FREE_BYTES` 时 api 已经在拒绝上传 |
| `rea_queue_depth`、`rea_oldest_queued_seconds` | 最老的排队任务等了超过一小时 |
| `rea_running_jobs` | 长时间等于并发数且队列在涨 |
| `rea_spend_today_usd_platform`、`rea_spend_today_usd_user` | 平台密钥当日花费到每日额度的 80% |
| `rea_oldest_upload_seconds` | 超过 7 小时说明过期清理没在跑（文件保留 6 小时） |
| `rea_stored_uploads`、`rea_stored_upload_bytes`、`rea_open_upload_sessions` | 看趋势 |

`/metrics` 看不到的，要用主机层面的监控补：

- Docker 数据盘的水位（镜像与 `/scratch` 匿名卷在那里）。
- 容器是否在重启、worker 是否活着。
- 备份是否按时产生。

不接监控时可以直接看：`server jobs [-status failed] [-limit N]` 列出最近的任务与失败原因，`server stats` 给出队列、当日花费、存储与按状态 / 类型 / 密钥来源的汇总。两个命令直接读数据库文件，不显示文件名和报告内容。

另外：
- 举报：只走邮件（hello@wqu.guru），报告页的入口是预填了报告链接的 `mailto:`。要确认这个邮箱的新邮件有及时提醒，否则下架通道形同虚设。

## 发布与回滚

- 镜像在 CI 或本地构建，按 git commit 打 tag，推到私有镜像仓库；服务器只拉取，不在生产机上构建。
- runner 镜像单独发布（大、变动少）。
- 回滚：compose 里的镜像 tag 改回上一个 commit。数据库 schema 目前只增不改，回滚安全；以后有破坏性迁移要先备份。
- CI 的工作流在仓库里，但只能手动触发（账单问题），而且一次都没在 GitHub 的机器上跑过。上线前要么给它加上 `push` / `pull_request` 触发并跑通一次，要么约定发布前本地跑 `tools/check.sh`、`tools/e2e.sh`、`tools/e2e-formats.sh`。
- 运维命令在 api 镜像里：`server takedown -job <id>` / `server restore -job <id>`（下架与撤销）、`server jobs`、`server stats`、`server backup` / `server recover`（后两个由 `tools/backup.sh`、`tools/restore.sh` 包着用）。
- 从没有「出处」的版本升级上来（M18 之前）：升级后跑一次 `server origins`，给库里已有的证据补上出处；重复运行无害。以后归一规则有改动时用 `server origins -all` 重算。不跑也不影响分析与读取，只是旧报告的证据图内圈是空的。

## 上线前必须补的代码

按重要性排：

1. 下架时清 Cloudflare 缓存（缓存头已做）。
2. 分享图字体本地化。
3. 条款、隐私政策、举报流程页面（草案在 `docs/legal/`，现有 `/terms` 页是更早的简版）。
4. 在目标 Linux 机器上以 runsc 跑通 `tools/e2e.sh`、`tools/e2e-formats.sh`、`tools/e2e-byok.sh`。`/scratch` 匿名卷在 runsc 下的属主与写入也要在那里确认。
5. 定时备份、异地存放与保留策略（见上）。

已经做完、不再列在这里的：真实客户端 IP、按天重置的费用额度、撤销下架、属主删除、公开报告的缓存头（M7）；举报改走 GitHub Issues（M8）；上传绕开 Next、分片续传、磁盘水位拒绝、并发设置（M14）；监控指标、加密备份与恢复、运维命令、自带密钥的真实运行（M15）。

## 上线时要知道的局限

这些不是待办，是现在的系统就是这样，公开之前应该心里有数：

- **「没有发现」不等于没有**。结果只反映静态工具看到的东西。验收样本里出现过一次：代码里明明设置了开机自启，报告却写「没有发现开机自启」，因为工具没有抽出这条事实。页面上的免责说明要覆盖到这一点。
- **同一个文件两次分析的结果不完全一样**，深浅也有差别；版本对比因此只能当参考。
- **有一次原因不明的沙箱失败**（macOS 样本，退出码 1，重跑通过，离线复现不了）。失败的任务可以一键重试；诊断信息现在保留输出的末尾。
- **`/scratch` 卷没有文件系统级的大小限制，也不带 noexec**，靠 `unpack` 按写出的字节数封顶，且沙箱里没有任何东西会执行样本目录里的文件。
- **脱敏是按规则匹配的**：规则认得的形态（常见云厂商密钥、令牌、私钥、内网地址、邮箱、手机号等）会被抹掉，不认得的形态会原样留下。公开之前属主能看到自己的结果，这是最后一道人工检查。
- **只接受一部分格式的完整分析**：dmg、msi、7z、aab、NSIS、Inno Setup 认得出但不分析，上传时会说明原因；加密的 iOS 程序只读包信息，不反编译。

## 分阶段

1. **内测**：方案一单机，不放进搜索引擎（不设 `REA_SITE_INDEXABLE`，`/robots.txt` 整站禁止收录；2026-11-30 起已设为 1，对搜索引擎开放），公开广场关闭，只发链接给认识的人。
2. **小范围公开**：补完上面 1–5，开放公开广场。
3. **扩大**：切方案二，按队列等待时长加并发或加 B 机。

## 待你决定

1. 拓扑：先单机（方案一），还是直接两台（方案二）。推荐先单机。
2. 机器在哪家买、哪个区域。推荐 Hetzner 的 x86 云主机；区域影响到 ZenMux 的延迟和适用的数据保护法规。
3. 域名。
4. 运营主体与联系邮箱：条款、隐私政策、举报流程里都留了占位，没有这个不能上线。
5. 仓库公开与 GitHub 设置：打开 Private vulnerability reporting（平台自身的漏洞走它）；web 的 `SOURCE_URL` 设成仓库地址，页脚的「本站源代码」指向它。仓库在 GitHub 上时，顶栏的 Star 按钮、报告页末尾与排队页的开源卡片也用它：web 的 `/stars` 在服务端匿名请求 `api.github.com/repos/<owner>/<repo>` 取 star 数（3 秒超时，成功缓存 15 分钟、失败 2 分钟，响应带 `s-maxage=600` 供 CDN 缓存），访客浏览器不直连 GitHub；取不到时按钮照常显示、只是不带数字。
6. 生产的每日或每月模型额度、并发数（决定机器内存）、上传上限。
7. 是否启用 CI（工作流已就绪，只差触发条件）。
8. `docs/progress.md`「待确认」里还没答复的项。
