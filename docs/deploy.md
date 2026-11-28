# 上线方案（草案，待确认）

本文只是方案，没有执行任何一步：没有买机器、没有改 DNS、没有对外部署。每个需要你拍板的地方都列在最后的「待你决定」。

## 现状与上线之间的差距

本地 `compose.yaml` 已经能跑完全流程（`tools/e2e.sh`），但它不能直接搬上生产，差在四处：

| 差距 | 本地 | 生产需要 |
| --- | --- | --- |
| 沙箱隔离 | runc + 加固（只读根、非 root、无能力、断网） | gVisor（runsc）。上传文件可能是针对 Ghidra/JADX 解析器构造的，runc 下解析器被打穿就是宿主内核面 |
| Docker 控制面 | socket-proxy 放开 `CONTAINERS` + `POST` | worker 被攻破等于能起任意容器。生产上沙箱机器只跑沙箱，且不放任何别的服务和密钥 |
| 对外入口 | `127.0.0.1:3000` | TLS、Cloudflare、限流、上传大小限制 |
| 数据 | 本地目录 | 备份、过期清理的监控、磁盘水位告警 |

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

单次分析的实测：Ghidra/JADX 峰值内存约 2–3GB，墙钟 1–3 分钟，runner 镜像 3.2GB。gVisor 下 I/O 密集的反编译会慢，按 1.5–2 倍估。

| 用途 | 规格 | 说明 |
| --- | --- | --- |
| 方案一（单机） | 4 vCPU / 8GB / 80GB SSD，x86_64 | 并发 1 个分析，留余量给 web/api。Hetzner CX32 或同级，约 €7–8/月 |
| 方案二 A 机 | 2 vCPU / 4GB / 40GB | 约 €4–5/月 |
| 方案二 B 机 | 4 vCPU / 8GB / 40GB | 约 €7–8/月 |

- 选 x86_64：Ghidra 官方包自带 amd64 原生反编译器，镜像不用自己编译；gVisor 对 amd64 支持最成熟。
- gVisor 不需要嵌套虚拟化（用 systrap 平台），普通云主机就行。Firecracker 需要 KVM，普通 VPS 多半没有，所以不选。
- 价格是写文档时的量级，下单前以厂商页面为准。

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
- 上传目前经过 Next 的转发，Next 会把请求体整个缓冲在内存里，默认超过 10MB 就截断（表现为 500）。`web/next.config.ts` 已把上限提到 128MB，代价是每个进行中的上传占 web 进程一份等大的内存。生产上应让边缘代理把 `/api/*` 直接转给 api，不经过 web；M14 把上限提到 500MB 之前必须这样做。
- 上传上限 100MB，Cloudflare 免费版单请求上限正好 100MB，没有余量。要么把产品上限定在 95MB，要么上传走不经代理的子域名（会暴露源站 IP，不推荐）。
- 限流：应用层已有（每属主同时 1 个、每天 3 个，每 IP 每小时 10 个，队列上限 50）。Cloudflare 再加一层对 `POST /api/uploads` 的速率规则。客户端 IP 的取法：web 以 `--import ./forwarded.mjs` 启动，把自己看到的对端地址追加到 `X-Forwarded-For` 末尾（Next 的转发本身不追加，客户端自带的值会原样透传）；api 只在 TCP 对端属于 `-trusted-proxies` 时才读 `-trusted-ip-header`（默认 `X-Forwarded-For`），从右往左跳过可信代理，取第一个不可信地址。compose 里可信代理只有 web 的固定地址（`REA_WEB_ADDRESS`），不是整个网段——网关也在网段里，信任整段会让伪造的头生效。生产上在 web 前面每加一层代理（Caddy、Cloudflare），都要把它的出口地址或网段加进 `-trusted-proxies`，否则所有人会共用那层代理的 IP。
- 分享图里的中文字形要从 web 服务器访问 Google Fonts；生产上改成把字体文件打进镜像，去掉这条出网依赖。

## 密钥与配置

| 密钥 | 放在哪 | 说明 |
| --- | --- | --- |
| `ZENMUX_API_KEY` | 只在 worker 所在机器的环境文件（0600，root） | 给它单独建一个 key，设月度额度上限 |
| `REA_KEY_SEAL_SECRET` | api 与 worker | 32 字节随机数，封存用户自带密钥。轮换会让排队中的 BYOK 任务失败，可接受 |
| Cloudflare API token | api（清缓存用） | 权限只给单个 zone 的 Cache Purge |

