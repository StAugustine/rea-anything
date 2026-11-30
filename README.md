<p align="center">
  <img src="web/src/app/icon.svg" width="96" height="96" alt="rea anything 图标">
</p>

<h1 align="center">rea anything</h1>

<p align="center">拖进来一个应用，几分钟后得到一张地图：它由哪些部分组成、连到哪里、要了哪些权限、哪里值得注意。只读，不运行。</p>

<p align="center"><a href="README.md">简体中文</a> · <a href="README.en.md">English</a></p>

<p align="center">
  <a href="https://x.com/wquguru"><img src="https://img.shields.io/badge/Follow-@wquguru-000000?style=for-the-badge&logo=x&logoColor=white" alt="在 X 上关注 @wquguru" height="32"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-Apache--2.0-15171C?style=for-the-badge" alt="Apache-2.0 许可证" height="32"></a>
</p>

<p align="center">⭐ 觉得有用就点个 Star，让更多做安全研究和学习逆向的人找到它。</p>

![分析页：左边筛选，中间是证据图，右边是当前状态与最近的发现](docs/screenshots/analysis.png)

平台在一次性的沙箱里用 [rea](https://github.com/morluto/rea)（Ghidra + JADX）和 DeepSeek 模型对上传的文件做**静态分析**，发现实时出现在地图上，结果默认只有上传者能看，可以选择公开分享。仅供学习与安全研究参考。

## 跑一次要多久、花多少钱

下面每行是一次真实运行（2026-11-28 至 29，DeepSeek V4.1 Flash 经 ZenMux，平台默认配置），导出在 [`web/fixtures/jobs/`](web/fixtures/jobs/)。每种格式只跑了一次，不是统计结果；单次分析有 $0.50 的硬上限。

| 样本 | 格式 | 大小 | 发现 | 耗时 | 花费 |
| --- | --- | --- | --- | --- | --- |
| Level（F-Droid 上的水平仪） | APK | 1.3 MB | 19 | 2.0 分钟 | $0.020 |
| iSH | IPA | 4.0 MB | 22 | 7.0 分钟 | $0.024 |
| jq 1.7.1 | PE（Windows） | 0.9 MB | 18 | 3.1 分钟 | $0.027 |
| jq | Mach-O（macOS） | 1.6 MB | 13 | 1.6 分钟 | $0.012 |
| jq | ELF（Linux） | 2.2 MB | 15 | 6.0 分钟 | $0.016 |
| hyperfine | deb | 0.6 MB | 17 | 4.3 分钟 | $0.030 |
| Paket Bootstrapper | .NET | 0.1 MB | 19 | 2.6 分钟 | $0.031 |
| Apache Commons Lang 3 | jar | 0.6 MB | 11 | 1.4 分钟 | $0.021 |

## 支持的格式

能分析的文件（以运行中的 `/formats` 页为准，它直接读后端的清单）：

| 平台 | 格式 |
| --- | --- |
| Android | APK，以及拆分包 XAPK、APKS |
| iOS | IPA（App Store 下载的加密主程序只读得到声明与权限，读不到代码） |
| Windows | PE（EXE、DLL）；.NET 程序与单文件发布的 .NET 程序目前只读元数据；安装包 MSI、NSIS、Inno Setup（仅 7.1.1 做的）：取出里面的文件，分析主程序，不执行安装脚本 |
| macOS | Mach-O、pkg 安装包、dmg 磁盘映像（HFS+ 与 APFS，加密的除外）、zip 里的 `.app` |
| Linux | ELF、deb、rpm、AppImage |
| Java | jar、war |
| Electron | 打包好的应用与 asar 归档 |
| 压缩包 | zip、tar、tar.gz、tar.xz、7z（带密码的除外）：解开后挑出里面的主程序来分析 |

认得出但不分析的：AAB。上传它会得到一句说明和该怎么办。

## 它长什么样

下面几张图都来自界面夹具：`web/fixtures/jobs/` 里是真实运行导出的结果（已脱敏），不是画出来的示意。

| | |
| --- | --- |
| ![首页](docs/screenshots/home.png) | ![报告页](docs/screenshots/report.png) |
| 首页：产品窗口里是最新一张公开的真实地图 | 报告：一句话结论、四个计数、按镜头看证据图 |
| ![公开广场，按应用](docs/screenshots/gallery.png) | ![应用页](docs/screenshots/app.png) |
| 公开广场：按每次分析或按应用看，可以按代码位置搜索 | 应用页：归为同一个应用的依据，两个版本之间变了什么 |

几件值得先知道的事：

- **每个发现都带出处。** 证据图把发现连到它引用的类、文件、函数或检查项；「看到的」和「推断的」分开画。
- **等的时候知道在等什么。** 排队页按前面各个任务的类型估时间；分析页有阶段条和「预计还要多久」的区间，不给假的倒计时；可以让浏览器在跑完时提醒。
- **状态如实说。** 提前收尾、没有开始、中途停了、结果有限，各有一张卡片说明发生了什么、能做什么；卡片不说后端并不知道的事。
- **按应用归在一起要有依据。** 只有包名相同、并且由同一把签名密钥签出（APK 的 v2 / v3 签名在沙箱里静态验证通过）的上传才算同一个应用。验证通过说明的是「同一把密钥」，不说明签名的人是谁。IPA 的签名不验证，所以一律标「未验证」、不合并。规矩写在 [`docs/reports/m22-app-identity.md`](docs/reports/m22-app-identity.md)。

## 常见问题

<details>
<summary>和 MobSF 有什么区别？</summary>

[MobSF](https://github.com/MobSF/Mobile-Security-Framework-MobSF) 更成熟：它做静态加动态分析，按规则逐条检查移动端的常见安全问题，结果是确定的、可以重复的。rea anything 不做动态分析，也没有那么全的规则；它覆盖的格式更多（桌面程序、Linux 包、各种安装包），发现由模型写成白话并连到出处，适合先看懂一个应用的整体，再决定往哪里深挖。要做合规检查清单，用 MobSF。
</details>

<details>
<summary>和直接用 jadx / Ghidra 有什么区别？</summary>

它们就是这里的引擎。自己读代码、改类型、跟调用链，它们比这里强得多。rea anything 替你做第一遍：先把「有什么、连了谁、要了什么」理出来，每条都带类名、文件或函数，方便你回到 jadx 或 Ghidra 里去核对。
</details>

<details>
<summary>和 VirusTotal 有什么区别？</summary>

VirusTotal 回答的是「它是不是恶意的」：几十个杀毒引擎和沙箱给出判定，上传的文件会分享给安全社区。rea anything 不判定恶意，也不把原始文件给任何人：只有上传者和沙箱能访问，到期删除。
</details>

<details>
<summary>模型写的发现可信吗？</summary>

不全可信。每条发现都标了是「看到的」还是「推断的」，并连到它引用的类、文件、函数或检查项；重要的结论请照着出处自己核对。模型的输出在服务端按固定结构校验、脱敏之后才入库，它不能让平台执行任何命令。
</details>

<details>
<summary>可以分析别人的应用吗？</summary>

平台只做静态分析，用于学习和安全研究；你需要自己确认这样做符合所在地的法律和软件的许可条款。破解类的请求（绕过授权、去除 DRM、注册机、补丁）不提供，也不接受这类贡献。见 [使用条款](docs/legal/terms.md) 与下面的合规边界。
</details>

<details>
<summary>能用自己的模型密钥吗？</summary>

能。部署时设置了 `REA_KEY_SEAL_SECRET`，排队页就会出现「换成我的密钥」：填一把自己的 ZenMux 密钥，任务改走单独的通道，不再占平台额度。密钥只用于这一次分析，加密存放，用完即删，不写入日志、结果和错误信息。
</details>

## 合规边界

这些是设计约束，不是待办：

- **只做静态分析。** 不执行、不动态调试上传的样本。沙箱里只放行静态分析工具，其余工具调用在代理处被拒绝。
- **不做破解。** 不提供授权或付费校验绕过、DRM 去除、注册机、补丁生成、免杀。这类请求和贡献都不接受。
- **原始文件不公开。** 只有上传者和沙箱能访问，到期自动删除。
- **结果默认私有。** 公开要上传者主动选择；结果在入库前按规则脱敏（密钥、令牌、私钥、证书、邮箱与手机号；程序里写的网络地址，包括内网地址，照原样保留）。规则认不出的不在其中，所以公开之前请自己再看一遍。
- **可以举报和下架。** 任何公开报告都能被下架，被下架的文件之后不能再公开。见 [`SECURITY.md`](SECURITY.md) 与 [`docs/legal/report-process.md`](docs/legal/report-process.md)。

## 本地跑起来

需要：Docker（Desktop 或 Engine）、Go、Node.js 与 pnpm、`jq`、`curl`，以及一把 [ZenMux](https://zenmux.ai) 的 API 密钥。构建沙箱镜像要下载 Ghidra，镜像约 3.2GB，先确认磁盘有 15GB 以上的空闲。

```sh
docker build -f runner/Dockerfile -t rea-runner .

export ZENMUX_API_KEY=...
export REA_DATA_DIR="$PWD/data"
docker compose up -d --build
```

打开 <http://localhost:3000>，拖一个文件进去。改过 `unpack/`、`mcp-gate/`、`mcp-findings/` 或 `runner/` 之后要重新构建沙箱镜像，否则沙箱里跑的还是旧的。

想一条命令验证整条链路（上传 → 实时发现 → 报告 → 公开 → 下架 → 删除），用端到端脚本。样本是 F-Droid 上的一个开源应用，按 [`samples.lock`](samples.lock) 下载并校验 sha256。脚本会真实调用一次模型，花费约 $0.02：

```sh
tools/fetch-samples.sh --only apk
tools/e2e.sh samples/apk/org.woheller69.level_35.apk
```

常用的环境变量（都在 [`compose.yaml`](compose.yaml) 里）：

| 变量 | 作用 | 默认 |
| --- | --- | --- |
| `ZENMUX_API_KEY` | 平台的模型密钥，只给 worker | 必填 |
| `REA_DATA_DIR` | 数据库、上传文件、花费账本所在的宿主机绝对路径 | 必填 |
| `REA_WEB_PORT` | 网页端口，只监听本机 | `3000` |
| `REA_SITE_URL` | 站点对外的地址，用于分享图和举报链接 | `http://localhost:3000` |
| `REA_REPORT_URL` | 接收举报的仓库地址；不设就不显示举报入口 | 空 |
| `REA_SITE_INDEXABLE` | 设为 `1` 才允许搜索引擎收录（`/robots.txt`）；不设时整站禁止收录，对应部署的内测阶段 | 空 |
| `REA_ACCEPT` | 接受分析的文件类型，逗号分隔；压缩包按里面的主程序来分析 | 上表里的全部（见 `compose.yaml`） |
| `REA_IP_HOURLY` | 每个来源地址每小时可上传的次数；端到端脚本会把它调高 | `10` |
| `REA_RUN_LIMIT_USD` | 单次分析的费用上限 | `0.50` |
| `REA_DAILY_LIMIT_USD` | 平台密钥每个 UTC 自然日的费用上限 | `3.00` |
| `REA_TOTAL_LIMIT_USD` | 整本账的累计上限，`0` 为关闭 | `3.00` |
| `REA_CONCURRENCY` | 平台密钥的分析同时跑几个 | `1` |
| `REA_BYOK_CONCURRENCY` | 另开几条只跑用户自带密钥的通道；`0` 为不开，每条要再留 6GB 内存 | `1` |
| `REA_KEY_SEAL_SECRET` | 32 字节的十六进制串；设置后才接受用户自带密钥 | 空 |
| `REA_RUNNER_RUNTIME` | 沙箱的容器运行时，生产用 `runsc` | 空（runc） |

整套服务运行时不要从宿主机直接打开 `data/app.db`，会让容器里的 api 报磁盘 I/O 错误；要看库先停掉服务。

本地 compose 用的是加固过的 runc，适合开发。对不可信的上传开放服务之前，沙箱要换成独立机器上的 gVisor，见 [`docs/deploy.md`](docs/deploy.md)。

## 它是怎么工作的

```
上传 → 校验 → 本地私有存储 → 入队 → worker 拉起沙箱 → rea 静态分析
     → 结果脱敏 → 存储(默认私有) → [用户选择公开] → 可缓存的公开页
```

- 沙箱容器非 root、只读根文件系统、去掉全部 capability、限制 CPU / 内存 / 进程数 / 时长，任务结束即销毁。
- 沙箱所在的网络没有出口，唯一的路是一个只放行模型 API 的代理。
- 模型的输出是数据，不是指令：发现要通过固定结构的工具上报，服务端再校验一遍、脱敏之后才入库。
- 应用身份（包名、签名证书）由沙箱里的准备步骤读出，在模型开始之前交给 worker，按不可信数据校验后入库；模型写的文字不参与归并。
- 每一步的 token 用量都实时计费，单次、每日、累计任何一道上限先到就终止容器，已有的发现保留。

## 目录

| 路径 | 内容 |
| --- | --- |
| `web/` | Next.js 前端：上传、排队与实时地图、报告、公开广场、应用页；`web/fixtures/` 是界面夹具与只读的假 api |
| `edge/` | 对外唯一的入口：把 `/api/` 转给 api，其余转给 web |
| `server/` | Go 后端，单二进制：`api`、`worker`，以及运维命令（下架与恢复、任务与汇总、备份与恢复） |
| `runner/` | 沙箱镜像：rea、Ghidra、JADX、dsh，以及给模型的分析约定 |
| `mcp-findings/` | 模型上报发现与概览用的 MCP server |
| `mcp-gate/` | MCP 白名单代理，只放行静态分析工具 |
| `unpack/` | 沙箱里的准备工具：安全解开压缩包与安装包（带大小、数量、深度上限）、选主程序、从多架构 Mach-O 里取出一个架构、读 APK 的包名并验证签名 |
| `egress-proxy/` | 沙箱唯一的出网路径，只放行模型 API |
| `tools/` | 质量门禁（`check.sh`）、端到端脚本（`e2e.sh`）、界面截图与断言（`shots.sh`）、历史审计、样本下载、备份与恢复 |
| `samples.lock` | 测试用的开源样本清单：来源、sha256、许可证。样本本身不进仓库 |
| `docs/` | 构建计划、进度记录、技术调研、部署方案、法律文本草案 |

## 改界面

界面的活不需要模型，也不需要 Docker：

```sh
tools/shots.sh
```

它起一个回放夹具的假 api 和构建好的 web，用固定版本的无头 Chromium 按「页面 × 夹具 × 1440 与 390 两种宽度」截图到 `.shots/current/`，同时逐页检查：没有横向滚动、地图节点不重叠、键盘走得到每个节点、文字对比度、减少动效时静止；另外渲染几张分享卡并核对尺寸。只想跑几页用 `SHOTS_ONLY=<正则> tools/shots.sh`。设计说明在 [`docs/design.md`](docs/design.md)，画板在 `docs/design/v2/`。

提交前跑 `tools/check.sh`（零注释、格式、静态检查、全部测试）。

设计原则和约定在 [`AGENTS.md`](AGENTS.md)，参与方式在 [`CONTRIBUTING.md`](CONTRIBUTING.md)。

## 状态

开发中，还没有公开部署。法律文本是草案，未经律师审阅。代码以 Apache-2.0 许可证发布，见 [`LICENSE`](LICENSE)。它只覆盖本仓库的代码，不覆盖构建镜像时下载的 rea、dsh、Ghidra、JADX，也不覆盖用户上传的文件和分析结果。
