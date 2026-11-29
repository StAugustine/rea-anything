# rea anything

把一个应用安装包拖进来，得到一张「这个应用里有什么」的地图：它由哪些部分组成、连到哪里、要了哪些权限、有什么值得注意的地方。

平台在一次性的沙箱里用 [rea](https://github.com/morluto/rea)（Ghidra + JADX）和 DeepSeek 模型对上传的文件做**静态分析**，发现实时出现在地图上，结果默认只有上传者能看，可以选择公开分享。

仅供学习与安全研究参考。目前支持 Android APK，以及三种原生程序：Linux 的 ELF、Windows 的 PE（EXE、DLL）、macOS 的 Mach-O。也接受 zip、tar、tar.gz、tar.xz 压缩包、Linux 安装包（deb、rpm、AppImage）和 Android 拆分包（XAPK、APKS）：解开后挑出里面的主程序（APK 或上述三种原生程序）来分析。其他格式在计划中（见 [`docs/plan.md`](docs/plan.md)）。

## 合规边界

这些是设计约束，不是待办：

- **只做静态分析。** 不执行、不动态调试上传的样本。沙箱里只放行静态分析工具，其余工具调用在代理处被拒绝。
- **不做破解。** 不提供授权或付费校验绕过、DRM 去除、注册机、补丁生成、免杀。这类请求和贡献都不接受。
- **原始文件不公开。** 只有上传者和沙箱能访问，到期自动删除。
- **结果默认私有。** 公开要上传者主动选择；结果在入库前已经过脱敏（密钥、令牌、私钥、内网地址、个人信息）。
- **可以举报和下架。** 任何公开报告都能被下架，被下架的文件之后不能再公开。见 [`SECURITY.md`](SECURITY.md) 与 [`docs/legal/report-process.md`](docs/legal/report-process.md)。

## 本地跑起来

需要：Docker（Desktop 或 Engine）、Go、Node.js 与 pnpm、`jq`、`curl`，以及一把 [ZenMux](https://zenmux.ai) 的 API 密钥。构建沙箱镜像要下载 Ghidra，镜像约 3.2GB，先确认磁盘有 15GB 以上的空闲。

```sh
docker build -f runner/Dockerfile -t rea-runner .

export ZENMUX_API_KEY=...
export REA_DATA_DIR="$PWD/data"
docker compose up -d --build
```

打开 <http://localhost:3000>，拖一个 APK 进去。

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
| `REA_ACCEPT` | 接受分析的文件类型，逗号分隔；压缩包按里面的主程序来分析 | `apk,elf,pe,macho,zip,gzip,tar,xz,deb,rpm,appimage,xapk,apks` |
| `REA_IP_HOURLY` | 每个来源地址每小时可上传的次数；端到端脚本会把它调高 | `10` |
| `REA_RUN_LIMIT_USD` | 单次分析的费用上限 | `0.50` |
| `REA_DAILY_LIMIT_USD` | 平台密钥每个 UTC 自然日的费用上限 | `2.00` |
| `REA_TOTAL_LIMIT_USD` | 整本账的累计上限，`0` 为关闭 | `2.00` |
| `REA_KEY_SEAL_SECRET` | 32 字节的十六进制串；设置后才接受用户自带密钥 | 空 |
| `REA_RUNNER_RUNTIME` | 沙箱的容器运行时，生产用 `runsc` | 空（runc） |

本地 compose 用的是加固过的 runc，适合开发。对不可信的上传开放服务之前，沙箱要换成独立机器上的 gVisor，见 [`docs/deploy.md`](docs/deploy.md)。

## 它是怎么工作的

```
上传 → 校验 → 本地私有存储 → 入队 → worker 拉起沙箱 → rea 静态分析
     → 结果脱敏 → 存储(默认私有) → [用户选择公开] → 可缓存的公开页
```

- 沙箱容器非 root、只读根文件系统、去掉全部 capability、限制 CPU / 内存 / 进程数 / 时长，任务结束即销毁。
- 沙箱所在的网络没有出口，唯一的路是一个只放行模型 API 的代理。
- 模型的输出是数据，不是指令：发现要通过固定结构的工具上报，服务端再校验一遍、脱敏之后才入库。
- 每一步的 token 用量都实时计费，单次、每日、累计任何一道上限先到就终止容器，已有的发现保留。

## 目录

| 路径 | 内容 |
| --- | --- |
| `web/` | Next.js 前端：上传、实时地图、报告、公开广场 |
| `server/` | Go 后端，单二进制：`api`、`worker`，以及运维命令 `takedown`、`restore` |
| `runner/` | 沙箱镜像：rea、Ghidra、JADX、dsh，以及给模型的分析约定 |
| `mcp-findings/` | 模型上报发现与概览用的 MCP server |
| `mcp-gate/` | MCP 白名单代理，只放行静态分析工具 |
| `unpack/` | 沙箱里的准备工具：安全解开压缩包（带大小、数量、深度上限）、选主程序、从多架构 Mach-O 里取出一个架构 |
| `egress-proxy/` | 沙箱唯一的出网路径，只放行模型 API |
| `tools/` | 质量门禁、端到端脚本、历史审计、样本下载 |
| `samples.lock` | 测试用的开源样本清单：来源、sha256、许可证。样本本身不进仓库 |
| `docs/` | 构建计划、进度记录、技术调研、部署方案、法律文本草案 |

设计原则和约定在 [`AGENTS.md`](AGENTS.md)，参与方式在 [`CONTRIBUTING.md`](CONTRIBUTING.md)。

## 状态

开发中，还没有公开部署。法律文本是草案，未经律师审阅。代码以 Apache-2.0 许可证发布，见 [`LICENSE`](LICENSE)。它只覆盖本仓库的代码，不覆盖构建镜像时下载的 rea、dsh、Ghidra、JADX，也不覆盖用户上传的文件和分析结果。