- 原生程序的时长与内存按上传文件大小分三档（`server/internal/profile`）：8MB 以内 25 分钟 / 4GB，40MB 以内 45 分钟 / 6GB，再大 60 分钟 / 6GB。沙箱机器的内存要按最高一档乘以并发数来留；一个 worker 同时只跑一个任务。
- 生产的费用上限：单次 `$0.50` 不变；worker 的 `-daily-limit`（默认 `$5.00`）按 UTC 自然日重置，只统计平台密钥的账本，当天用完后新任务以 `budget_exceeded` 结束并提示明天再试。`-total-limit` 是整本账的累计上限，默认 0（关闭），生产不设；compose 里默认仍是开发期的 `$2.00`（`REA_TOTAL_LIMIT_USD`），上线时设成 0 并用 `REA_DAILY_LIMIT_USD` 定每日额度。账本只追加，不随日期清空。
- 密钥不进仓库、不进镜像、不进日志。

## 备份与数据保留

- SQLite：每小时 `sqlite3 app.db ".backup"` 到本机，每天一份加密后传到异地对象存储，保留 30 天。数据库里有私有报告，备份必须加密。
- 上传文件：不备份。它们 24 小时后就该删，备份反而延长了保留期。
- 花费账本 `spend.jsonl`：随数据库一起备份。
- 恢复演练：上线前做一次从备份恢复并跑 `tools/e2e.sh`。
- 用户删除或下架的内容会在备份里再留最多 30 天，隐私政策里要写明（草案已写）。

## 监控与告警

最少要有：

- 磁盘水位（这次本地开发就是磁盘写满停的）：70% 告警，85% 停止接受上传。
- 队列深度与最老任务的等待时长。
- 当日模型花费，接近额度时告警。
- 过期清理是否在跑（最老上传文件的年龄不应超过 25 小时）。
- 举报：走 GitHub Issues，通知靠 GitHub。要确认维护者的通知是开着的，`report` 标签的 issue 能被及时看到，否则下架通道形同虚设。

## 发布与回滚

- 镜像在 CI 或本地构建，按 git commit 打 tag，推到私有镜像仓库；服务器只拉取，不在生产机上构建。
- runner 镜像单独发布（大、变动少）。
- 回滚：compose 里的镜像 tag 改回上一个 commit。数据库 schema 目前只增不改，回滚安全；以后有破坏性迁移要先备份。
- CI 现在是停用的（账单问题），上线前要么恢复，要么约定发布前本地跑 `tools/check.sh` 和 `tools/e2e.sh`。

## 上线前必须补的代码

按重要性排：

1. 下架时清 Cloudflare 缓存（缓存头已做）。
2. 分享图字体本地化。
3. 条款、隐私政策、举报流程页面（草案在 `docs/legal/`，现有 `/terms` 页是更早的简版）。
4. BYOK 在真实环境跑一次（目前只有单元测试）。
5. 在目标 Linux 机器上以 runsc 跑通 `tools/e2e.sh`。

已经做完、不再列在这里的：真实客户端 IP、按天重置的费用额度、撤销下架、属主删除、公开报告的缓存头（M7）；举报改走 GitHub Issues（M8）。

## 分阶段

1. **内测**：方案一单机，不放进搜索引擎（`noindex`），公开广场关闭，只发链接给认识的人。
2. **小范围公开**：补完上面 1–5，开放公开广场。
3. **扩大**：切方案二，按队列等待时长加并发或加 B 机。

## 待你决定

1. 拓扑：先单机（方案一），还是直接两台（方案二）。推荐先单机。
2. 机器在哪家买、哪个区域。推荐 Hetzner 的 x86 云主机；区域影响到 ZenMux 的延迟和适用的数据保护法规。
3. 域名。
4. 运营主体与联系邮箱：条款、隐私政策、举报流程里都留了占位，没有这个不能上线。
5. 仓库公开与 GitHub 设置：举报入口依赖公开的仓库、Private vulnerability reporting 和 `report` 标签；web 的 `REPORT_URL` 设成仓库地址。
6. 生产的每日或每月模型额度。
7. 是否恢复 CI。
8. `docs/progress.md`「待确认」里还没答复的项。
