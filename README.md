<p align="center">
  <img src="web/src/app/icon.svg" width="96" height="96" alt="rea anything 图标">
</p>

<h1 align="center">rea anything</h1>

<p align="center">拖入应用，几分钟生成架构、外联与权限图谱。只读分析，不运行。</p>

<p align="center"><a href="README.md">简体中文</a> · <a href="README.en.md">English</a></p>

<p align="center">
  <a href="https://x.com/wquguru"><img src="https://img.shields.io/badge/Follow-@wquguru-000000?style=for-the-badge&logo=x&logoColor=white" alt="在 X 上关注 @wquguru" height="32"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-Apache--2.0-15171C?style=for-the-badge" alt="Apache-2.0 许可证" height="32"></a>
</p>

<p align="center">⭐ 觉得有用就点个 Star，让更多做安全研究和学习逆向的人找到它。</p>

![分析页：左侧筛选，中间为证据图，右侧为当前状态与最新发现](docs/screenshots/analysis.png)

平台在一次性沙箱中使用 [rea](https://github.com/morluto/rea)（Ghidra + JADX）与 DeepSeek 模型对上传文件做**静态分析**，发现实时呈现在图谱上。结果默认私有，可由上传者主动公开分享。仅供学习与安全研究参考。

## 耗时与费用

以下均为真实运行记录（2026-11-28 至 29，DeepSeek V4.1 Flash 经 ZenMux，默认配置），已导出至 [`web/fixtures/jobs/`](web/fixtures/jobs/)。每种格式仅跑一次，仅供参考；单次分析硬上限为 $0.50。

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

支持分析的文件格式（以站点 `/formats` 页实时读取的后端清单为准）：

| 平台 | 格式 |
| --- | --- |
| Android | APK，以及拆分包 XAPK、APKS |
| iOS | IPA（App Store 加密包仅分析声明与权限，无法读取代码） |
| Windows | PE（EXE、DLL）；.NET 与单文件 .NET 程序目前仅分析元数据；安装包 MSI、NSIS、Inno Setup（仅 7.1.1）：解包后分析主程序，不执行安装脚本 |
| macOS | Mach-O、pkg 安装包、dmg 磁盘映像（HFS+ 与 APFS，加密除外）、ZIP 内的 `.app` |
| Linux | ELF、DEB、RPM、AppImage |
| Java | JAR、WAR |
| Electron | 打包应用与 ASAR 归档 |
| 压缩包 | ZIP、TAR、tar.gz、tar.xz、7z（加密除外）：解包后选取主程序分析 |

认得出但不分析的：AAB（上传时将提示替代方案）。

## 界面预览

以下截图均来自界面夹具：`web/fixtures/jobs/` 为脱敏后的真实运行导出，非手工绘制的示意图。

| | |
| --- | --- |
| ![首页](docs/screenshots/home.png) | ![报告页](docs/screenshots/report.png) |
| 首页：示例窗口展示最新公开的真实图谱 | 报告：一句话结论、四项统计，按视角切换证据图 |
| ![公开广场，按应用](docs/screenshots/gallery.png) | ![应用页](docs/screenshots/app.png) |
| 公开广场：支持按分析或按应用浏览，可按代码位置搜索 | 应用页：应用归属依据与版本间变更对比 |

几项核心设计：

- **每条发现均带出处。** 证据图将发现关联至具体的类、文件、函数或检查项；「实证」与「推断」分开绘制。
- **诚实预估等待时间。** 排队页依据前方任务类型估算耗时；分析页展示阶段进度与预估区间，不提供虚假倒计时，支持完成时浏览器通知。
- **状态如实反馈。** 提前结束、未启动、中途中断、结果有限均对应独立状态卡片，说明原因与后续操作，不编造后端未知的信息。
- **应用归并有据可查。** 仅合并包名相同且由同一签名密钥签出的上传（APK 的 v2/v3 签名在沙箱内静态校验）。验证通过仅代表「同一把密钥」，不代表开发者真实身份。IPA 暂不校验签名，一律标「未验证」且不合并。规则见 [`docs/reports/m22-app-identity.md`](docs/reports/m22-app-identity.md)。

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

不全可信。每条发现均标明了「实证」或「推断」，并关联引用的类、文件、函数或检查项；关键结论请对照出处核实。模型输出在服务端按固定结构校验并脱敏后才入库，无法使平台执行任何命令。
</details>

<details>
<summary>可以分析别人的应用吗？</summary>

平台只做静态分析，用于学习与安全研究；请自行确认符合当地法律及软件许可条款。不提供授权绕过、去除 DRM、注册机、补丁等破解类功能，也不接受此类贡献。详见 [使用条款](docs/legal/terms.md) 与下方合规边界。
</details>

<details>
<summary>能用自己的模型密钥吗？</summary>

可以。部署时配置 `REA_KEY_SEAL_SECRET` 后，排队页将提供「使用我的密钥」选项：填写个人 ZenMux 密钥后，任务走独立通道，不消耗平台额度。密钥仅用于该次分析，加密暂存、用完即焚，绝不写入日志、结果或错误信息。
</details>

## 合规边界

这些是设计约束，不是待办：

- **只做静态分析。** 不执行、不动态调试上传的样本。沙箱里只放行静态分析工具，其余工具调用在代理处被拒绝。
- **不做破解。** 不提供授权或付费校验绕过、DRM 去除、注册机、补丁生成、免杀。这类请求和贡献都不接受。
- **原始文件不公开。** 只有上传者和沙箱能访问，到期自动删除。
- **结果默认私有。** 公开要上传者主动选择；结果在入库前按规则脱敏（密钥、令牌、私钥、证书、邮箱与手机号；程序里写的网络地址，包括内网地址，照原样保留）。规则认不出的不在其中，所以公开之前请自己再看一遍。
- **可以举报和下架。** 任何公开报告都能被下架，被下架的文件之后不能再公开。见 [`SECURITY.md`](SECURITY.md) 与 [`docs/legal/report-process.md`](docs/legal/report-process.md)。

## 本地运行

需要：Docker（Desktop 或 Engine）、Go、Node.js 与 pnpm、`jq`、`curl`，以及一把 [ZenMux](https://zenmux.ai) API 密钥。构建沙箱镜像需下载 Ghidra，镜像约 3.2GB，请确保磁盘有 15GB 以上可用空间。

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
| `REA_SITE_URL` | 站点对外的地址，用于分享图和举报邮件里的报告链接 | `http://localhost:3000` |
| `REA_SOURCE_URL` | 本站源代码仓库地址，显示在页脚；不设就不显示 | 空 |
| `REA_SITE_INDEXABLE` | 设为 `1` 才允许搜索引擎收录（`/robots.txt`）；不设时整站禁止收录，对应部署的内测阶段 | 空 |
| `REA_ACCEPT` | 接受分析的文件类型，逗号分隔；压缩包按里面的主程序来分析 | 上表里的全部（见 `compose.yaml`） |
| `REA_IP_HOURLY` | 每个来源地址每小时可上传的次数；端到端脚本会把它调高 | `10` |
| `REA_RUN_LIMIT_USD` | 单次分析的费用上限 | `0.50` |
| `REA_DAILY_LIMIT_USD` | 平台密钥每个 UTC 自然日的费用上限 | `3.00` |
| `REA_TOTAL_LIMIT_USD` | 整本账的累计上限，`0` 为关闭 | `5.00` |
| `REA_CONCURRENCY` | 平台密钥的分析同时跑几个 | `1` |
| `REA_BYOK_CONCURRENCY` | 另开几条只跑用户自带密钥的通道；`0` 为不开，每条要再留 6GB 内存 | `1` |
| `REA_KEY_SEAL_SECRET` | 32 字节的十六进制串；设置后才接受用户自带密钥 | 空 |
| `REA_RUNNER_RUNTIME` | 沙箱的容器运行时，生产用 `runsc` | 空（runc） |

整套服务运行时不要从宿主机直接打开 `data/app.db`，会让容器里的 api 报磁盘 I/O 错误；要看库先停掉服务。

本地 compose 用的是加固过的 runc，适合开发。对不可信的上传开放服务之前，沙箱要换成独立机器上的 gVisor，见 [`docs/deploy.md`](docs/deploy.md)。

## 工作原理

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

## 前端开发与验收

界面开发无需模型与 Docker：

```sh
tools/shots.sh
```

它起一个回放夹具的假 api 和构建好的 web，用固定版本的无头 Chromium 按「页面 × 夹具 × 1440 与 390 两种宽度」截图到 `.shots/current/`，同时逐页检查：没有横向滚动、地图节点不重叠、键盘走得到每个节点、文字对比度、减少动效时静止；另外渲染几张分享卡并核对尺寸。只想跑几页用 `SHOTS_ONLY=<正则> tools/shots.sh`。设计说明在 [`docs/design.md`](docs/design.md)，画板在 `docs/design/v2/`。

提交前跑 `tools/check.sh`（零注释、格式、静态检查、全部测试）。

设计原则和约定在 [`AGENTS.md`](AGENTS.md)，参与方式在 [`CONTRIBUTING.md`](CONTRIBUTING.md)。

## 状态

开发中，还没有公开部署。法律文本是草案，未经律师审阅。代码以 Apache-2.0 许可证发布，见 [`LICENSE`](LICENSE)。它只覆盖本仓库的代码，不覆盖构建镜像时下载的 rea、dsh、Ghidra、JADX，也不覆盖用户上传的文件和分析结果。
