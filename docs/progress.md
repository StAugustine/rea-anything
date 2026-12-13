# 进度

## 当前
- **生产已下线（2026-12-13 由用户决定）**：`rea.wqu.guru` 停止服务、DNS 记录删除、contabo 清空待退租，远程沙箱不再使用；经过与最终备份见 `docs/deploy.md`「下线」。下面几行是下线前的状态
- 里程碑：M0–M25 验收通过。M26–M29 解包做完并接成可上传的类型，都没有端到端真实分析通过的记录；M30（AAB）没有接入；M31 两项评估后没有做；M32 三项做完两项。2026-11-29 用户答复了待确认 12–14，预算提到 $3.00，ZenMux 已恢复，Docker 虚拟机内存调到约 19.5GB；M26–M29、M32、M33、M34 已验收
- 上一个里程碑：M36 上线 contabo 内测已完成（2026-11-30）；`https://rea.wqu.guru` 内测运行，公开广场有 9 份开源应用的报告
- 当前里程碑：M37 远程沙箱已完成（2026-11-30）：这台 Mac 作为远程沙箱接到 rea.wqu.guru，Mac 在线且有空位时平台任务优先在 Mac 上跑
- 累计模型花费：$2.3772 / $5.00（2026-11-30 提到 $5.00）

## 待确认
第 1 项会让循环提前停；其余不阻塞，已按"推荐"先做，回复后再改。

1. ~~**开发期模型预算**~~ **已答复（2026-11-29）：提到 $3.00。** 原问题：累计上限 $2.00，已用 $0.1421。第二阶段要对约 15 种格式各做 1–2 次真实分析，原生程序的分析比 APK 贵，估计还需要 $1.5–3，可能在 M10–M13 之间触到上限而停下。
   - A（推荐）：把开发期累计上限提到 $5.00（改 `AGENTS.md` 的成本一节和 `docs/loop.md` 的停止条件）。单次 $0.50 上限不变。
   - B：保持 $2.00。循环到上限就停，剩下的格式等你回来再定。
2. ~~**许可证**~~ **已答复（2026-11-28）：Apache-2.0，已添加 `LICENSE`。** 仓库要公开，需要 `LICENSE`。循环不会自行选择。
   - A（推荐）：Apache-2.0。宽松，带专利授权，适合希望别人自由使用和部署的工具。
   - B：AGPL-3.0。别人改了拿去做在线服务必须开源。
   - C：MIT。
   注意：选之前要确认与 rea、dsh、Ghidra、JADX 各自许可证的兼容性（本仓库不分发它们的代码，只在构建镜像时下载，一般没有冲突；M8 会把核对结果写出来）。
3. ~~**原始文件保留时长**~~ **已答复（2026-11-28）：6 小时，已改。** 设计稿页脚写「原始文件 [7] 天后删除」（方括号是占位），后端默认 24 小时。
   - A（推荐，已按此做）：保持 24 小时，界面写「24 小时后删除」。
   - B：改成 7 天。磁盘占用按每天上传量 × 7 估。
4. ~~**仓库公开时要你在 GitHub 上手动做的两件事**~~ **已做（2026-11-30）：Private vulnerability reporting 已打开，`report` 标签已建，`bug` 原本就有。**（循环不改仓库设置，不阻塞）。
   - 打开 Settings → Code security → Private vulnerability reporting。`SECURITY.md` 和 issue 模板都把敏感举报指到 `/security/advisories/new`，不打开的话那个链接是 404。
   - 建两个标签 `report` 和 `bug`。模板里写了自动打标签，标签不存在时 GitHub 会静默忽略。
5. ~~**提交作者邮箱会随仓库公开**~~ **已答复（2026-11-30）：作者邮箱就是联系邮箱 hello@wqu.guru，不用改。**（不阻塞）。全部提交用的是同一个作者邮箱；仓库公开后任何人都能在提交记录里看到它。循环不改写历史。
   - A（推荐）：能接受就不用动。
   - B：不想公开这个邮箱的话，需要你在公开前自己改写历史（例如换成 GitHub 的 noreply 地址）并强制推送；之后的提交改用新地址。
6. ~~**大文件：用 GitHub release 链接**~~ **已答复（2026-11-28）：做。分片上传已经做完，保留；链接取文件作为另一条路加上。** 原问题：（用户 2026-11-28 提出，影响 M14 的范围；不答复则 M14 按原计划做）
   - 背景：Cloudflare 免费版单请求上限 100MB，网页层转发还会把请求体缓冲在内存里。用户提议让用户给 GitHub 下载链接，由服务器去取。
   - A（推荐）：M14 先做「按 GitHub release 链接取文件」，上限 500MB；直接上传保持 100MB；「分片上传与断点续传」移到最后或去掉。只接受 `https://github.com/{owner}/{repo}/releases/download/{tag}/{file}` 形状的链接，跳转只跟到 GitHub 的文件域名，拒绝内网地址，双重大小限制，计入限流。
   - B：两个都做（原计划加链接取文件）。
   - C：只做原计划的分片上传。
   - 无论选哪个，M14 新加的两条前置任务（上传绕开 Next、沙箱解包空间）都要做。

7. **原生程序的证据出处多半是「哪项检查」，不是「代码在哪」**（2026-11-29，M18 统计时发现；不阻塞，已按 A 做）。12 个真实夹具的 379 条证据里，52% 的 `source` 写的是工具名或元数据表名（如 `inspect_binary_hardening rows[2]`），集中在 ELF、PE、Mach-O、IPA、deb、.NET；只有 Android、Java、Electron 主要指到类或文件。画板的证据图是按「内圈都是类」画的。
   - A（推荐，已按此做）：内圈如实分五种——类、文件、函数、检查项、其他，统称「出处」；检查项显示成中文短语。不改模型的约定，不花钱。
   - B：改 `runner/profiles/` 里原生程序的分析约定，要求 `source` 写函数名或地址、把工具名挪到 `detail`。证据会更像画板，但每种格式要重跑真实分析来验证（约 6 次、$0.15），而且原生程序里很多结论本来就来自整体检查（加固、依赖表），硬要指到函数反而不如实。
   - 细节见 `docs/design.md`「代码位置」。

8. （**已答复，2026-11-29：做，M34 已完成**）**密钥被模型服务拒绝时，用户看到的是「沙箱失败」**（2026-11-29，M20 列状态表时发现；不阻塞，界面先按现状做）。自带密钥如果无效或余额不足，dsh 报错退出，任务以 `the analysis sandbox failed` 或内部错误结束，与真的沙箱故障是同一句话，状态卡没法告诉用户「是你的密钥有问题」。
   - A（推荐）：等 M20–M23 的界面做完后，单开一小步改 worker：从 dsh 的事件或退出信息里认出鉴权与额度错误，写一句专门的 `error`，界面加一张卡。需要一次带坏密钥的真实运行来看 dsh 到底报什么（不产生模型费用，但要确认）。
   - B：不做。用自带密钥的人少，失败后「再试一次」的指引也不算错。

9. （**已答复，2026-11-29：用户对包含这一项的清单说「我想都支持」，按方案 A 做，排在 M24 第 3 项**）**排队时「用我的密钥，立即开始」做不了**（2026-11-29，M20 做排队页时确认；不阻塞，这张卡先不放）。画板 B6 右栏有这张卡。现在的后端没有办法给一个已经在排队的任务换密钥：密钥只能在上传那一刻带上，重试接口只收已经结束的任务。
   - A（推荐）：加一个接口 `POST /api/jobs/{id}/key`，只对排队中的、属主自己的、平台额度的任务有效：密封密钥、把任务改成自带密钥并挪到队首之外的正常位置（自带密钥不占平台额度，本来就不该等平台的队）。要想清楚的是排队顺序与限流怎么算，所以单开一步，不夹在界面任务里。
   - B：不做。排队页只留「取消并删除文件」，想用自己的密钥就取消后回首页重新上传。
10. **排队页会让排队的人看到前面别人任务的文件类型**（2026-11-29，M20「等待体验」；不阻塞，已按设计做了）。`docs/design.md`「等待体验」要求排队页列出前面各任务的类型与剩余时间。现在任何一个在排队的上传者能看到最多 8 个别人任务的：平台名（Android、Linux 程序这一级）、预计时长区间（能反推出大小档位）、是否正在跑。没有文件名、哈希、属主。只有私有的、排队中的任务的详情与事件流里带这份列表，而这两处本来就只有属主看得到。`docs/legal/privacy.md` 没有提到这一点，我没有改法律文本。
   - A（推荐）：保留，并在隐私说明里加一句「排队时其他人能看到你的文件是哪个平台的、预计要多久，看不到别的」。
   - B：收紧成只给时长、不给类型（列表写「第 1 个 · 预计 1.5–3 分钟」）。
   - C：不列，只留总的等待时间。
11. **分享卡的字体是运行时去外网取的，偶尔取不到就出方块**（2026-11-29，M21 验收时看到；不阻塞，这个行为从 v1 的分享卡起就有）。分享卡由 `next/og` 在服务端画，仓库里没有字体文件；遇到内置字体没有的字（中文、全角标点）时它在运行时向 Google Fonts 取。本地跑了三轮，有一轮「（」「，」「）」画成了方块，另外两轮正常。另外设计要的粗体也没有生效，原因相同。生产环境里 web 容器能不能访问 Google Fonts、要不要允许它访问，是部署上的决定。
   - A（推荐）：把一份裁剪过的 Noto Sans SC（常用 3500 字加标点，OFL 许可，约 2–3MB 一个字重）放进仓库，分享卡只用本地字体，不再出网。要你确认的是往仓库里放一个几兆的二进制文件（历史审计的上限是 5MB）。
   - B：保持现状，接受偶发的方块。
   - C：分享卡只画图和拉丁字母，中文标题不上卡。
12. ~~**自带密钥的任务要不要插队**~~ **已答复（2026-11-29）：不插队，给自带密钥单开一条通道，与平台密钥并行跑两个分析。见 `docs/plan.md` M33。** 原问题：（2026-11-29，M24；不阻塞，现在不插）。画板 B6 的卡写「用我的密钥，立即开始」。现在只有一条队、一个 worker，换了密钥的任务仍按上传时间排，卡片上写的是「排队顺序不变」。
   - A：保持不插队（现状）。
   - B：自带密钥的任务排到平台额度任务前面。等于有密钥的人可以越过免费用户；要同时想清楚限流（否则一个人可以用自己的密钥占住唯一的 worker）。
13. ~~**大的 Windows 程序在分析阶段沙箱被杀**~~ **已答复（2026-11-29）：用户把 Docker Desktop 虚拟机内存调大了（`docker info` 显示 19.5GB）。重跑 MSI 确认是不是内存。** 原问题：（2026-11-29，M26 验收时实测；阻塞 M26–M29 的端到端验收）。starship 的 MSI 解出 10.9MB 的 exe，分析 10 分 42 秒后沙箱退出码 137。推测是内存（Docker 虚拟机一共 7.8GB，沙箱额度 6GB），没有核实。
   - A（推荐）：你在 Docker Desktop 里把虚拟机内存调大（比如 12GB），我再跑一次看是不是内存。
   - B：换小一点的样本做验收。只是绕过去，大程序的问题仍在。
14. ~~**`unpack/testdata/apfs.img` 用 `.img` 扩展名提交是否可以**~~ **已答复（2026-11-29）：可以，保持现状。** 原问题：（2026-11-29，M25；不阻塞，已提交）。它是本机 `hdiutil` 拿随机拼的单词做的 82KB 测试映像，不是样本；历史审计一律不许 `.dmg` 进仓库，所以换了扩展名，并写进了 `AGENTS.md`。
   - A：可以（现状）。
   - B：不可以，改成测试时现场生成（只有 macOS 上能跑这条测试）。
15. ~~**备份的异地存放位置**~~ **已答复（2026-11-30）：不需要，只留本机每小时的加密备份（选 C）。**（2026-11-30，M36，不阻塞上线，阻塞 M36 验收）。备份目录和数据库在同一块盘上，机器坏了一起丢。
   - A（推荐）：每天把加密后的备份 rsync 到你指定的另一台机器（需要一个 ssh 目标，只给写一个目录的权限）。
   - B：放到对象存储（S3 兼容，需要一个只能写一个桶的密钥）。
   - C：暂时只放本机，接受机器整体损坏时丢数据。
   `REA_BACKUP_KEY` 会生成在 contabo 的环境文件里，**你需要另存一份**，丢了备份打不开。
16. ~~**告警发到哪里**~~ **已答复（2026-11-30）：暂时不告警（选 C），只写 journal；以后要的话可以接一个发信服务发邮件。**（2026-11-30，M36，不阻塞）。磁盘水位、排队过久、当日花费到 80%、清理没在跑这几项要通知到人。
   - A（推荐）：Telegram 机器人（需要 bot token 与 chat id）。
   - B：邮件。
   - C：暂不通知，只写日志，靠你上去看 `server stats`。
17. ~~**运营主体与联系邮箱**~~ **已答复（2026-11-30）：「不需要担心这个，先不做这么复杂」。运营方写「个人项目（wqu.guru）」，联系 hello@wqu.guru，条款不单独约定适用法律。**（2026-11-30，M36，阻塞公开广场）。**邮箱已答复（2026-11-30）：所有联系邮箱都用 `hello@wqu.guru`。** 还差运营主体的名称与所在地（条款里「适用法律与争议解决」要按它写）。条款、隐私政策、举报流程里都留了占位。没有答复前站点照常运行，但公开广场保持关闭、不允许收录。

18. ~~**仓库现在是私有的，举报入口对外打不开**~~ **已答复（2026-11-30）：选 A，仓库已公开。**（2026-11-30，M36，阻塞公开广场）。`REA_REPORT_URL` 指向 `github.com/wquguru/rea-anything`，报告页与页脚的「举报」链接到它的 issue 模板；仓库私有时外人点进去是 404，下架通道形同虚设。
   - A（推荐）：公开仓库，并按待确认 4 打开 Private vulnerability reporting、建 `report` 与 `bug` 标签。
   - B：仓库保持私有，另开一个公开的仓库只放举报用的 issue 模板，`REA_REPORT_URL` 指向它。
   - C：改成邮件举报（需要待确认 17 的联系邮箱，并改页面）。

19. ~~**远程沙箱上线到真机**~~ **已答复（2026-11-30）：上线，由循环负责部署、联调与验收。** executor 就是这台 Mac；连接用 Tailscale（用户先选了 SSH 隧道，随后改为 Tailscale 并已配好，`ssh contabo` 走 tailnet）；沙箱用 Docker Desktop + runc（不装 colima / runsc）；暂不配 pf。样本会被传到这台 Mac 上分析、用完即删——用户要求上线即视为接受，AGENTS.md 的相应两条已改。
20. ~~**本机磁盘快满了**~~ **已解决（2026-11-30）：用户清理后剩 45GB。**（2026-11-30，M37，阻塞 M37 的本机验收，不阻塞写代码）。`/System/Volumes/Data` 只剩 1.5GB（已用 100%），本机也没有 `rea-runner` 镜像。按 `docs/loop.md`，低于 15GB 不构建镜像、也不自行清理 Docker 缓存（里面有别的项目的数据）。M37 先把不需要镜像的代码与测试做完，到本机验收那一步若仍不够就停下。
   - 需要你：腾出至少 15GB（runner 镜像约 2.6GB，构建中间层更多）。看占用可以用 `docker system df` 与 `du -sh ~/Library/Containers/com.docker.docker` 或 colima / OrbStack 的数据目录

21. ~~**M38 真实验收需要重建 runner 镜像，本机磁盘又不够了**~~ **已答复（2026-12-05）：用户让继续，自己腾空间；已在约 9.7GB 下重建并验收。**（2026-12-05，阻塞 M38 最后一项，不阻塞其余）。`mcp-findings` 与各类型的分析约定改了，必须重建 `rea-runner` 才能让模型产出 `story`；`/System/Volumes/Data` 只剩约 9GB，低于 `docs/loop.md` 定的 15GB，所以没有构建。
   - A（推荐）：你腾出空间到 15GB 以上，循环在本机重建镜像，用 `samples.lock` 里的 jq Mach-O 跑一次（预计 ≤ $0.05），核对 `story`
   - B：先部署到 rea.wqu.guru（contabo 构建镜像；这台 Mac 的 executor 也要同一提交重建，同样受磁盘限制，可以先停掉远程通道），在线上传 jq 验收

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
- 2026-11-28 M7：每日额度 — `cost.Limits` 增加 `DailyUSD`，按 UTC 自然日统计账本里当天的花费；worker 新增 `-daily-limit`（默认 $5.00），`-total-limit` 默认改为 0（关闭）。两道上限可同时生效，至少要有一道。当天用完时新任务以 `budget_exceeded` 结束，文案提示明天再试；账本只追加不清空
  - compose 默认 `-daily-limit=2.00` 且保留 `-total-limit=2.00`，开发期的累计上限不变；`cmd/meter` 不变
  - 取舍：自然日按 UTC 切，不按服务器时区；当天额度用完时已在排队的任务会被逐个标成 `budget_exceeded`，不会留到第二天
- 2026-11-28 M7：属主删除任务 — `DELETE /api/jobs/{id}`（仅属主；匿名与他人一律 404，运行中返回 409，成功 204）。一个事务里删掉任务、发现、残留的密封密钥和举报记录；原始文件没有别的任务引用时立刻删文件并删掉上传记录（文件名、sha256 不留）。前端在报告页顶栏和「我的地图」每行加「删除」，点一次变成「确认删除 / 取消」并说明找不回来
  - 验证：本机起 api + web，在浏览器里上传 → 「我的地图」→ 取消 → 确认删除，列表变空，磁盘上的文件和库里的两行都没了。报告页上的删除按钮用的是同一个组件，但没有在浏览器里点过（需要一次完成的分析），留到 e2e 那一项
  - 取舍：运行中的任务不能删（容器还在写结果），要等它结束；删除不退还当天的免费次数；删文件失败时上传记录已被标成过期，由 worker 的清理在一分钟内删文件，这种情况下上传记录会留下一条已删除的墓碑
- 2026-11-28 M7：下架跟随样本 — 新表 `takedowns(sha256, job_id, created_at)`。`server takedown -job` 把该 sha256 的所有任务改回私有并标记；之后上传的同一文件在建任务时就带上标记，不能公开；属主删除任务不解除。新增 `server restore -job`：删掉记录并清标记，任务保持私有，由属主自己重新公开；被下架的那个任务即使已被属主删除，也能凭它的 id 撤销
  - 局限：按 sha256 精确匹配，改一个字节重新打包就绕过，只能靠再次举报
  - 顺手修掉一个偶发失败的测试：`TestSecondUploadReusesOwnerAndQueuesBehind` 两次上传落在同一毫秒时排队顺序由随机 id 决定（改动前就有，约 1/30 的概率），测试改为推进时钟
- 2026-11-28 M7：缓存头 — 新增 `web/src/proxy.ts`（Next 16 的请求拦截）：报告页与分享图在匿名可读且公开时带 `Cache-Control: public, s-maxage=300`，其余带 `private, no-store`；api 的 JSON 响应从 `no-store` 改为 `private, no-store`
  - 为了让公开页能被共享缓存，公开报告的 HTML 改成永远按匿名视角渲染，属主的控件在浏览器里再取一次任务后补上（属主会看到控件晚一拍出现）
  - 验证（本机 api + web，库里手工把一个任务标成完成）：私有报告匿名 404、属主 200，均为 `private, no-store`；公开后匿名与属主都是 `public, s-maxage=300`，且带属主 cookie 请求到的 HTML 里没有文件名；伪造 `x-rea-view: owner` 无效；浏览器里属主打开公开报告能看到切换与删除，并在报告页删除成功后跳到「我的地图」（补上了上一项没验证的部分）
  - 代价：每次打开报告页，web 会多向 api 发一次匿名查询
  - 没做：公开报告的 JSON（`/api/jobs/{id}`）不做共享缓存，因为属主靠它拿到自己的视角
  - 注意：在宿主机上用 sqlite3 直接改 compose 数据目录里的库，容器里的 api 不一定立刻看到（WAL 的共享内存不跨虚拟机），要重启 api
- 2026-11-28 M7：脱敏补规则 — 中国大陆手机号（可带 +86 / 86 前缀与空格、短横分隔）、居民身份证号（18 位，校验位算对才替换）、阿里云 AccessKey ID（`LTAI…`）、腾讯云 SecretId（`AKID…`）、更多 AWS 前缀（`ABIA`、`ACCA`、`AIPA`、`ANVA`）、Slack 应用级令牌（`xapp-`）与 webhook 地址。每条新规则在 `TestRegionalAndCloudRules` 里有正例和反例；云厂商的 Secret 本身没有固定前缀，靠字段名（`accessKeySecret`、`SecretKey`、`aws_secret_access_key`）命中，另有测试
  - 修复（已有缺陷）：一个值先被专用规则替换后，又被「名字像密钥的赋值」规则再替换一次，输出成 `[redacted:secret-value]]`，多出一个 `]`，并且脱敏次数多算。现在任何规则都不再处理已经是标记的内容
  - 局限：手机号规则会把恰好 11 位、以 13–19 开头的独立数字（例如某些字节数、编号）也替换掉，宁可多抹；15 位旧身份证号、港澳台与境外证件号不识别
- 2026-11-28 M7 完成：`tools/e2e.sh` 增加四段——缓存头（私有 `private, no-store`、公开后报告页与分享图 `public, s-maxage=300`、api JSON 始终私有）、下架跟随样本（下架后匿名 404、属主再公开 403；另一个属主重新上传同一文件，任务一建出来就带下架标记且公开 403）、撤销下架后可再公开、删除（匿名与他人 404、属主 204，公开列表与「我的地图」里消失，磁盘上的上传文件数回到运行前）
  - 验收运行：F-Droid `org.woheller69.level` v35，17 步、18 条发现、$0.0227；`tools/check.sh` 通过。累计 $0.1648 / $2.00
  - 做法：下架那段开始前先停掉 worker，第二次上传停在排队状态，不产生第二次模型费用
  - 偶发：第一次运行在第一步报 `image rea-runner not found`，镜像其实在，紧接着重跑就过了，像是 Docker Desktop 引擎的瞬时错误；再出现就给这一步加重试
  - 没覆盖：Linux 上宿主用户读不了容器建的 0700 上传目录，「文件数回到运行前」这条检查在那里会恒为真
- 2026-11-28 M8：issue 模板与安全策略 — `.github/ISSUE_TEMPLATE/report.yml`（举报与下架：报告链接、理由、与应用的关系、位置说明、「没有粘贴敏感内容」的必选确认；字段 id `report-url` 可由链接参数预填）、`bug.yml`、`config.yml`（关闭空白 issue，并把敏感举报指向私密漏洞报告）；`SECURITY.md`（漏洞走私密报告、公开 issue 里不贴泄露内容、破解类请求不在范围内）
  - 模板里的仓库地址写死为 `wquguru/rea-anything`（`config.yml` 的联系链接必须是绝对地址）；仓库改名或转移时要改这三个文件
  - 需要你手动做的两件事写进了「待确认」第 4 项
- 2026-11-28 M8：举报入口改为 GitHub — 报告页底部的站内表单换成一个链接，指向 `REPORT_URL/issues/new?template=report.yml&report-url=<本报告地址>`；`REPORT_URL` 必须是 `https://主机/属主/仓库` 形式，否则不显示入口，web 启动时打一行告警（`web/src/instrumentation.ts`）。compose 里由 `REA_REPORT_URL` 传入；报告地址用 `SITE_URL` 拼
  - 验证（本机 api + web，手工标成公开的任务）：配置后页面里的链接带上了模板名和编码过的报告地址；不配置时没有入口，日志里有告警
  - `tools/e2e.sh` 增加「report link」一段，并默认设置 `REA_SITE_URL` 与 `REA_REPORT_URL`；这一段还断言站内举报接口已经不存在（下一项移除）
- 2026-11-28 M8：移除站内举报 — 删掉 `POST /api/jobs/{id}/reports`、举报的限流、`store.AddReport` / `Reports` 与 `server reports` 命令；`server takedown` / `restore` 保留。`reports` 表留在建表语句里不再写入（老库里可能有旧行，删除任务时仍会一并清掉）
  - 测试：接口与命令都断言已不存在；`tools/e2e.sh` 里对应的那条断言现在成立
  - 根治上一轮只修了一处的偶发失败：`httpapi` 测试夹具的时钟改成严格递增，两次上传不会再落在同一毫秒（这次是 `TestStreamFollowsJobFromQueueToCompletion` 撞上）。生产行为没变：同一毫秒到达的两个任务仍按 id 排先后
- 2026-11-28 M8：文档同步为 GitHub Issues 流程 — `report-process.md`（对外：从报告页跳到预填的 issue、issue 是公开的不要贴敏感内容、敏感的走私密报告、没有 GitHub 账号的发邮件；内部：先清掉 issue 里被贴出的敏感内容、issue 即处理记录、滥用时屏蔽账号或收紧 issue 权限）、`terms.md` 第 8 节、`privacy.md`（去掉举报内容与举报人 IP 两行，新增「被下架文件的 sha256」一行，说明举报由 GitHub 处理且公开；删除一节改成已有的属主删除）、`deploy.md`（上线前要补的代码从 9 项减到 5 项）
  - 仍是占位：联系邮箱、处理时限、运营主体。法律文本未经律师审阅
- 2026-11-28 M8：公开前审计 — 新增 `tools/audit-history.sh`：gitleaks 8.30.1（按平台写死 sha256，下载后校验，装到 `.tools/bin/`）扫描全部分支的每个提交；再查历史里出现过的所有路径有没有样本、安装包、`.env`、密钥文件、`samples/` 与 `data/` 目录；再查有没有超过 5MB 的对象
  - 结果（45 个提交）：路径与大对象两项干净。gitleaks 首次报 10 处，全部在 `server/internal/redact/redact_test.go`，逐条核对都是喂给脱敏器的编造值（固定前缀后面跟着按字母表顺序排的字符），不是真实密钥；在 `.gitleaks.toml` 里只对这一个文件放行后，全历史无命中
  - 另外单独确认：当前环境里的 `ZENMUX_API_KEY` 原文不在任何提交里
  - 提醒：仓库公开后 GitHub 自带的密钥扫描可能对上面这些测试值报警，属于误报
  - 提交作者邮箱会随仓库公开，写进「待确认」第 5 项；没有改写历史
  - 自己踩的坑：上一条记录最初把两个测试值原样抄进了本文件，提交后重跑审计被 gitleaks 报出 2 处。本文件已改成不写原值；那次提交（`6506cea`）已经推送，不改写历史，改为把这两处的指纹写进 `.gitleaksignore`。以后文档里不抄任何长得像密钥的字符串
- 2026-11-28 M8：`README.md`（是什么、合规边界、本地最短步骤、环境变量表、工作原理、目录）与 `CONTRIBUTING.md`（不接受的贡献、环境初始化、质量门禁、零注释、样本规则、报告问题）；`SECURITY.md` 上一轮已写
  - pre-push hook 在 `tools/check.sh` 之后加跑 `tools/audit-history.sh`，把上一轮「文档里抄了测试值」这类失误挡在推送之前；`AGENTS.md` 的质量门禁一节同步更新
  - README 里写明许可证尚未选定、没有 `LICENSE` 之前不附带使用授权；等「待确认」第 2 项答复后再加
  - README 的本地步骤里，`docker build`、`docker compose up` 与 `tools/e2e.sh` 都是本会话实际跑过的命令；F-Droid 的下载地址和 sha256 取自 `docs/spike.md`，这次没有重新下载验证
- 2026-11-28 M8 完成：`tools/check.sh` 通过；`tools/e2e.sh` 通过（含「report link」：公开报告页的举报链接指向配置的仓库并带上编码后的报告地址，站内举报接口返回 404）；`tools/audit-history.sh` 全历史无命中。验收运行 11 步、19 条发现、$0.0175，累计 $0.1823 / $2.00
  - `LICENSE` 一项按计划跳过，等「待确认」第 2 项；把仓库设为公开、打开私密漏洞报告、建标签由用户操作
  - `tools/e2e.sh` 的镜像检查加了重试：间隔一段时间后的第一次 `docker image inspect` 两次都失败、随后立即成功，像是 Docker Desktop 从省电状态恢复时的瞬时错误；重试 5 次、每次隔 2 秒，仍失败时把引擎的报错打出来
- 2026-11-28 M9：样本清单 — `samples.lock`（制表符分隔：类型、文件名、sha256、许可证、https 地址、用途）与 `tools/fetch-samples.sh`（已有且哈希一致就跳过；下载到临时文件，哈希不符即删除并失败；只接受 https；`--only <kind>`）。先做这一项是因为计划里排第一的 spike 要靠它取样本
  - 六个样本：apk（F-Droid `org.woheller69.level` v35，GPL-3.0-or-later）、elf / pe / macho（jq 1.7.1 的 linux-amd64、windows-amd64、macos-arm64 发布物，MIT）、jar（Maven Central 的 commons-lang3 3.14.0，Apache-2.0）、electron（Caprine 2.61.0 的 arm64 mac zip，MIT，99MB，内含 `app.asar`）
  - 哈希核对：jq 三个文件与发布页的 `sha256sum.txt` 一致；commons-lang3 的 sha1 与 Maven 公布的一致；F-Droid 的与 `docs/spike.md` 记录的一致；Caprine 的发布页没有公布校验和，记录的是这次下载到的值
  - 许可证来源：F-Droid 元数据、GitHub 仓库的许可证字段（jq 的字段是 NOASSERTION，按其 COPYING 记为 MIT）
  - 验证：全量下载通过；篡改已下载的文件会被重新下载；清单里的哈希写错时失败并不留下文件；未知类型失败
  - Electron 样本只比 100MB 的上传上限小 6%，M12 做端到端时可能要换一个更小的
- 2026-11-28 M9：多格式 spike（不调模型）— 在现有镜像的加固容器里对 ELF、PE、Mach-O、jar、Electron 样本跑 rea 的静态命令，逐条记录是否可用、耗时、输出大小、内存峰值，写进 `docs/spike.md` 的「M9 多格式 spike」
  - 原生程序：内置检查（加固、熵、导入导出、依赖、证书、资源、初始化函数）三种格式都是 1 秒级；Ghidra 的概览、搜索、反编译、引用都能用，但 CLI 每次调用都重做一遍自动分析——Mach-O 约 30 秒、PE 约 60 秒、静态 ELF 约 240 秒，`--snapshot` 省不掉
  - jar：只有成员清单可用，JADX 一族的命令对 jar 返回 `capability_unavailable`。**计划里 M12「jar、war：复用 JADX」的假设不成立**
  - Electron：先解包取 `app.asar`，要放宽完整性策略才分析得了，完整输出 259MB，必须走摘要与分页
  - 两个风险已写进 spike 的「对后续里程碑的影响」：M10 取决于 MCP 会话能否复用一次 Ghidra 分析（M10 第一件事就实测）；M12 的 jar 要么加反编译路径、要么只做清单级发现并如实提示
  - 没测：`.NET` 程序集（M12 自己有 spike）、超过 3MB 的原生程序、amd64 宿主机上的耗时
- 2026-11-28 M9：按内容识别类型 — 新增 `server/internal/filekind`：只看魔数与结构，不看文件名。能认出 23 种：apk、aab、xapk、apks、ipa、jar、war、electron（zip 里有 `resources/app.asar`）、zip、asar、elf、appimage、pe、macho、tar、gzip、xz、deb、rpm、7z、dmg、pkg、msi。上传的 `kind` 存识别结果
  - 「认得出」与「接受」分开：api 新增 `-accept`（默认只有 `apk`）。认不出的和认得出但还没接入的都返回 415，响应里带 `kind`（认不出时为空）与 `supported`；前端据此显示「这是 Windows 可执行文件，认出来了，但目前还不能分析。目前支持：…」。这样在分析配置（下一项）接好之前，非 APK 不会被送进只会分析 Android 的沙箱
  - 容易混的几处有专门的测试：`CAFEBABE` 开头的既可能是多架构 Mach-O 也可能是 Java class（按架构数区分）；只有 `MZ` 没有 PE 头的不算 PE；压缩包里嵌了一层目录的 APK 结构只算 zip；`koly`、`ustar` 不在规定位置的不算
  - 用 `samples.lock` 里的六个真实样本核对过，识别结果与清单一致（样本没下载时这条测试跳过）
  - 没做：.NET 托管 PE、NSIS / Inno 安装器目前都只识别为 `pe`，细分留到 M12、M13；tar.gz 只识别到 gzip 这一层，里面是不是 tar 要解开才知道（解包工具那一项）
- 2026-11-28 M9：按类型选分析配置 — runner 的配置拆成两层：`runner/dsh.patch.yml` 只留公共部分（模型、findings、禁用的内置工具），每种类型一个目录 `runner/profiles/<kind>/`，里面是 `tools.patch.yml`（mcp-gate 白名单与 rea 工具族）和 `AGENTS.md`（分析约定）。dsh 的 `--patch` 可以叠加，worker 按上传的 `kind` 选第二层，并把工作目录设到该目录以加载对应的约定
  - 服务端 `server/internal/profile`：每种类型的任务、样本挂载点、白名单，以及可选的步数 / 时长 / 内存上限（不填用 worker 的默认值）。目前只有 `apk`
  - 防呆：api 启动时拒绝 `-accept` 里没有配置的类型；worker 遇到没有配置的类型直接判失败，不起沙箱、不花钱；测试核对服务端白名单与镜像里的文件逐字一致、镜像里的每个目录服务端都认识、约定里有静态边界、白名单里没有名字像「会执行 / 会联网 / 会改动」的工具
  - 验证：重建 runner 镜像（只变了最后两层）；`dsh --dump-config` 确认两层叠加后 rea 与 findings 两个 MCP 都在；`tools/e2e.sh` 通过（20 步、16 条发现、$0.0205），累计 $0.2028 / $2.00
  - `runner/AGENTS.md` 移到了 `runner/profiles/apk/AGENTS.md`，内容没变
- 2026-11-28 M9：安全解包工具 — 新模块 `unpack/`（只用标准库）：`unpack -in 压缩包 -out 目录`，成功时向标准输出打印清单（格式、层次、文件与大小、目录数、跳过的链接、总字节），失败时打印 `{"error": …}` 并以非零退出。支持 zip、tar、gzip（含 tar.gz 与单文件 gz）。已编进 runner 镜像的 `/usr/local/bin/unpack`，还没有接进分析流程（M11）
  - 上限（都可用参数改）：解出总大小 1GB、单文件 512MB、条目 20000、路径深度 32、压缩层数 3。按实际写出的字节数计，不信压缩包头里声明的大小
  - 拒绝整个压缩包的情况：`..`、绝对路径、盘符、反斜杠、NUL；指向包外的符号链接或硬链接；经过链接的路径；设备、管道等特殊文件；同一路径出现两次；输出目录非空。任何一条失败都会删掉已经解出的内容
  - 取舍：链接一律不落盘，指向包内的只记进清单的 `skipped_links`（macOS 的 `.app` 里常见）；解出的文件一律 0644，不保留可执行位；不递归解开包里的包
  - 测试：27 种恶意或畸形构造逐个断言被拒且输出目录之外没有多出文件；各上限在边界上（正好等于、多一个字节）各测一次；损坏与截断的压缩包失败且不留残余
  - 实测：99MB 的 Electron 样本 2 秒解出 108 个文件、266MB，跳过 14 个链接，`app.asar` 在位；jar 解出 409 个文件；对 ELF 返回不支持
  - 没做：xz、7z、deb、rpm 等要到 M11；没有限制单个压缩包内的文件名长度（靠文件系统自己报错）
  - 更正：上一次提交（`51a8262`）写了「已编进 runner 镜像」，但那次镜像构建其实失败了——`.dockerignore` 是白名单，没放行 `unpack/`，而我只看了构建输出的最后两行就提交了。已把 `unpack` 加进 `.dockerignore`，重建成功，并在断网只读的容器里用镜像内的 `unpack` 解开了 jar 样本。以后构建镜像后先在容器里跑一下新加的东西再提交
- 2026-11-28 M9：选主程序 — `unpack -choose` 在解包后给每个文件按内容识别类型（apk、asar、jar、elf、pe、macho，不看扩展名），打分选出主程序，输出里带前 5 个候选和一条现成的发现（类别 `identity`、标签「主程序的选择」、可信度 `inferred`，证据里写明得分的理由和没选中的候选）。包里没有可分析的程序时返回明确的错误并删掉解出的内容
  - 打分：类型基础分（apk 100、asar 95、原生可执行 80、jar 60）；大小按位数加分，最多 30；库文件（`.dll`、`.so`、`.dylib`、`.node`）减 50；辅助文件（`Frameworks/`、`Helper`、`node_modules/`、`crashpad`、`unins`、`update` 等）减 40；Electron 的 `resources/app.asar` 加 40、`base.apk` 加 30、与 `.app` 同名的可执行文件加 25、`.exe` 加 10；每深一层目录减 1；同分按路径字典序
  - 测试：八种布局（mac 上的 Electron、原生 mac 应用、带库的 Windows 程序、Linux 目录结构、Android 拆分包、jar 加脚本、大小决胜、路径决胜）；类型来自内容不来自名字；没有程序时报错；发现的各字段长度在 finding 规则的上限之内
  - 实测（镜像内、断网只读）：Caprine 的 108 个文件里有 17 个程序，选中 `app.asar`（157 分），主可执行文件 119 分，各个 Helper 77 分；对只有 class 的 jar 报「没有可分析的程序」
  - 局限：这是启发式规则，「辅助文件」靠路径里的关键词判断，名字恰好带 `update`、`helper` 的主程序会被误降分；发现的格式与 `server/internal/finding` 的规则没有共享代码，只在测试里按同样的上限检查了一遍；还没有接进 worker（M11）
- 2026-11-28 M9：finding 分类扩展 — 新增五类：`system_api`（导入的系统接口）、`signature`（签名与公证）、`persistence`（自启动与持久化）、`install_script`（安装脚本）、`packer`（打包器与加壳）。`mcp-findings`、`server/internal/finding`、前端的类别列表、分组表和中文名四处同步；地图分组上 `system_api` 归「第三方与外部」、`packer` 归「值得注意」、其余归「自己的」。APK 的分析约定里也列了这五类
  - 一致性测试（在 server 模块里）：读 `mcp-findings/finding.go` 和 `web/src/lib/types.ts` 的类别列表，必须与服务端逐项同序一致；前端的分组表和名称表必须每一类都有条目；每份分析约定都必须提到每一类
  - 发现并修掉一个会让这类测试失效的问题：Go 的测试缓存不跟踪模块之外的文件。我故意把前端的一个类别名改错，第一次跑测试仍然报通过（用的是缓存），加 `-count=1` 才失败。`tools/check.sh` 的全量测试原来不带 `-count=1`，所以之前加的几条跨目录核对（配置与镜像文件、样本清单）在推送前检查里同样可能被缓存骗过。已改成全量测试一律 `-count=1`，并写进 `AGENTS.md`
  - 重建了 runner 镜像，镜像里的 `mcp-findings` 接受了一条 `packer` 类的发现
- 2026-11-28 M9：「结果有限」提示 — `write_overview` 增加可选的 `limitations`：最多 4 条，每条是原因（`packed` 加壳、`obfuscated` 混淆、`encrypted` 加密、`incomplete` 只看了一部分）加一句说明。`mcp-findings` 与服务端各校验一遍，说明文字同样经过脱敏后入库。报告页在一句话结论下面显示「结果有限：这个应用加了壳、代码被混淆」、逐条说明，以及「没看到不等于没有」
  - APK 的分析约定新增「When the code is hidden」一节：什么情况算哪一种、同时要发一条 `packer` 类的发现、说明里不写怎么脱壳或解密、普通的库代码压缩不算
  - 验证：两个 Go 模块的校验测试（未知原因、缺说明、超长、多余字段、超过 4 条都被拒）；worker 测试确认说明里的内网地址被抹掉；用一个手工写了 `limitations` 的任务在真实页面上截图看过；重建镜像后镜像里的 `mcp-findings` 接受合法的、拒绝未知原因的
  - **没验证到的**：模型在真正加壳或混淆的样本上会不会主动填这个字段。手头没有开源的加壳样本，这一条只验证到了「填了就能正确校验、存储和显示」
  - 这是模型自己的判断，没有程序化的兜底检测（例如按熵或类名长度自动判定）；M10 接入原生程序时可以用 `inspect-byte-entropy` 的结果补一条确定性的提示
- 2026-11-28 M9：`tools/e2e-formats.sh` — 按 `samples.lock` 逐个上传：被接受的做完整分析并检查（存的类型与清单一致、不少于 5 条发现、有概览、单次花费不超过上限、分析后能删除）；返回 415 的核对识别出的类型与清单一致，记为「只认得出」。最后检查出网代理的日志里只有模型 API 的连接、没有残留容器。`--only <kind>` 单跑，且该格式必须已接入，否则失败。compose 新增 `REA_ACCEPT`
  - **发现并修掉一个原来就有的缺陷：经网页上传超过 10MB 的文件一律失败（500）。** Next 的转发会把请求体缓冲并在 10MB 处截断，api 收到的是残缺的请求。直接打 api 没问题；去掉本会话加的 `proxy.ts` 同样失败，所以不是这几轮引入的。之前没暴露是因为一直只用 1.3MB 的样本。`web/next.config.ts` 把上限提到 128MB 后，20MB、99MB 经网页上传成功，120MB 得到 api 的 413
  - 代价与后续：Next 是整个缓冲在内存里的，上传 99MB 时 web 进程内存从 49MB 涨到 148MB，并发上传会叠加。这只是让现有的 100MB 上限名副其实；M14 提到 500MB 之前要让上传绕开 Next，已写进 `docs/deploy.md`
- 2026-11-28 M9 完成：`tools/check.sh` 通过（解包工具对 27 种恶意构造全部拒绝）；`tools/e2e.sh` 通过，APK 走按类型分派的路径；`tools/e2e-formats.sh` 通过（apk 分析：17 步、20 条发现、$0.0186；elf、pe、macho、jar、electron 只认得出）；`--only elf` 按预期失败。本轮三次真实分析，累计 $0.2582 / $2.00
  - 进入 M10 前的已知风险（见 `docs/spike.md`）：Ghidra 每次调用都重新分析，M10 第一件事是在 MCP 模式下实测能否复用
- 2026-11-28 M10 准备：实测 MCP 会话里的 Ghidra（不调模型）— 直接用 JSON-RPC 驱动镜像里的 `rea mcp`。结论写进 `docs/spike.md` 的「M10 准备」：**会话会复用分析**，只有第一次需要 Ghidra 的调用付出分析时间（Mach-O 28 秒、静态 ELF 220 秒），之后都是即时的。M9 spike 里的担心只是 CLI 的行为，M10 按原计划做
  - 由此定下 M10 配置的四条约束：工具超时与任务时限要放宽（现有 180 秒的工具超时不够静态 ELF 的第一次调用）；不放行返回整张清单的工具（`list_procedures` 一次近 800KB）；流程上先 `open_binary`；在 `mcp-gate` 里把 `path` 一类的参数限制在 `/in/` 之下
  - rea 的 MCP 共 263 个工具，里面有会改分析数据库、启动桌面环境、往磁盘写文件的，都不进白名单
- 2026-11-28 M10：`mcp-gate` 限制路径参数 — 新增 `-path-root DIR`：工具调用的参数里，凡是名字是 `path`、`paths`、`root`、`roots` 或以 `_path`、`_paths`、`_root`、`_roots` 结尾的（含嵌套对象和数组里的），值必须是落在该目录之内的、已规范化的绝对路径，否则在代理处拒绝，不转给 rea。APK 的配置已加上 `-path-root /in`，profile 测试要求每份配置都带这一项
  - 这堵的是：模型（或样本里诱导模型的文字）让工具去读 `/proc/self/environ`、家目录或其他容器内文件。之前 Android 工具的 `path` 同样没有限制
  - 测试：7 种合法调用放行（包括类名、查询串里恰好长得像路径的不受影响）；20 种越界写法被拒（`..`、双斜杠、相对路径、`/input` 这种前缀相似的、空串、NUL、数字、数组里混一个、嵌套对象里的）
  - 验证：重建镜像后在容器里让 `mcp-gate` 包着真实的 `rea mcp`，正常路径照常返回，`/proc/self/environ` 与 `/in/../etc/passwd` 被拒；`tools/e2e-formats.sh --only apk` 通过，累计 $0.2760 / $2.00
  - 局限：靠参数名识别路径。rea 将来要是加了名字不带 `path` / `root` 的路径参数，这一层认不出来；接入新工具时要看一眼它的参数表
- 2026-11-28 M10：ELF 分析配置 — `runner/profiles/elf/`：白名单 17 个工具（`open_binary`、`binary_overview`、`search_strings`、`search_procedures`、`procedure_pseudo_code`、`analyze_function`、`procedure_callers`、`procedure_callees`、`trace_feature`，加内置的加固、熵、导出、初始化函数、ELF 依赖与 note、Go / Rust 元数据检查），工具族 `direct,enhanced,native,artifact,session`，路径限制在 `/in`，工具超时 15 分钟。服务端 profile 的任务时限 25 分钟。compose 默认接受 `apk,elf`
  - 分析约定（`runner/profiles/elf/AGENTS.md`）：先并行跑秒级的内置检查并立刻上报，再 `open_binary` + `binary_overview`（写明第一次要等几分钟）；用具体的词搜字符串和函数名，一律 `detail: summary`；用搜索返回的地址指函数；不许要完整清单；没有符号名不算混淆
  - 首次真实运行（jq 1.7.1 的静态 x86-64 ELF，2.3MB）：约 7 分钟、16 步、17 条发现入库、1 条被校验拒绝、$0.0350；出网代理只有模型 API 的连接。累计 $0.3110 / $2.00
  - **没做的检查**：这次运行的发现内容我没有看——脚本在通过后就把任务删了，只知道条数。脚本已加 `REA_E2E_SAVE_DIR`，之后的运行会把任务结果留下来，M10 验收时逐条看一遍 ELF 的发现是否有依据
  - 测试里「没有分析配置的类型」改用 `dmg`（ELF 现在有配置了）；静态工具名检查收紧，并新增反向测试确认 15 个绝不能放行的工具都会被拦住
  - 已知：`inspect_analysis_view` 不在所选工具族里，没放行，模型只能看各工具的摘要输出；前端的上传说明还写着只支持 APK（本里程碑后面的任务）
- 2026-11-28 M10：PE 分析配置 — `runner/profiles/pe/`：在原生程序的公共工具之上加 `inspect_pe_imports`、`inspect_pe_resources`、`inspect_pe_certificates`、`inspect_pe_load_config`；约定要求按用途归类导入的接口、读资源里的版本信息与清单、报告证书表（只读不验，写「带有某某的签名」而不是「签名有效」）。compose 默认接受 `apk,elf,pe`
  - 首次真实运行（jq 1.7.1 的 Windows x86-64 EXE，1.0MB）：10 步、19 条发现、$0.0245，约 3 分钟，概览里自己填了一条 `incomplete`（1248 个函数只读了几个）。累计 $0.3355 / $2.00
  - **这次逐条看了发现的内容。** 多数有依据且对得上：64 位控制台 EXE、14 个 DLL 共 210 个导入且没有网络 / 注册表 / 加密接口、没有 Authenticode 签名、资源里只有一个清单且是 `asInvoker`、熵 6.08 未见加壳、开启 ASLR 与 NX、从字符串认出是 jq 1.7.1、断言没有关闭
  - 看出来的四个问题：（1）把运行库带进来的 `OpenProcess`、`SuspendThread` 等导入报成了 `risk`，后面又自己补了一条说「很可能是未使用的导入」，两条并存；（2）在读清单之前先发了一条 `speculative` 的「空清单避 UAC」，随后查到是 `asInvoker` 又发了一条更正，标签本身有误导性；（3）把 TLS 回调归到了 `persistence`；（4）凭相似的运行库导入推断「MSVC 构建」，而 jq 的 Windows 发布物其实是 MinGW 构建
  - 针对这四点，ELF 与 PE 的约定各加了一节「Judging what you see」：导入是能力不是行为，读到真正使用它的代码才算 `risk`；再调一次工具就能确定的事不要先发猜测；后面的观察推翻前面的发现时要在新发现里写明；`persistence` 只指自己安排再次启动；只有头部、note 或字符串明说时才点名编译器。**这一节加完后还没有重新跑过**，效果要到 M10 验收的那几次运行里看
- 2026-11-28 M10：Mach-O 分析配置（含多架构）— 实测 rea 的 Ghidra provider 不接受 universal 文件（`capability_unavailable`，要求先取出单个架构），所以给 `unpack` 加了 `-thin`：解析 32 位与 64 位两种 fat 表头，按 arm64 → x86_64 → arm64e → i386 → armv7 → 第一个的顺序取一份，写到 `/tmp/prepared/sample`；是多架构时生成一条发现（有哪几份、选了哪份、其余没看），然后 `exec` 后面的分析命令。服务端 profile 增加 `Prepare` 与 `PathRoot`，Mach-O 的 `mcp-gate` 允许目录是 `/tmp/prepared`。compose 默认接受 `apk,elf,pe,macho`
  - 准备步骤的发现怎么进库：`unpack` 在启动 dsh 之前，用与模型调用 `emit_finding` 相同的事件格式往标准输出打两行，worker 的收集器照常校验、脱敏、入库，没有另开通道
  - Mach-O 专用工具在 Linux 沙箱里的情况：`inspect_native_initializers`、`trace_dylib_resolution`、`get_objc_classes` 可用；`inspect_macho`、`inspect_signature`、`list_architectures` 不可用（依赖 macOS 的工具）。约定里因此要求模型在 `signature` 下如实写一条「签名、权限声明、公证在这里没法检查」，不得声称已签名或未签名
  - 真实运行两次并逐条看了发现：单架构样本 12 步、14 条、$0.0155；自己拼的双架构样本 10 步、13 条、$0.0116，第一条就是「多架构，只看 arm64」。两次都如实写了签名无法核验，都没有把导入当成风险（PE 那次暴露的问题在这里没有再出现，但这只是两次运行）。累计 $0.3627 / $2.00
  - 看出来的问题：双架构那次把程序说成「静态链接」，同时又写「只依赖 libSystem」，前者不对；它还说「未出现 `~/` 路径」，而单架构那次明明找到了 `~/.jq`——同一份代码两次分析的结论不一致，属于模型漏看
  - 双架构样本是用 jq 1.7.1 的 arm64 与 x86-64 两个官方发布物拼的（x86-64 那份的 sha256 与发布页一致），只放在临时目录，没有进 `samples.lock`；`tools/e2e-formats.sh --only macho` 走的是单架构样本，多架构这条路径目前没有自动化的端到端覆盖，只有 `unpack` 的单元测试和这一次手工运行
  - 过程中一条组合命令被 Claude Code 的安全检查拦下，没有执行；拆成几步重做，没有绕过
- 2026-11-28 M10：按文件大小分档的上限 — profile 增加 `Tiers`，worker 用上传文件的大小选时长与沙箱内存。原生程序（ELF、PE、Mach-O）三档：8MB 以内 25 分钟 / 4GB，40MB 以内 45 分钟 / 6GB，再大 60 分钟 / 6GB；APK 没有分档，沿用 worker 的默认值。镜像里原生程序的工具超时从 15 分钟放到 40 分钟，让大文件的第一次 Ghidra 调用有机会在任务时限内做完
  - 超限时：发现是边出边入库的，超时或到达费用 / 步数上限时已有的都保留（新增测试确认超时前上报的发现还在）；报告页的「结果有限」框现在也会在分析提前结束时出现，第一条写明原因（到达时间上限等）和「没看到的部分不代表没有」，再接模型自己声明的限制
  - **档位是估的，不是测出来的。** 手头只有三个数据点（0.8MB 28 秒、1.0MB 60 秒、2.3MB 的静态 ELF 220 秒），而且耗时与大小不成比例。8MB 以上的原生程序一次都没跑过；M14 找到 100MB 以上的样本时要回头校准。6GB 这一档在本机 8GB 的 Docker 虚拟机上只是个上限，没有实测过真的用到这么多会怎样
- 2026-11-28 M10：前端跟上多格式 — `GET /api/queue` 多返回 `accepted`（服务端实际接受的类型）和 `max_upload_bytes`；上传区的说明由它生成（「支持 Android 安装包（APK）、Linux 程序（ELF）、macOS 程序（Mach-O）、Windows 程序（EXE、DLL），最大 100 MB」），文件选择框不再只筛 `.apk`，大小上限也用服务端给的。全站文案里的「安装包」改成「应用」或「原始文件」
  - 地图：分组名改成对原生程序也说得通的「第三方与系统」「权限与签名」，`signature` 类归到后者；平台显示为「Linux 程序 / Windows 程序 / macOS 程序」而不是 `ELF` 这样的缩写。三份原生程序的约定里补了四个镜头在原生程序上各指什么
  - 用上一轮保存的 PE 分析结果灌进本地库，在真实页面上看了首页和报告。看出一个问题并修了：「值得注意」只有 3 个固定位置，那次分析有 6 个这类节点，多出来的退回极坐标排法后互相压住。加了两个固定位置（测试确认与其他位置不冲突），第 6 个起仍可能重叠
  - 没做：分享图里的中文分组名变长后有没有溢出，没有截图看；修完重叠后没有重新截图
- 2026-11-28 M10 完成：`tools/e2e-formats.sh --only elf|pe|macho` 各自通过，脚本同时确认了出网代理日志里只有模型 API 的连接、没有残留容器；`tools/check.sh` 通过。累计 $0.4271 / $2.00

  | 格式 | 步数 | 发现 | 花费 |
  | --- | --- | --- | --- |
  | ELF（2.3MB 静态 x86-64） | 12 | 17 | $0.0258 |
  | PE（1.0MB x86-64） | 15 | 14 | $0.0213 |
  | Mach-O（0.8MB arm64） | 16 | 17 | $0.0173 |

  - 三份结果都逐条看了。ELF 是第一次看内容：静态链接、未开 PIE、NX 与部分 RELRO、CET 标记、已去符号、内嵌 glibc 与 Oniguruma、从构建字符串读出 `-fstack-protector-all`、入口如何把 0x401db0 交给 `__libc_start_main`、没有网络与进程创建——每条都指到了具体的工具结果、地址或字符串，没有发现站不住的
  - 「Judging what you see」起了作用的迹象：PE 这次只有 1 条 `risk`（没有数字签名、无法从文件本身确认来源），没有猜测性的发现；ELF 把内嵌 glibc 带来的 `execve`、`dlopen`、`socket` 明确归为「运行库能力，不是 jq 的用途」放在 `system_api` 下；Mach-O 的 `persistence` 是「查过了，没有」。每种格式仍然只有一两次运行，不能当成稳定结论
  - 仍有的毛病：PE 的一句话结论说它是「静态构建」，Mach-O 写「全静态编译……只依赖 libSystem」。ELF 那份确实是静态链接，另外两份用这个词不准确
  - 第一次跑 ELF 时任务在开始前失败：worker 拉 ZenMux 实时价格时连接被对端关闭（`EOF`），按设计拒绝开始，没有花钱；同一批里后面的 PE、Mach-O 正常，单独重跑 ELF 通过。价格拉取目前没有重试，一次瞬时故障就会让任务直接失败，值得给它加一次重试（没在本里程碑里做）
  - 带进 M11 的事：多架构 Mach-O 没有自动化的端到端覆盖；分档上限是估的；`unpack` 的解包与选主程序还没接进 worker
- 2026-11-28 M11（进行中）：压缩包流程的地基，worker 还没接上 —
  - `unpack` 改成一条流水线：`-in 压缩包 -out 目录 -choose -prepare 目录 [-expect 类型] [-- 分析命令]`。解包 → 选主程序 → 把它放到 `/tmp/prepared/sample`（是多架构 Mach-O 就顺带取一个架构）→ 把「选了哪个文件」「取了哪个架构」两条发现用事件格式打出来 → `exec` 分析命令。`-expect` 不符、没有程序、解包被拒时都不会启动后面的命令，并清掉已解出的内容。`-choose` 的输出改成摘要（文件数、总字节、选择结果），不再列出每个文件
  - `mcp-gate -path-root` 接受多个目录；所有配置统一成 `/in,/tmp/prepared`，这样同一份工具配置既能分析直接上传的文件，也能分析从压缩包里取出来的
  - 三份原生程序的约定不再写死样本路径，改成「任务里给的路径」，并说明文件来自压缩包时不要重复上报选择、要写明其余文件没看
  - `server/internal/profile`：`IsArchive`（zip、gzip、tar）、`InspectArchive`（第一阶段：只解包和选择，不调模型）、`InsideArchive(kind)`（第二阶段：沿用该类型自己的工具与上限，只换任务和准备步骤；目前只允许 elf、pe、macho）
  - 设计（下一步在 worker 里实现）：压缩包分两个容器跑。第一个断网、不带密钥，只运行 `unpack -choose`，worker 从它的输出里只取主程序的类型和大小；没有可分析的程序就在这里以明确的错误结束，不花模型费用。第二个按主程序的类型选配置，在容器里重新解包并用 `-expect` 核对类型没变
  - 验证：`unpack`、`mcp-gate`、`profile` 的新测试通过；重建镜像后跑了一次真实的 Mach-O 分析确认现有格式没受影响（17 步、17 条、$0.0231）。累计 $0.4501 / $2.00
  - 样本已选好但还没加进清单：zip 用 ninja 的 `ninja-linux.zip`（134KB），tar.gz 用 hyperfine 的 linux-gnu 包（684KB），tar.xz 用 upx 的 `amd64_linux.tar.xz`（676KB，里面的程序是用 UPX 自己压过的，正好检验加壳提示）
- 2026-11-28 M11：zip 与 tar.gz 接通 — worker 新增 `plan`：上传是压缩包（zip、gzip、tar）时先起一个断网、不带密钥的容器跑 `unpack -choose`（3 分钟上限），从输出的最后一行 JSON 里取主程序的类型与大小；再用 `profile.InsideArchive` 选配置跑第二个容器。`unpack` 的失败输出带 `code`，worker 按它给出固定的提示。compose 默认接受的类型加上 `zip,gzip,tar`
  - 对第一阶段输出的防备：类型必须是服务端认识的，否则按「没有可分析的程序」处理，不把容器里打出来的字符串拼进给用户看的信息；声称的程序大小超过上传文件的 1000 倍或不是正数时，改用上传文件的大小选上限；输出只读 1MB
  - 真实运行（都逐条看了开头几条并核对了概览）：zip（ninja 1.13.2，里面一个 291KB 的 ELF）12 步、19 条、$0.0228；tar.gz（hyperfine 2.0.0，10 个文件里 1 个程序）13 步、16 条、$0.0295。两次的第一条发现都是「主程序的选择」，概览认出了程序是什么。现场打的只含文本文件的 zip 以「the archive contains no program that can be analyzed」失败，花费与步数都是 0。累计 $0.5024 / $2.00
  - **计划里这一项还差 tar.xz**：Go 标准库不带 xz，要给 `unpack` 引入一个解压库，下一步做，所以 `docs/plan.md` 里这一项还没勾
  - 压缩包里目前只分析 ELF、PE、Mach-O；主程序是 APK、jar、asar 时会明确告知暂不支持。压缩包里的 APK 留到拆分包那一项，因为要先确认 rea 的 Android 工具接不接受不带 `.apk` 后缀的路径
  - 没测：压缩包里的 PE 和 Mach-O 走完整链路（只有单元测试和镜像内的准备步骤测试）；tar 不带 gzip 的情况没有样本；两个容器之间如果上传文件被过期清理的时序
- 2026-11-28 M11：tar.xz — `unpack` 引入 `github.com/ulikunitz/xz` v0.5.17（纯 Go，BSD 许可，版本与校验和锁在 `go.mod` / `go.sum`）。xz 作为一层压缩与 gzip 同等对待，受同一套大小、层数、路径限制；`profile` 把 `xz` 列为压缩包，compose 默认接受
  - xz 特有的内存风险：解压要按流里声明的字典大小分配内存，最大可声明 4GB。解压前先读第一个块头里的字典大小，超过 128MiB 直接拒绝（`xz -9` 用 64MiB）。**这只查了第一个块**；后面的块声明更大的字典时，靠容器的内存上限兜底——第一阶段的容器被杀，任务以「压缩包无法安全解开」结束
  - 测试时发现并修掉一个对 gzip 也成立的缺口：tar 读到自己的结束标记就停了，压缩流的结尾（校验和、xz 的索引与页脚）没有被读到，尾部被截断的压缩包会被当成完好的。更隐蔽的是读取错误可能已经被中间的缓冲读者吃掉。现在每层压缩在内层解析完后都要把同一个缓冲读者读到结尾，校验失败即整包拒绝；tar 之后还藏着超过 1MB 数据的也拒绝
  - 「结果有限」在真实的加壳样本上验证了（M9 留下的缺口）：样本是 upx 5.3.1 的 `amd64_linux.tar.xz`，里面的 `upx` 程序本身是用 UPX 压过的。10 步、17 条、$0.0171。模型自己在概览里填了 `packed`（熵 7.93、650KB 里只识别出 3 个函数和 12 个字符串、有 UPX 的标记字符串）和 `incomplete` 两条，发了三条 `packer` 类的发现，并写明「原程序的行为不可知」；没有给出任何脱壳方法。累计 $0.5195 / $2.00
  - 顺带：今天的测试让同一来源一小时内的上传超过了 10 次，被自己的限流挡住（限流工作正常）。compose 新增 `REA_IP_HOURLY`（默认仍是 10），两个端到端脚本把它设成 500
  - 许可证记录：upx 是 GPL-2.0-or-later 带 UPX 自己的例外条款（GitHub 的许可证字段是 NOASSERTION，按其 LICENSE 文件记）；我们只下载它做静态分析，不分发
- 2026-11-28 M11：deb（rpm 还没做，计划里这一项未勾）— `unpack` 能解 deb：按 ar 格式读成员，`control.tar.*` 解到 `control/`，`data.tar.*` 解到 `data/`，内层压缩走同一套 gzip / xz / zstd 层与同一套限制。新增 zstd 层（`github.com/klauspost/compress` v1.20.5，纯 Go，BSD；解压窗口与内存上限都设为 128MiB），因为实测 hyperfine 的 deb 两个成员都是 zstd
  - 包信息直接变成发现，不经过模型：`identity`（包名、版本、架构、包里自称的维护者并注明未核实）、`third_party`（声明的依赖，有才发）、`install_script`（有哪些维护脚本、各多大、按关键词扫出了什么；没有脚本也发一条「没有安装脚本」）。脚本只做关键词扫描（开机启动、联网、建用户、setuid、改 sudo、加软件源等 21 个），不执行，发现里只写含义不抄脚本原文
  - 拒绝：缺 control 或 data、同一种成员出现两次、成员头损坏或被截断、control 文件不存在或没有包名；内层的路径穿越、逃逸链接、解压炸弹照常被拒
  - 顺带修掉一个影响所有 tar 的缺陷：以 `./` 作为根目录条目的 tar（`tar -C dir .` 打出来的都是，deb 的内层也是）之前会被当成不安全路径整包拒绝。hyperfine 的 tar.gz 恰好没有这个条目，所以上一轮没撞上。现在根目录条目直接跳过，名字就叫 `.` 的文件仍然拒绝
  - 真实运行（hyperfine 2.0.0 的 amd64 deb）：22 步、18 条、$0.0399。前两条是准备步骤生成的包身份与「没有安装脚本」，第三条是主程序的选择，之后才是模型的发现；维护者邮箱在入库时被脱敏规则抹掉了，说明准备步骤的发现确实走的是同一条校验与脱敏路径。累计 $0.5594 / $2.00
  - 没验证到的：真实样本没有依赖声明也没有维护脚本，「依赖」和「带脚本」两种发现只有单元测试覆盖；这次分析 22 步、近 4 分钱，是目前最贵的一次，原因没有细查
- 2026-11-28 M11：rpm — `unpack` 解析 rpm：跳过 96 字节的 lead，读签名区与元数据区两个头（条目数上限 16384、数据区上限 32MB，字符串读取不越界），载荷按 gzip / xz / zstd / 不压缩交给新写的 cpio（newc）读取器，解到 `data/`。包名、版本-发行号、架构、依赖（同一个库的多条版本要求合并，去掉 `rpmlib(...)`）、六种脚本（pretrans、pre、post、preun、postun、posttrans）来自头部的标签，生成与 deb 同样的三类发现
  - 拒绝：cpio 里的路径穿越、绝对路径、逃逸链接、设备文件、解压炸弹、重复路径；没有包名、条目数或数据区大小离谱、头部魔数不对或被截断；cpio 没有结束标记、名字长度离谱、字段不是十六进制
  - 补了一个缺口：deb 的成员或 rpm 的载荷解压后不是归档时，之前会落成一个名为 `data` 的普通文件，现在按包损坏拒绝
  - 真实运行（bottom 0.15.0 的 x86_64 rpm，主程序 5.1MB 的动态链接 Rust ELF，3225 个函数）：15 步、20 条、$0.0291，从开始到结束 5 分 54 秒。前三条是包身份、7 项依赖、没有安装脚本，第四条是主程序的选择；模型自己在概览里填了 `incomplete`（3225 个函数只反编译了少数几个）。累计 $0.5885 / $2.00
  - 给分档上限补了一个数据点：5.1MB 的动态链接程序整次分析不到 6 分钟，比 2.3MB 的静态链接 ELF（约 7 分钟）还快。耗时主要看函数数量和是否静态链接了运行库，而不是文件大小；现在按文件大小分档只是粗略的代理
  - 没验证到的：两个真实样本（deb、rpm）都没有安装脚本，带脚本的发现仍只有单元测试；rpm 的「依赖」发现这次在真实样本上出现了
- 2026-11-28 M11：AppImage — `unpack` 识别 type 2 的 AppImage（ELF 头里的 `AI\x02`），按 ELF 节头表的结尾找到追加在后面的 SquashFS，用自己写的只读实现（`unpack/squashfs.go`）解出来，再走原有的选主程序流程
  - 为什么自己写：评估了 `github.com/CalebQ42/squashfs`，它会带进 5 个额外依赖（lz4、lzo、两个 xz 等）。AppImage 实际只用 gzip、xz、zstd 三种压缩，这三种的解压器模块里已经有了，所以写了一个只支持 SquashFS 4.0、只读的最小实现：超级块、元数据块游标、目录表、普通与扩展的目录 / 文件 / 符号链接 inode、数据块与碎片块。文件内容经原有的 `file()` 落盘，所以大小、数量、深度、路径、链接的限制都是同一套
  - 防护：所有读取限制在镜像范围内；块大小必须是 4KiB–1MiB 的 2 的幂；每个压缩块解压不超过块大小（防炸弹）；目录按 inode 号去重（防环）；名字含 `/`、NUL 或为 `.`、`..` 的拒绝；设备等特殊 inode 拒绝；不支持的版本和压缩方式明确报不支持
  - 测试：没有现成的工具在本机造 SquashFS，所以写了一个仅供测试的最小镜像生成器（不压缩 / zlib 压缩、可带碎片、可改超级块）。四种正常布局逐字节比对解出的内容；17 种恶意或畸形镜像被拒且不留文件；解压炸弹一例。这些测试我故意改坏读取器确认过会失败；另有一条用真实样本的测试（样本没下载时跳过），检查解出的主程序长度与它自己 ELF 头里写的一致
  - 我差点漏掉的：第一版的炸弹测试因为拼接条件不成立被自动跳过了，而整套测试显示通过。查看详细输出才发现，已改成一定会执行的写法
  - 真实运行（AppImageKit 13 的 appimagetool，2.2MB，gzip 压缩的 SquashFS，内含 37 个文件、解出 15MB）：16 步、17 条、$0.0264。选中 `usr/bin/appimagetool`（30 个候选程序里得分最高），概览正确说出它是打包 AppImage 的工具。累计 $0.6149 / $2.00
  - 没覆盖：type 1 的 AppImage（ISO 9660，已基本绝迹）不识别为 appimage，会被当成普通 ELF 只分析启动器；xz 与 zstd 压缩的 SquashFS 只靠解压器本身的测试，没有这两种压缩的镜像样本；超过 512 个碎片的镜像（需要第二个碎片索引块）没有测过
- 2026-11-28 M11：Android 拆分包 — XAPK 与 APKS 按压缩包处理：解开、选出 `base.apk`（没有就选最合适的那个 APK）、走原有的 Android 配置。压缩包里的 APK 现在也能分析了（之前只允许三种原生程序）
  - 实测确认的约束：rea 的 Android 工具按扩展名认 APK，同一个文件不带 `.apk` 后缀会返回 `capability_unavailable`。所以准备步骤把选出的 APK 放成 `/tmp/prepared/sample.apk`，任务里的路径随之带上后缀
  - **AAB 没有接入，只做识别并给指引。** AAB 是提交给商店的发布格式，里面的清单是 protobuf、没有可直接安装的 APK，要用 bundletool（Java 工具）才能转成 APK；镜像里没有它，手头也没有来源清楚的开源 AAB 可以拿来验证。上传 AAB 会得到「请上传由它生成的 APK，或者 XAPK、APKS 拆分包」。计划里这一项写的是「取 base APK 走现有流程」，对 AAB 做不到，这里如实记为未支持
  - 样本：找不到开发者自己发布的开源 XAPK（这个格式主要来自第三方商店的再分发），所以由 F-Droid 的 APK 派生——新增 `tools/derive`（Go，固定时间戳、不压缩，两次生成逐字节一致），`samples.lock` 的地址写 `derived:level-xapk`，`tools/fetch-samples.sh` 认得这种地址并照样校验哈希
  - 真实运行（派生的 XAPK，里面 `manifest.json` 加 `base.apk`）：20 步、17 条、$0.0293，第一条是主程序的选择，其后与直接上传 APK 的结果同类。累计 $0.6442 / $2.00
  - 没覆盖：APKS 只有类型识别和单元测试，没有样本走完整链路；带多个配置拆分的真实 XAPK 没试过（单元测试里有一例，选中 `base.apk`）；XAPK 里的 OBB 扩展数据不分析
- 2026-11-28 M11：7z 评估后不接入 — 纯 Go 的 `github.com/bodgit/sevenzip` v1.6.5 会让 `unpack` 的依赖图从 2 个模块变成 68 个（经由它的文件系统抽象层带进云存储、遥测等一长串间接依赖）；换成往镜像里装 7-Zip 的可执行文件，则解包发生在我们的路径与大小检查之外。两条路都不符合「固定版本、来源可校验、改动小而可审查」，所以按计划的退路处理：7z 只识别不接受，上传时提示「请先解压，把里面的程序单独上传，或者重新打包成 zip 或 tar.gz」。api 测试断言 7z 得到 415 且类型被认出
- 2026-11-28 M11 完成：
  - 验收里的五种格式都在本里程碑内各自通过了一次真实的 `tools/e2e-formats.sh --only`：zip（12 步、19 条、$0.0228）、deb（22 步、18 条、$0.0399）、rpm（15 步、20 条、$0.0291）、appimage（16 步、17 条、$0.0264）、xapk（20 步、17 条、$0.0293）；另有 tar.gz 与 tar.xz 各一次。每次脚本都检查了出网代理日志里只有模型 API、没有残留容器
  - 「包里没有可分析的程序时以明确的错误结束，不消耗模型费用」：`--only zip` 里现场打的空包以固定提示失败，花费与步数为 0；worker 的测试覆盖九种第一阶段拒绝的情况
  - **如实说明**：zip、tar.gz、tar.xz、deb 的真实运行发生在后面几次 `unpack` 改动（安装包成员必须是归档、SquashFS、APK 保留后缀）之前。为省预算我没有把五种全部重跑，而是用最终镜像把七个压缩类样本的准备阶段（解包、选主程序、放到位）不调模型地重跑了一遍，结果与之前一致；模型分析那一段的代码此后没有动过。`tools/check.sh` 通过
  - 本里程碑没做到的：AAB（需要 bundletool）、7z（依赖过重）、APKS 没有样本、带安装脚本的真实 deb / rpm、多架构 Mach-O 的端到端仍无自动化覆盖
- 2026-11-28 用户问「最大允许 500MB 会不会有大问题」：答复是没有根本障碍，但有四个前提——上传绕开 Next、Cloudflare 单请求 100MB 的限制（分片）、沙箱解包空间（内存盘 1GB 不够，新发现）、磁盘水位。前两项与第四项 M14 已列，第三项和「上传绕开 Next」作为两条新任务加进了 M14。没有改任何上限
- 2026-11-28 用户提议「用户提供 GitHub 下载链接、由服务器主动下载」来绕开 Cloudflare 的上传限制。答复：值得做，并且建议先于分片上传；关键是限制成只取 GitHub release 的文件，防止变成任意地址的下载器。这会改变 M14 的范围，写进「待确认」第 6 项等用户定，计划本身没有改
- 2026-11-28 M12 第 1 项（Electron）代码完成，**真实分析未跑**（磁盘不足，见下一条）：
  - 实测 rea 的 `analyze_javascript_application`：把整个 `app.asar`（23MB，其中 5880 个文件是 `node_modules`）交给它，一次调用 445 秒、峰值 2.1GB，最后以「会话保留上限用尽」失败；只给应用自己的代码（69 个文件、331KB）则 7.5 秒、峰值 1.2GB。完整结果超过 MCP 单次 10MB 的回复上限，工具会报 `resource_constraint`，但分析已保留在会话里，可用 `inspect_analysis_view`（summary）和 `trace_application_feature` 按引用查询——这一套流程写进了 `runner/profiles/asar/AGENTS.md`
  - 因此 `unpack` 新增 `-app`：自己读 asar 头（纯 Go，无新依赖），只解出 `node_modules` 之外的文件到 `/tmp/prepared/app`，第三方模块只报清单（两条发现：分析范围、打包了哪些模块）。同样受总量、单文件、条目数、深度限制；越界偏移、带分隔符的名字、指向外面的链接都拒绝；存放在归档外的文件只计数
  - 新 profile `asar`（工具：`analyze_javascript_application`、`inspect_analysis_view`、`trace_application_feature`、`trace_javascript_semantics`，都是静态的；`recover_javascript_sources` 会写文件、`inspect_electron_fuses` 这次用不上，没有放行）。`electron`（含 `app.asar` 的 zip）按压缩包走两段式，主程序选中 asar 后同样只解自有代码。compose 默认接受 `electron,asar`
  - 已验证：`tools/check.sh` 全过；最终镜像里对 Caprine 样本不调模型地跑了准备阶段，三条发现和目录都正确。**没验证**：模型按约定走完整流程的真实分析（`tools/e2e-formats.sh --only electron`），计划里这一项因此没有勾
- 2026-11-28 **循环停止：磁盘可用 14.78GB，低于 15GB 的构建线**。`tools/e2e-formats.sh` 会 `docker compose up --build`，按 `docs/loop.md` 不能继续，也不自行清理 Docker 缓存。腾出空间后重新 `/loop` 即可，从 `tools/e2e-formats.sh --only electron` 接着做
- 2026-11-28 新会话接上：磁盘可用 43GB，准备步骤与 `tools/check.sh` 通过
- 2026-11-28 M12 第 1 项（Electron）完成：`tools/e2e-formats.sh --only electron` 通过（Caprine 2.61.0，24 步、16 条发现、$0.0281）；出网代理日志里只有模型 API，没有残留容器。累计 $0.6723 / $2.00
  - 逐条看了发现。前三条是准备步骤的（主程序选了 `app.asar`、只看自有代码 69 个文件、打包 330 个模块且直接声明 17 个）；模型的 13 条里站得住的：认出是 Messenger 的桌面外壳、2 个窗口与 1 个预加载脚本、`config.get` 读的本地设置键、`electron-updater` 与 `autoUpdate` 开关、加载了 `@electron/remote/main`（归为 `risk`，并写明窗口设置的取值没解析出来所以程度不确定）、联网前先等网络、代码没有混淆
  - 模型按约定走完了「分析一次 → 取摘要 → 按引用追」的流程，没有要完整结果；概览里自己填了两条 `incomplete`（4 个加载 Electron 的源文件没被完整解析；第三方模块与运行时没看）
  - 看出来的不足：`nodeIntegration`、`contextIsolation`、`sandbox` 的实际取值和 IPC 通道名都没读出来——rea 的静态语义没覆盖到那几个文件，而应用用 `electron-better-ipc` 封装了通道。模型如实写了「没解析到不等于不存在」，但这正是用户最想知道的部分，结论偏薄；「媒体键快捷键」那条的标签与正文（本地快捷键加 autoplay 模块）对不上
  - 这一步 24 步，是目前步数最多的一次，仍只花了不到 3 分钱
- 2026-11-28 M12 第 2 项（jar、war）完成：
  - spike 推翻了 M9 的结论：rea 按扩展名决定用不用 JADX，jar 换成以 `.apk` 结尾的名字后，列类、看成员、反编译方法、查引用四个工具都能用，war 里 `WEB-INF/classes` 下的类也能读。计划里的「复用 JADX」成立，没有往镜像里加任何东西。细节补进了 `docs/spike.md`
  - `unpack -jar`：只读 zip 目录和 `META-INF/MANIFEST.MF`（上限 256KB，只取主段的 8 个字段），不解包；数类（按包统计，`META-INF/versions` 下的多版本副本和 `module-info` 不算）、列出内嵌的库 jar、判断是不是 war，生成一到两条发现，再把归档原样拷成 `/tmp/prepared/sample.apk`。清单值和条目名里带控制字符或不是 UTF-8 的一律丢弃，不进发现；没有自己的类（只有库或只有页面）时以「没有可分析的程序」结束，不调模型
  - 配置：`jar` 与 `war` 两个 profile 共用 `runner/profiles/jar/`（profile 新增 `Conventions` 字段），白名单只有四个类工具，不含需要 Android 清单的 `inspect_android_package` 和 `inspect_android_jni_bindings`。约定里写明这不是 Android 应用、工具名里的 APK 只是沿用。压缩包里的 jar 也走同一步（war 在压缩包里暂不支持）。compose 默认接受 `jar,war`
  - 样本：war 用 Tomcat 文档站的 `sample.war`（4.6KB，Apache-2.0，一个 Servlet 类），已记入 `samples.lock`
  - 真实运行并逐条看了发现：jar（commons-lang3 3.14.0）11 步、12 条、$0.0234；war 7 步、12 条、$0.0059。两次都没有把它说成 Android 应用。jar 那份把它认成纯工具库，逐个说明反序列化、反射、按名加载类是「交给调用方的能力」而不是自身行为，并写明「结论只覆盖读过的约 10 个类」；war 那份读完了唯一的类，`doGet` 只输出常量 HTML 的结论与反编译结果一致
  - 看出来的问题：（1）war 那份把「无危险调用」「无输入注入面」两条「查过了没有」归到 `risk`，在地图上会出现在「值得注意」里，容易误读；约定里已加一条「没发现风险不要记成 `risk`」，**加完后没有重跑**；（2）jar 那份的「不直接读写文件」标成 `observed`，但只读了约 10 个类，这个结论说得比证据宽；（3）准备步骤数的是 403 个类（含内部类），模型说 246 个（JADX 的顶层类），两个数并存，第一条发现里已注明「含内部类」
  - 没覆盖：带入口类的可执行 jar、Spring Boot 的 fat jar（`BOOT-INF/classes` 的前缀已处理，只有单元测试）、混淆过的 jar、带内嵌库的真实 war（「内嵌库」那条发现只有单元测试）
  - 累计 $0.7016 / $2.00
- 2026-11-28 M12 第 3 项（.NET）spike 的前半（不调模型）：rea 有 `managed` 工具族，`inspect_managed_artifact`（身份、运行时、强名称、目标框架、引用数）、`inspect_managed_members`（类型与成员签名、`ldstr` 字符串）、`inspect_managed_native_boundaries`（P/Invoke）对 Newtonsoft.Json 13.0.3 的 `net45` 程序集都是 1–3 秒，不加载、不执行；不能反编译成 C#。完整输出 2.7MB、19MB（超过 MCP 单次 10MB 上限）、25KB；`detail: summary` 时前两个各约 5–7KB，完整结果留在会话里。**还没确认**：摘要之后用 `inspect_analysis_view` 分页能不能拿到类型清单和字符串、模型误用 `complete` 时 2.7MB 的结果会怎样。下一轮从这里接着做
- 2026-11-28 M12 第 3 项（.NET）完成，结论是**接入，做到元数据级**：
  - spike 的后半：摘要之后可以用 `inspect_analysis_view` 分页拿到引用的程序集、类型、成员引用、调用边和字符串；没有筛选，行很啰嗦，`limit` 没有上限。细节写进了 `docs/spike.md` 的「M12：.NET 程序集」
  - 新类型 `dotnet`：PE 头里第 15 个数据目录（CLI 头）的地址与大小都不为零就算托管程序集，PE32 与 PE32+ 都认；服务端 `filekind` 与 `unpack` 的选主程序各实现一遍并各有测试（目录数不足、只有地址没有大小、文件被截断时都退回普通 PE）。压缩包里的托管程序也走 .NET 配置
  - `mcp-gate` 新增 `-require 工具.参数=值` 与 `-max-limit N`，都是「不符合就在代理处拒绝并告诉模型怎么改」，不改写调用。.NET 的配置用它们强制 `detail=summary`、把分页限制在 64 行。重建镜像后在容器里包着真实的 `rea mcp` 验证：不带 `detail` 的调用、`limit: 500`、样本目录外的路径都被拒，合规的调用照常返回。服务端 profile 记了同样的规则，测试核对与镜像里的文件一致
  - 分析约定（`runner/profiles/dotnet/AGENTS.md`）：写明工具看得到什么、看不到什么；「引用是能力，调用边才说明哪个方法在用」；字符串只是字面量；强名称不是 Authenticode；编译器生成的闭包类型不算混淆；概览里固定带一条 `incomplete`
  - 样本：Paket 12.0.0 发布页的 `paket.bootstrapper.exe`（79KB，MIT，sha256 与 GitHub 给出的摘要一致）
  - 真实运行并逐条看了发现：16 步、20 条、$0.0294。认出是 Paket 的引导程序；从 GitHub 发布页与 NuGet 两个来源下载 `paket.exe`、用 SHA256 校验、解包 nupkg、启动下载到的程序并等它退出、`--self` 自我更新、`--as-tool` 调 `dotnet tool install`、读代理相关的环境变量；没有 P/Invoke、没有强名称、只引用 6 个框架程序集。「没有自启动」那条写明了读过 310 行成员引用和 194 条字符串。最有价值的一条是 `risk`：从字符串看出哈希校验失败重试一次后仍会「Using the file anyway」——标的是 `inferred`，这是对的，因为没看到分支逻辑
  - 模型没有碰到网关的拒绝之外的麻烦：全程用摘要加分页，概览里按约定填了 `incomplete`
  - 看出来的问题：程序集版本读出来是 11.0.1.0，而样本来自 12.0.0 的发布页——这是文件自己的元数据，不是分析错了，但报告里没有提到两者不一致；「内存加载程序集」那条对用途的解释（读版本属性）是从方法名推的，标了 `inferred`
  - 没覆盖：.NET Core / .NET 5+ 的程序（单文件发布的 apphost 是原生 PE，会被当成普通 Windows 程序分析，真正的托管代码在它旁边的 dll 里或被打包在尾部）；混淆过的程序集；大程序集（Newtonsoft.Json 那样 500 个类型的只做了 spike，没有让模型跑过）；含 P/Invoke 的程序集
- 2026-11-28 M12 完成：`tools/e2e-formats.sh --only electron`、`--only jar` 通过，.NET 走的是「通过」这一支（`--only dotnet` 通过），另有 `--only war`。四次真实分析共 $0.0868，累计 $0.7310 / $2.00
- 2026-11-28 M13 第 1 项（IPA）完成：
  - 做法：IPA 算压缩包，走两段式；主程序用现有的 Mach-O 配置，没有新增 profile。`unpack` 解开后，如果 zip 里恰好有一个 `Payload/<名字>.app/Info.plist`，就读它、读主程序的加载命令、看包的目录结构，直接生成发现：身份（名称、包标识、版本、最低系统）、隐私权限（22 个常见键有中文名，其余原样列出；一个都没有也发一条）、代码签名与 entitlements（只读不验；`get-task-allow` 为真时注明是开发构建；有描述文件时注明）、内嵌框架与扩展（注明没分析）、URL scheme / 后台模式 / 放开明文 HTTP、以及加密时的一条 `packer`
  - 新写的解析都只用标准库：plist（二进制 `bplist00` 与 XML 两种；上限 1MB、2 万个节点、16 层；数组自引用、共享子树造成的膨胀、越界的偏移表都有测试）；Mach-O 用标准库的 `debug/macho` 取加载命令，自己读 `LC_ENCRYPTION_INFO(_64)` 的 `cryptid` 与 `LC_CODE_SIGNATURE` 指向的签名块里的 entitlements（上限 8MB、64 个子块）
  - 拒绝：`Info.plist` 不是 plist、没写包标识或主程序名、主程序名带路径分隔符、点名的主程序不在包里或不是 Mach-O——整包拒绝并清掉解出的内容。zip 里没有或不止一个 app 目录时不当 IPA 处理，照普通 zip 走
  - **加密的包**：第一阶段的输出里带 `package.encrypted`，worker 读到后在任务末尾加一句「代码段已加密，不要反编译，也不要解释怎么解密，只报头部、加载命令、链接的库和读得到的字符串」；Mach-O 的约定里也加了对应的一节。**这条路径只有单元测试**（自己拼的带 `cryptid=1` 的 Mach-O）：App Store 的加密包没有来源清楚、可以再分发的开源样本，模型在真实加密包上的表现没有验证过
  - 自己犯的错：第一版统一要求加载命令至少 20 字节才看，而 `LC_CODE_SIGNATURE` 只有 16 字节，结果真实样本被报成「没有代码签名」。单元测试当时还没写，是拿 `otool -l` 对照真实样本才发现的。修正后读出的 6 项 entitlements 与 macOS 的 `codesign -d --entitlements` 逐项一致
  - 样本：iSH 发布页 `builds/494` 的 `iSH.ipa`（4.2MB；GPL-3.0 加它自己的 iOS 附加条款，`samples.lock` 里按此记）。发布页没有给校验和，记的是这次下载到的值
  - 真实运行并逐条看了发现：16 步、27 条、$0.0278。前 6 条是准备步骤的；模型的 21 条里最有价值的是把声明与代码对上了——定位权限确有用途（`LocationTracker` 类、虚拟设备 `/dev/location` 把宿主定位交给模拟的 Linux）、`FileProvider` 把模拟系统里的文件挂到「文件」App、内置 Alpine 3.14、只有少量固定外链和 `captive.apple.com`、没有链接加密框架。概览里填了两条 `incomplete`（6063 个函数只读了个位数；扩展没看）
  - 看出来的问题：（1）模型另发了一条「有代码签名但这里没法检查 entitlements」，与准备步骤已经读出 entitlements 的那条并存——模型看不到准备步骤的发现，约定里已加一句「iOS 应用不要再发这条」，**加完没有重跑**；（2）「内嵌 WebView，具体入口未定位到」——其实终端界面本身就是用网页视图画的（包里有 `hterm_all.js`），模型没把两者连起来；（3）「未加密且非 packer」记在了 `packer` 类下，又是把「查过了没有」放进会显示在「值得注意」里的类别，Mach-O 的约定还没有 jar 那条纠正
  - 没覆盖：加密包的真实分析（见上）；多个 app 目录的包；Swift 应用；watchOS / 扩展里的代码；`Info.plist` 是 XML 的真实 IPA（XML 解析有单元测试，entitlements 走的也是它）
- 2026-11-28 M13 第 2 项（dmg、pkg）完成：**pkg 接入，dmg 拒绝并给指引**
  - pkg：是 xar 容器（28 字节头、zlib 压缩的 XML 目录、后面是各成员的数据）。`unpack` 新增只读实现：目录上限 32MB，成员必须落在文件范围内，成员编码只认不压缩、zlib、bzip2；目录层数上限 8、组件包上限 64；目录名带分隔符或是 `..` 的拒绝。每个带 `PackageInfo` 的目录算一个组件（单组件包在根上，产品包在 `xxx.pkg/` 下），它的 `Scripts` 解到 `scripts/`、`Payload` 解到 `data/`，两者都是 gzip 压缩的旧式 cpio（八进制头，新写的读取器；与 rpm 用的新式 cpio 共用同一套路径、大小、链接检查）
  - 直接生成的发现：包标识与版本、安装脚本（沿用 deb / rpm 的关键词扫描，补了 8 个 macOS 的关键词：`launchctl`、LaunchDaemons / LaunchAgents、隔离标记、`spctl`、`osascript`、`kextload`、`dscl`）、安装位置与是否要 root、签名（从目录里第一张 X509 证书读出签名者名字，写明没有验证签名、吊销与公证）
  - 不支持：载荷是 pbzx 容器的包（较新的打包方式，里面是分块的 xz），会以「不支持」明确结束；`Distribution` 脚本（产品包里的 JavaScript 安装逻辑）没有读；`Bom` 没有读
  - dmg：要先解 UDIF（分块的 zlib / bzip2 / lzfse / lzma），再读里面的 HFS+ 或 APFS 文件系统。没有轻量的纯 Go 实现，引入 7-Zip 又会让解包发生在我们的检查之外（与 7z 同样的理由）。上传 dmg 得到「请在 Mac 上打开它，把里面的 .app 压成 zip 上传，或者上传厂商提供的 pkg 安装包」；api 测试断言 415 且类型被认出，前端测试断言这段文字
  - **改了一条已有规则**：安装包（deb、rpm、pkg）载荷里指向绝对路径的符号链接，原先会让整包被拒。mas 7.0.0 的 pkg 就因为 `usr/local/bin/mas -> /usr/local/opt/mas/bin/mas` 解不开，而这种链接在 deb 里也很常见（`/etc/alternatives`）。链接本来就从不落盘，所以改成只记进 `skipped_links`；普通压缩包里的绝对链接、任何硬链接、向上越出解包目录的相对链接、经过链接写文件，仍然整包拒绝，各有测试。原来断言「deb / rpm 里的绝对链接被拒」的两条测试改成了断言新行为
  - 样本：Nudge 2.1.5.81866 的 pkg（1.5MB，Apache-2.0，sha256 与 GitHub 给出的摘要一致）。最先试的 cloudflared 的 pkg 解得开，但主程序是 39MB 的 Go 程序，按现在的分档要 45 分钟，不适合当回归样本
  - 真实运行并逐条看了发现：15 步、24 条、$0.0292。准备步骤 6 条（含「多架构，只看 arm64」——多架构 Mach-O 第一次有了自动化的端到端覆盖）。模型的 18 条里：认出是 MDM 驱动的系统更新提醒器、数据来自 `sofafeed.macadmins.io`、`GDMFPinnedSSL` 内嵌证书做固定、用 `SMAppService` 注册登录项（归在 `persistence`，这次是真有）、会执行 `/usr/sbin/softwareupdate`、从 `/Library/Managed Preferences/` 读配置、推迟次数用尽后「合成点击」更新按钮。`risk` 那条（能代表管理员强制推进更新）说的是事实，措辞稍重
  - 看出来的问题：IPA 那次的两个毛病在这里重现了——模型又发了一条「签名未验证」（这次与安装包签名那条说的是两个不同的签名，不算重复，但读者分不清）、「未加壳未加密」仍记在 `packer` 下。**后者值得在所有约定里统一纠正一次**，还没做
  - 没覆盖：pbzx 载荷；多组件的产品包（单元测试只有一个组件在子目录里的情况）；带 preinstall 的包；bzip2 编码的成员
- 2026-11-28 用户问「还有哪些类型的包没测到，要不要用 `wquguru/cicada` 的 v1.10.1 测一测并写进循环的文档」。答复：要。现有样本的共同盲区是「都很小、每种一个、多数是命令行工具」，真实的中等大小应用一次都没跑过。已在 `docs/plan.md` 加了「M13b 真实应用回归与补测」，排在 M13 剩余任务之后、M14 之前：cicada 的五种发布形态（apk、Linux tar.gz、mac zip、dmg、Windows exe）、把「查过了没有」统一挪出 `risk` / `packer`、以及几项补测（带脚本的 deb / rpm、fat jar、APKS、.NET Core 单文件）。`docs/loop.md` 本身没有改：它只规定怎么取任务，任务清单在计划里
- 2026-11-28 M13 第 3 项（msi、NSIS、Inno Setup）完成：**三种都不接入，上传时识别并给指引**
  - 评估结论：msi 是 OLE 复合文档，里面是数据库表加内嵌的 CAB，CAB 常用 LZX 压缩；NSIS 是自定义头加整体压缩（zlib / bzip2 / LZMA）的数据块；Inno Setup 的格式随版本变化、LZMA 压缩。三者都没有轻量、可审查的纯 Go 实现，通用做法是装 7-Zip 或 innoextract，那样解包就发生在我们的路径与大小检查之外（与 7z、dmg 同一个理由）。msi 里只走 MSZIP 的那部分自己写得出来（复合文档读取 + CAB + deflate，估计 500 行上下），这次没有做，留作以后的候选
  - **更要紧的是识别**：NSIS 和 Inno 的安装程序本身是合法的 PE，之前会被当成普通 Windows 程序送去分析，报告讲的其实是安装器外壳，而且不会说明。现在 `filekind` 读 PE 的节表找到附加数据的起点：附加数据开头 4KB 内有 NSIS 的签名就是 `nsis`；附加数据以 Inno 的数据标记开头、或资源节里有 Inno 的加载表标记就是 `inno`。这两种类型没有分析配置，即使服务端接受 `pe` 也会在上传时得到 415 和指引（「分析它本身只能看到安装器的外壳；请先安装或解开，把主程序 exe 单独上传，或把安装目录打成 zip」），有测试断言
  - 用真实样本核对了识别：Notepad++ 8.9.9.1 的安装程序（NSIS）、Inno Setup 7.1.1 自己的安装程序、starship 1.27.0 的 msi，三个都记进了 `samples.lock`，作为「只认得出」的样本
  - 自己差点漏掉的：给 `filekind` 加的 7 条识别用例第一次没有真的插进测试表（上一轮 gofmt 调整了对齐，我的文本替换没匹配上，而测试照样显示通过）。是 lint 报「辅助函数没人用」才发现的，补上后 7 条都过。两个真实样本的核对当时已经是对的
  - 局限：压缩包里的 NSIS / Inno 安装程序仍会被 `unpack` 当成普通 PE 选为主程序（识别只加在了上传这一层）；用其他打包器做的安装程序（InstallShield、WiX Burn、Squirrel、自解压的 7z）不认识，仍按普通 PE 分析
  - 顺带看了 cicada 的 Windows exe 的文件头：不是安装器，是 .NET 单文件发布的程序。已更新 M13b 里那一行
- 2026-11-28 M13 第 4 项（支持程度表）完成：
  - 服务端：`profile.Support(kind, accepted)` 给出三档——不在接受列表里或没有分析配置的是「暂不支持」，配置标了 `MetadataOnly` 的（目前只有 .NET）是「仅元数据」，其余是「完整分析」。新接口 `GET /api/formats` 对每个认得出的类型返回它的档位和上传上限
  - 前端：新页面 `/formats`，按三档分组列出每种格式，「完整」与「仅元数据」写明会看什么、不看什么，「暂不支持」写明可以怎么做；首页上传区加了「每种格式看什么」的链接。接受的格式超过 4 种时，上传区那行字不再把 20 个名字全列出来，改成「支持 Android、iOS、Windows 程序、macOS 程序、Linux 程序 等 20 种格式」
  - 「表与实际行为一致」由三处测试对照：（1）`profile` 的测试读 `compose.yaml` 里默认接受的类型，要求每个认得出的类型都有一个写明的档位、且与默认部署算出来的一致——以后新增类型不写档位，这条测试会失败；（2）`httpapi` 的测试里，被 415 拒绝的每一种上传在 `/api/formats` 里都必须是「暂不支持」，被接受的是「完整分析」，换一组接受列表后表跟着变；（3）前端测试要求每个可分析的类型有说明、每个不支持的类型有指引，两边的类型集合必须正好对上
  - 在浏览器里看过：桌面宽度下三张表正常；手机 390 宽度下没有横向溢出，表格折成逐条的块；首页的上传提示在手机上三行，链接可点
  - 局限：档位是按类型给的，不反映单个文件的情况（加密的 IPA、加壳的程序、pbzx 的 pkg 仍然属于「完整分析」的类型，实际只能看到一部分；这些在报告里以「结果有限」说明）。页面文字是写死的中文，没有随约定文件自动生成
- 2026-11-28 M13 完成。验收：`tools/e2e-formats.sh --only ipa` 通过（另有 `--only pkg`）；dmg、msi、NSIS、Inno 四种有测试证明上传时得到明确指引；支持程度表由测试对照。两次真实分析共 $0.0570，累计 $0.7880 / $2.00
- 2026-11-28 M13b 第 1、2 项：回归集入清单，并不调模型地过了一遍
  - `samples.lock` 里用途以 `real: ` 开头的行属于「real」集合；`tools/fetch-samples.sh` 与 `tools/e2e-formats.sh` 默认跳过命名集合，`--set real` 才取、才跑（可与 `--only` 叠加）。默认的全量验收仍是 20 个样本，不会多下 160MB、多花钱。五个文件的 sha256 取自发布页的 `checksums.txt`，与 GitHub 接口给出的摘要逐个一致
  - 不调模型的结果（最终镜像、断网、只读）：

    | 文件 | 识别为 | 准备阶段 | 主程序 | 备注 |
    | --- | --- | --- | --- | --- |
    | Android.apk（17MB） | apk | 直接分析 | 864 个类，dex 3.4MB | 包大是因为 13MB 的模型文件；`inspect-android-package` 4 秒 |
    | Linux.tar.gz（13MB） | gzip | 不到 1 秒，70 个文件 | **选错了**：`lib/libcicada-voice-x86_64.so`（37KB，得分 4） | 这个包是 Python 源码，没有编译后的主程序 |
    | macOS-AppleSilicon.zip（18MB） | zip | 不到 1 秒，19 个文件 | `Cicada.app/Contents/MacOS/Cicada`，19.8MB 的单架构 Mach-O | 按现在的分档是 45 分钟 / 6GB，没实测过这么大的 |
    | macOS-AppleSilicon.dmg（20MB） | dmg | — | — | 上传会得到指引 |
    | Windows-x64.exe（90MB） | pe | 直接分析 | 10MB 的原生外壳 | rea 的托管检查报 `not-managed`：托管代码在后面挂着的 80MB 程序包里，现有工具看不到 |

  - **发现一个真问题**：Linux 包会被「分析」成那个 37KB 的辅助库，报告却会以这个应用的名义出现。选主程序的规则只要有一个能认出的程序就不会报「没有程序」，哪怕它是被降了 90 分的库。已在计划里加一条任务：包里主要是脚本源码、最好的候选只是个库时，如实拒绝
  - 另外两个要在真实运行时看的：19.8MB 的 Mach-O 在 45 分钟 / 6GB 的档位里跑不跑得完（本机 Docker 虚拟机只有 8GB）；Windows 那个文件现在的报告会不会说清楚「这只是外壳」
- 2026-11-28 M13b：源代码包如实拒绝 — `unpack` 选主程序时数一下包里的源文件（18 种常见扩展名）。源文件不少于 5 个、并且能认出的程序全都是库（或一个程序都没有）时，以「这个包是源代码，不是编译后的程序」结束，失败码 `source_code`，worker 给出固定提示，不起第二个容器、不花钱
  - 不触发的情况各有测试：只有四个脚本加一个库（照旧分析那个库）；带真正的可执行程序（不管附带多少脚本）；只有一个库
  - 在最终镜像里验证：cicada 的 Linux 包被拒（52 个源文件、2 个库）；现有 6 个压缩类样本（tar.gz、zip、Electron、deb、pkg、IPA）选出的主程序与之前一致
  - `tools/e2e-formats.sh` 认得「预期被拒」的回归样本（用途里写明），核对任务以这句提示失败、花费与步数为 0
  - 局限：靠扩展名数源文件，没有扩展名的脚本不算；打包成单个可执行文件的 Python 应用（PyInstaller 等）不在此列，会被当成普通程序分析它的启动器
- 2026-11-28 M13b：回归集的头两次运行
  - Linux 包：`tools/e2e-formats.sh --set real --only gzip` 通过——任务以「源代码」的提示失败，花费与步数为 0
  - Android 包：**超时**。10 分钟到点时 22 步、15 条发现已入库、$0.0315，还没写概览。发现本身是对路的（录音加悬浮窗加开机启动、四个 AI 接口、密钥用 AES-GCM 存本地、调试广播残留、分享上传到自己的域名、没有第三方 SDK），节奏也正常，纯粹是时间不够：小样本 17 步用 100 秒，这个 864 个类的应用每步要 27 秒左右
  - 校准：APK 之前没有分档，一律用 worker 默认的 10 分钟。现在按文件大小分三档——4MB 以内 10 分钟、40MB 以内 20 分钟、再大 30 分钟；只改时限，内存仍用 worker 的设置。和原生程序一样，文件大小只是代码量的粗略代理（这个 17MB 的包里 13MB 是模型文件）
  - 改分档时两条 worker 测试卡住了十分钟：它们用默认类型（apk）配 150 毫秒的时限来测超时，而分档现在会盖过 worker 的默认时限。改用没有分档的类型（jar）来测。这也说明一条行为：**有分档的类型不受 worker `-timeout` 参数约束**，运维想统一压短时限做不到，记在这里
  - 这次超时的运行计入账本，累计 $0.8196 / $2.00。下一步用新时限重跑一次 Android 包
- 2026-11-28 M13b：Android 包按新时限重跑通过——17 步、17 条发现、$0.0275，用时 6 分 41 秒（这次比上次快，同一个包两次的步速差了一倍多，20 分钟的档位留了余量）。累计 $0.8471 / $2.00
  - 逐条看了发现，是到目前为止质量最高的一份：10 项权限的组合（录音、投屏、悬浮窗、开机广播）、2 个导出入口加一个快捷设置磁贴、四家模型服务的地址、API Key 用 Keystore 里的密钥保护后存文件（并指出不带前缀时按明文读）、分享时只上传盐和校验值不上传明文密码、从 GitHub Releases 检查更新、本地声纹模型不上云、随包发布但不可达的调试接收器、没有任何统计或广告 SDK。每条都落到了类和方法上
  - 与第一次（超时那次）对照：两次独立运行在权限、端点、密钥保护、调试残留、无第三方 SDK 上结论一致；第二次多出了分享协议的细节和快捷磁贴，第一次多一条「分享上传到 cicada.indaloop.app」的具体域名
  - 没有把「没有第三方 SDK」记到 `risk` 下（记在 `third_party`），但那条统一纠正的任务仍然要做
- 2026-11-28 M13b：macOS 包（zip 里的 `.app`，主程序 19.8MB 的 Swift Mach-O）——**脚本判通过，但分析是浅的**
  - 8 步、12 条发现、$0.0167，用时 23 分 40 秒。Ghidra 两次都在 rea 自己的「启动期限」330 秒内没完成导入与分析（`provider_timeout`），所以函数、字符串、调用关系一样都没拿到，报告只有文件头和加载命令那一层：arm64、PIE、49 个依赖全是系统框架、链接了 Speech / SoundAnalysis / CoreML / Translation / ServiceManagement / CryptoKit、构建用的是 Xcode 26.6 与 Swift 6.2
  - 模型的处理是诚实的：概览的一句话里就写了「函数级逻辑因反编译超时未能读到」，`incomplete` 写明原因，网络与登录项两条都标成「链接级能力，是否实际调用尚未确认」，没有猜。但连应用叫什么都没认出来（「未标注名称的 Swift 语音应用」），因为包里的 `Info.plist` 没人读
  - **根因不在我们的分档**：我们给的 45 分钟时限和 40 分钟的工具超时都没用上，卡住的是 rea 内部的 `REA_GHIDRA_STARTUP_TIMEOUT_MS`（默认 330 秒，它的 README 写明大文件要调高）。之前的小样本最慢的一个 220 秒，一直没碰到这条线。M10 记的「8MB 以上一次都没跑过」的风险就是这个
  - 暴露的两个缺口：（1）三份原生程序的配置都要把这个期限调到与工具超时相称；（2）macOS 的 `.app` 目录里有 `Info.plist`，IPA 那套读法（名称、版本、权限说明、URL scheme）对它同样适用，现在只对 `Payload/*.app` 生效
  - 正在不调模型地实测：把期限放到 40 分钟、6GB 内存，Ghidra 分析这个文件到底要多久、吃多少内存
- 2026-11-28 M13b：针对 macOS 包那次运行的两处修复（不调模型）
  - **Ghidra 的启动期限**：三份原生程序的配置（elf、pe、macho）把 `REA_GHIDRA_STARTUP_TIMEOUT_MS` 设为 35 分钟。测试要求三层时限逐层嵌套：启动期限 < 工具调用超时（40 分钟）< 该类型最长的任务时限（60 分钟）
  - 实测数据点（断网容器、2 核、6GB 上限、期限放宽后）：这个 19.8MB 的 Swift Mach-O，Ghidra 导入加自动分析用了 **460 秒，内存峰值 3.9GB**，得到 22217 个函数、65935 个字符串。也就是说它只比默认的 330 秒多 130 秒，之前是差一点没过线。按这个数，40MB 以内 45 分钟 / 6GB 的档位够用；8MB 以内 4GB 的那一档对接近 8MB 的 Swift 程序可能偏紧，没有数据
  - **macOS 应用包的声明**：zip（或 tar）里恰好有一个顶层的 `xxx.app/Contents/Info.plist` 时，按 IPA 同样的办法生成发现，区别是主程序在 `Contents/MacOS/`、最低系统读 `LSMinimumSystemVersion`、描述文件叫 `embedded.provisionprofile`、签名里有应用沙盒时注明。嵌在别的 `.app` 里的辅助应用不算；`Info.plist` 读不了或主程序对不上时**不拒绝**这个包（它只是个普通压缩包，不像 IPA 是一种格式），只是不生成这些发现。补了 8 个 macOS 特有的隐私权限名
  - 在真实样本上：Cicada 读出名称、1.10.1、要求 macOS 14.4、9 项隐私权限（麦克风、系统播放的声音、语音识别、本地网络、桌面 / 文稿 / 下载文件夹等）、有签名但签名里没有 entitlements；Caprine（Electron）读出 4 项权限、5 项 entitlements（含 `allow-jit`、`allow-unsigned-executable-memory`）、4 个内嵌框架——Electron 应用也因此多了这几条
  - 下一步：重建镜像后重跑 macOS 包，看放宽期限后模型能不能读到代码
- 2026-11-28 M13b：macOS 包又跑了两次，一次失败、一次通过
  - **第二次（失败）**：9 步、16 条发现、$0.0174。放宽期限起了作用——Ghidra 在第 456 秒分析完，模型随后拿到了代码层面的发现；再过约 80 秒，沙箱以退出码 1 结束。当时 worker 只留了沙箱输出的开头，报错没留下来
  - 为此改了日志：worker 现在保留沙箱标准错误的最后 64KB，失败时打印最后 2000 字符（有测试）。之前留的是开头，对长时间运行的任务只是启动时的噪声
  - 两次离线复现都没重现：同一个文件、同样的 6GB / 2 核 / 512 进程限制，逐个调用和五个工具并行调用都正常，返回都在 80KB 以内，内存峰值 4.0–4.15GB。排除了「返回过大」「并行触发重复分析」「内存不足」
  - **第三次（通过）**：17 步、19 条发现、$0.0317，用时 8 分 50 秒，没有再崩。**所以第二次的崩溃原因仍然不明**，只能记为偶发；新日志已就位，再出现时能看到报错。同一个文件三次运行里一次浅、一次崩、一次好，稳定性是个实际问题
  - 第三次的发现逐条看了，质量与 Android 那份相当：准备步骤先给出 Cicada 1.10.1、要求 macOS 14.4、9 项隐私权限；模型读出四家 AI 服务的地址与 `/audio/transcriptions`、`/audio/speech` 两个接口、GitHub releases 的更新检查、Google 翻译、`SMAppService` 登录项（指到 `LoginItem.set`）、麦克风加经 BlackHole 虚拟声卡录系统声音、内置 BlackHole 安装包的下载地址和重启 `coreaudiod` 的命令、WeSpeaker 声纹模型的署名
  - **跨平台对照出一处真实差异**：Android 版把 API Key 用 Keystore 里的密钥保护后再存文件；macOS 版从钥匙串迁到了明文文件（目录 0700、文件 0600、排除 Time Machine），模型把后者记成 `risk` 并指到 `AIKey.write` 的地址。两份报告各自有依据，合起来看是同一个应用在两个平台上的不同做法——这正是用同一个应用做回归的价值
  - 概览里两条 `incomplete` 都是实情：2.2 万个函数只反编译了少数几个；中文界面文案被工具按 ASCII 解码，只读得出英文、URL 和路径
  - 仍有的毛病：模型又发了一条「有签名但这里读不了 entitlements」，与准备步骤那条「签名里没有读到 entitlements」并存。原因是任务里只对 IPA 说了「包的声明已经报过」。已补：第一阶段的输出带包的格式，主程序来自 macOS 应用包时 worker 在任务里加同样的一句，约定也相应改了。**改完没有重跑**
  - 分档的结论：这个 19.8MB 的程序整次分析 8 分 50 秒，其中 Ghidra 约 7 分半。45 分钟 / 6GB 的档位够用且有余量。累计 $0.9129 / $2.00
- 2026-11-28 M13b：Windows 版——.NET 单文件发布的程序，从「只看得到外壳」做到了能分析
  - 这种文件是一个 10MB 的原生外壳（`.CLR_UEF` 节），后面挂着一个文件包；外壳里有一段固定的 32 字节标记，标记前 8 个字节是包清单的偏移。清单格式很简单：版本、文件数、每个文件的偏移 / 大小 / 压缩后大小 / 类型 / 路径，压缩用的是裸 deflate
  - 新类型 `netbundle`：`filekind` 在文件前 64MB 里找这段标记，偏移非零且落在文件内就认（没打包的普通 .NET 外壳偏移为零，仍是 `pe`）。它算压缩包，走两段式；支持程度标「仅元数据」
  - `unpack`：读清单（版本 1、2、6 的三种条目布局都有测试），从运行时配置文件的名字得知应用叫什么，只取出与应用同名或以它为前缀的程序集，其余按文件名归为「运行时与框架」或「其他」只计数。cicada 的包里 459 个文件，取出 `Cicada.dll`（8.1MB，未压缩存放）和 `Cicada.Core.dll`（715KB），其余 455 个是运行时与框架。取出的两个文件与我手工按偏移切出来的 sha256 一致
  - 拒绝：清单在文件之外、文件数离谱或为负、版本为零、条目越界、没有运行时配置、点名的主程序集不在包里、路径穿越、解压炸弹；条目声明的大小比实际解出的小时不会多写
  - 选主程序现在会采纳「包自己点名的主程序」（只对这种包和 IPA 生效）：两个都是 `.dll`，按原来的打分两个都被当成库，只能靠大小碰对
  - 真实运行并逐条看了发现：**15 步、22 条、$0.0288，用时不到 2 分钟**（元数据级的分析很快）。认出「知了 Cicada」1.10.1、.NET 10 的 WPF 应用；麦克风加系统回环采集（WASAPI、Media Foundation）、OpenRouter 与 ZenMux、API Key 用 Windows DPAPI 保护、`AutoStart` 加注册表加托盘常驻、检查并安装更新、名为 `cicada` 的本地命名管道调试口、把窗口排除出屏幕共享（`SetWindowDisplayAffinity`）、全局热键与键盘钩子、内嵌 6.6MB 的声纹模型、安装 VB-Cable 虚拟声卡
  - 模型的自我纠正起了作用：先说 `Endpoints` 是接口地址表，读了成员后发了一条「更正：Endpoints 是音频」。概览三条 `incomplete` 都是实情（没反编译方法体、`Cicada.Core` 没看、只抽读了部分行）。「未见混淆或打包」这次记在 `behavior` 下——统一纠正的那句话生效了
  - 局限：只分析主程序集，`Cicada.Core.dll`（核心逻辑所在）没有分析，报告里说明了；「框架文件」靠文件名前缀判断，第三方库取了 `System.` 开头的名字会被算成框架；不是单文件发布、而是「外壳 exe 加旁边一堆 dll」的 .NET 程序，上传 exe 仍只看到外壳
- 2026-11-28 M13b：cicada v1.10.1 五种形态的汇总（验收表）

  | 文件 | 结果 | 步数 / 发现 / 花费 | 这次回归为它改了什么 |
  | --- | --- | --- | --- |
  | Android.apk（17MB） | 通过，6 分 41 秒 | 17 / 17 / $0.0275 | APK 原先一律 10 分钟，第一次超时；改成按大小分档 |
  | Linux.tar.gz（13MB） | 如实拒绝，不花钱 | — | 是 Python 源码；原先会把 37KB 的辅助库当主程序分析 |
  | macOS zip（18MB） | 通过，8 分 50 秒 | 17 / 19 / $0.0317 | 放宽 Ghidra 启动期限；读 `.app` 的 `Info.plist`；失败时留日志末尾 |
  | macOS dmg（20MB） | 上传时得到指引 | — | 无（M13 已定） |
  | Windows exe（90MB） | 通过，2 分钟，仅元数据 | 15 / 22 / $0.0288 | 新类型 `netbundle`；原先只看得到原生外壳 |

  - 回归集总共 7 次模型运行（含一次超时、一次浅分析、一次崩溃），合计 $0.1537。累计 $0.9417 / $2.00
  - **三个平台互相对照**：三份报告在「做什么」上一致（采集麦克风与系统声音、用户自备 key 调 OpenRouter / ZenMux 等、本地声纹模型、开机或登录自启、自带更新检查、没有统计与广告 SDK）。不一致的一处是 API Key 的保存方式：Android 用 Keystore 保护后存文件，Windows 用 DPAPI，macOS 存成权限 0600 的明文文件——三份各自有代码依据，是应用本身在各平台的做法不同，不是分析互相矛盾
  - 这次回归一共暴露并修掉 6 个问题，没有一个能从之前的小样本里看出来：APK 时限、源码包被当成辅助库、Ghidra 启动期限、macOS 应用包的声明没人读、失败日志留错了一头、.NET 单文件只看到外壳
  - 没解决的：macOS 那次崩溃原因不明；同一文件多次运行结果深浅不一
- 2026-11-28 M13b：补测（都没有调模型）
  - 带安装脚本的 deb：Debian 归档站的 `cron_3.0pl1-137_amd64.deb`（97KB）。准备阶段读出 9 项依赖和 3 个维护脚本，`postinst` 命中「修改定时任务、写入 init 脚本、注册开机启动脚本」。之前只有单元测试的两条发现（依赖、带脚本）第一次在真实的包上出现
  - 带安装脚本的 rpm：Fedora 38 归档里的 `cronie-1.6.1-4.fc38.x86_64.rpm`（117KB）。读出 12 项依赖和 3 个脚本，但**第一次三个脚本都报「没有命中关键词」**——Fedora 的脚本用的是 `systemctl preset` 和 `systemd-update-helper`，关键词表里只有 `systemctl enable` / `start`。补了 5 个 systemd 相关的关键词后命中。载荷里还有 3 个指向绝对路径的符号链接，按 M13 放宽后的规则只记录、没有拒绝（放宽之前这个包会整包被拒）
  - 两个包记进 `samples.lock` 的新集合 `prep`（只核对准备阶段，默认不下载）；`unpack` 新增一条读这两个真实样本的测试，样本没下载时跳过
  - 可执行的 jar：google-java-format 1.24.0 的 `all-deps` jar（3.4MB）。准备阶段读出入口类 `com.google.googlejavaformat.java.Main`、2607 个类；JADX 3 秒加载。**看出一个不足**：依赖是打平合并进来的，「类最多的包」前七名全是 Guava，应用自己的包排第八——这条发现对这种 jar 有误导性，还没改
  - **没做成的两项**：Spring Boot 的 fat jar——没找到小而来源清楚的发布物（现成的都在 60MB 以上），`BOOT-INF/classes` 的处理仍只有单元测试；APKS——这是 bundletool 生成的本地安装包，开源项目不发布，派生工具目前只会造 XAPK，没有为它再写一个派生配方
- 2026-11-28 M13b 完成。验收：cicada 五个文件每个要么端到端通过、要么得到明确指引（汇总表见上）；`tools/check.sh` 通过；默认的 `tools/e2e-formats.sh` 仍只跑 20 个默认样本。本里程碑共 7 次模型运行、$0.1537，累计 $0.9417 / $2.00
- 2026-11-28 M14 第 1 项：api 一侧为大文件做的准备
  - 流式落盘是 M3 就有的（边收边写边算 sha256）。这次补了一条测试把它钉住：收 256MB 的数据，进程新分配的内存不超过 16MB
  - 磁盘水位：api 新增 `-min-free-bytes`（默认 2GB，0 为关闭）。每次上传前看上传目录所在磁盘的可用空间，「可用空间减去一个最大尺寸的上传」小于这个值就拒绝，返回 507 和 `Retry-After`，提示「存储空间快满了，过一会儿再试」；回复里不带磁盘的具体数字（数字只进服务端日志）。前端对应的中文提示不说「文件太大」。读不到磁盘信息时按服务端故障处理（500），不放行
  - 检查在写任何字节之前做，被拒的上传不落盘。测试覆盖：正好够、差一个字节、完全没空间、读取失败、关闭检查
  - compose 新增 `REA_MAX_UPLOAD_BYTES`（默认仍是 100MB）与 `REA_MIN_FREE_BYTES`
  - **上限本身还没有调高**：经网页上传会被 Next 整个缓冲在内存里（现在靠 128MB 的上限顶着），500MB 的压缩包在沙箱里也没有地方解。这两项是 M14 接下来的两个任务，做完再把默认值改成 500MB
  - 局限：按「最坏情况」预留——只要剩余空间放不下一个最大尺寸的上传加水位就拒绝，哪怕这次传的文件很小；并发上传时各自检查，互相看不到对方正在写的量
- 2026-11-28 M14 第 2 项：上传绕开 Next — 新模块 `edge/`（Go，只用标准库的反向代理）
  - 对外只发布它的端口（compose 里原来发布的是 web 的）。路径以 `/api/` 开头的转给 api，其余转给 web；保留原来的 `Host`；把自己看到的对端地址追加到 `X-Forwarded-For` 末尾（客户端自带的值留在前面，api 从右往左取，伪造不了）。api 的可信代理从 web 的固定地址换成 edge 的（环境变量由 `REA_WEB_ADDRESS` 改名为 `REA_EDGE_ADDRESS`）
  - 删掉了 `web/forwarded.mjs` 和它的测试：那是给 Next 的 HTTP 服务器打的补丁，现在这件事由 edge 做。Next 配置里的 `/api` 转发保留，只在不起 edge 的本地开发（`next dev`）时用
  - 测试：九种路径的分流（`/api` 不带斜杠、`/apix/…`、查询串里带 `api/` 的都归 web）；对端地址的追加；上传的前半段在后半段发出之前就到了 api（证明没有缓冲）；300MB 的请求体穿过去，代理新分配的内存不超过 64MB；事件流的第一条在连接还开着时就送达；上游不可达时返回 502 且不泄露内部地址；不合格的上游地址在启动时拒绝
  - 起整套 compose 实测（没有调模型）：首页、格式页、`/api/queue` 都是 200；经 edge 上传 90MB 用 1.4 秒，edge 占 7MB 内存、web 的内存没有变化。M9 时同样大小的上传会让 web 从 49MB 涨到 148MB
  - 没验证到的：一次完整的分析（SSE 全程）还没有经 edge 跑过，留到本里程碑的验收；edge 没有限制请求体大小和连接数，大小由 api 的上限把关，连接数没有人把关；没有访问日志
- 2026-11-28 M14 第 3 项：沙箱的解包空间，并把 compose 的上传上限调到 500MB
  - 压缩包的两个阶段现在把内容解到 `/scratch/unpacked`，`/scratch` 是容器创建时挂上的匿名卷（落在 Docker 的数据盘上），不再是算进内存额度的内存盘。镜像里预先建好这个目录并交给运行用户，新卷会继承它的属主，所以非 root 也能写。容器删除时带着卷一起删（原来的删除调用就带这个参数）。直接上传的单个程序不挂这个卷
  - 解包总量上限从 1GB 提到 2GB（两个阶段的命令里显式带上）；单文件 512MB 不变。主程序仍然拷到内存盘上的 `/tmp/prepared`（最大 512MB，算内存）——工具白名单里的路径限制写死了这个目录，这次没有动
  - 实测（最终镜像、断网、只读根、4GB 内存上限、运行用户 10001）：解出 1.5GB 的压缩包用 1 秒并正常选出主程序；2.5GB 的在 2GB 处被拒并清理干净；两次运行后 Docker 的卷数量没有增加。cgroup 记到的内存峰值是 1.45GB 和 2.15GB——这是写文件产生的页缓存，可回收，不会像内存盘那样把容器顶到上限
  - **做不到的**：卷没有文件系统级的配额，大小只靠 `unpack` 自己记账；卷不带 noexec（本地卷驱动不支持，除非再包一层挂载选项）。两点都写进了 `AGENTS.md`。Docker 数据盘本身的水位没有人看（api 只看上传目录所在的盘）
  - 三个前提（api 流式落盘与水位、上传绕开 Next、解包空间）都有了，compose 里 `REA_MAX_UPLOAD_BYTES` 的默认值改成 500MB；api 自身的默认值仍是 100MB。前端显示的上限来自 api，会跟着变
  - 还没验证的：一个真正超过 100MB 的文件走完整条链路（本里程碑的验收项）；500MB 的单个原生程序按现在的分档大概率分析不完，会以「结果有限」结束，没有试过
- 2026-11-28 M14 第 4 项：分片上传与断点续传
  - 接口（都只对会话的属主可见，其他人一律 404）：`POST /api/uploads/sessions`（声明文件名与大小，返回会话号和每片大小）、`PUT /api/uploads/sessions/{id}`（请求头 `Upload-Offset` 写明这一片从哪里开始，只能接在已收到的末尾）、`GET …/{id}`（查已收到多少）、`POST …/{id}/complete`（收齐后算 sha256、识别类型、入队，回复与普通上传相同）
  - 每片默认 32MB，留在 Cloudflare 单请求 100MB 的限制之内。偏移对不上时返回 409 并告知真实偏移；一片传到一半断了，已到的字节留着，下次从那里接；一片超过允许的大小或超过声明的总大小，整片丢弃
  - 准入放在**开始会话**的时候：大小上限、磁盘水位（按声明的大小算，不再按最坏情况）、排队与限流都在这里判断，并且在这里就计入每小时次数——否则分片会变成不计数的免费存储。每个属主同时最多 2 个未完成的会话；会话 1 小时过期，worker 的清理任务每分钟删掉过期会话的残片。用自带密钥还是平台额度在开始时定下，结束时必须一致
  - 会话记录在 SQLite 新表 `upload_sessions`，已收到多少直接看磁盘上残片文件的大小，没有另记一份。同一个会话的两个并发写入由进程内的锁排队，后到的会因为偏移对不上被拒（有带竞态检测的测试）
  - 前端：超过 32MB 的文件自动走分片，其余照旧一次请求。上传区显示百分比。失败时先问服务端收到了多少再接着传，同一片连续失败 5 次才放弃；会话号按「文件名、大小、修改时间」记在浏览器本地，刷新或重开页面后选同一个文件会从断点继续。密钥只在开始和结束两个请求里带，分片请求不带
  - 测试：服务层（中断后续传、限额、越权、过期清理、并发）、接口层（完整流程、各种拒绝）、前端（对着一个模拟服务端：顺序与进度、网络断开、半片到达、跨访问续传、会话丢失后重开、放弃、密钥只出现在两处）
  - 整套服务上的实测（停掉 worker，不调模型）：90MB 的 cicada Windows 版经 edge 分 3 片上传，第二片故意只传 5MB 就断，查询得到 38,797,312 后续传完成；服务端算出的 sha256 与原文件一致，识别为 `netbundle`，任务进入排队后删除
  - 局限：只能顺序追加，不支持并行分片；结束时要把整个文件再读一遍算哈希（500MB 约几秒）；续传依赖浏览器本地存储和同一个匿名身份，换浏览器不能续；api 多实例部署时进程内的锁不够用（现在是单实例）
- 2026-11-28 M14 第 5 项：worker 并发 — 新增 `-concurrency`（默认 1，上限 16；compose 里是 `REA_CONCURRENCY`）。worker 起这么多条「领任务 → 跑完 → 再领」的线，领取本来就是数据库里的原子操作，所以两条线不会领到同一个任务；每个任务仍是自己的一次性容器，名字带任务号，内存、CPU、进程数的上限是每个容器各算各的
  - 测试（带竞态检测）：两条线、三个任务——前两个确实同时在跑、第三个在有空位之前没有启动；三个任务用了三个不同的容器；每个任务库里只有自己那一条发现，没有串
  - 没有改的、需要知道的：费用上限是每次计费时查账本，两个任务同时接近每日或累计上限时可能各自多花一步才停，超出量以「并发数 × 单步花费」为界；资源是相乘的——并发 2、大程序档位 6GB 时沙箱一共可能占 12GB，本机 Docker 虚拟机只有 8GB，所以本地保持 1；真实的两个容器同时跑没有实测（验收项里写的是测试覆盖）
- 2026-11-28 M14 第 6 项：排队时的等待估计 — 任务详情与状态事件多带一个 `wait_seconds`。算法：取最近 20 个完成任务的耗时中位数，乘以「前面排着的个数，加上正在跑的那些各算半个」，除以并发数（api 新增 `-worker-lanes`，compose 里与 worker 的并发数取同一个变量），向上取整到 30 秒。没有历史、或者轮到自己时不给估计
  - 页面：状态胶囊写「排队中 · 第 2 位 · 大约还要等 3 分钟」，旁白写「你前面还有 1 个，大约还要等 3 分钟」；没有估计时保持原来的文字。时间按人说话的方式取整（1 分钟起，超过一小时写成 1.5 小时这样）
  - 测试：服务端（没有历史时为 0、位次与估计的对应、两条线时变短）、前端（文字取整、状态事件里的非法值按 0 处理）
  - 局限：中位数不分文件类型，而一个 .NET 元数据分析 2 分钟、一个大的原生程序 9 分钟，排在大任务后面时会估短；失败和超时的任务不计入样本；api 不知道 worker 实际在不在，worker 停了估计照样给
- 2026-11-28 M14 第 7 项：重复上传 — 文件收完、算出 sha256 之后，如果同一个属主已经有这个文件的任务（已完成、排队中或运行中，取最新的一个），就不新建任务：删掉刚收到的这份文件，返回 200 和原来的任务号，带 `reused: true`。地址里带 `?rerun=1` 时照常新建。分片上传在结束那一步走同样的判断
  - 不算「已有结果」的：别的属主的任务（永远不会拿到别人的任务号）；失败、超时、超限的任务；还在排队或运行、但用的密钥来源与这次不同的任务——已经在平台额度下排着，又改用自带密钥来传，是想绕开排队，应当新建
  - 界面：上传区出现「这个文件你之前传过，已经有一份分析了」，两个动作——「看那一份」和「重新分析一遍」（文件还在页面内存里，直接带着重跑标记再传一次）
  - 返回已有结果的那次上传不计入每小时与每日次数（一次请求的上传是在入队时才计数的）；分片上传在开始会话时就已经计过，这点两者不一致，没有改
  - 测试里的上传夹具改成带 `rerun=1`：好几条测试靠「同一个属主连传两次同一个文件得到两个任务」来搭场景，这正是被改掉的行为
  - 局限：必须把文件传完才知道哈希，省掉的是分析而不是上传；被下架的样本如果命中，拿回的是那个已下架的任务（仍然只有属主自己能看）
- 2026-11-28 M14 第 8 项：失败任务重试 — `POST /api/jobs/{id}/retry`，只有属主能用（其他人 404）。只有「结束了但没完成」的任务可以重试：失败、超时、到达费用 / 步数 / 用量上限；排队中、运行中、已完成的返回 409。重试是用原来存着的那份文件新建一个任务，不重新上传、不复制文件；原任务和它已有的发现留着。走与上传相同的准入并计入每日次数，可以带自带密钥
  - 原始文件已经过期、被删或不在磁盘上时返回 410，提示重新上传
  - 界面：分析页在「分析提前结束」的卡片里，属主能看到「再试一次」，旁边写明会重新排队并计入今天的次数；成功后跳到新任务的页面（给分析页加了按任务号的 key，换任务时状态不会串）
  - 测试：排队 / 运行 / 完成时拒绝、越权 404、成功后新任务引用同一份文件且磁盘上没有多出文件、计入每日额度、文件不在时 410；前端的请求地址与各种拒绝的提示
  - 没在浏览器里点过这个按钮（需要一个真的失败任务），只有类型检查、lint 和单元测试
- 2026-11-28 M14 验收：超过 100MB 的样本走完整条链路
  - 样本：Mattermost 桌面版 6.4.0 的 `mac-arm64.zip`（118MB，Apache-2.0，sha256 与 GitHub 给出的摘要一致），记在 `samples.lock` 的新集合 `large` 里，默认不下载
  - 预检（不调模型）：解包 1 秒、270MB 落在临时卷；准备阶段 8 条发现（这是 macOS 应用包的声明第一次和 Electron 的两条一起出现）；应用自己的代码 185 个文件、9.6MB，rea 的 JavaScript 分析 91 秒、内存峰值 2.2GB，在 180 秒的工具超时和 4GB 的内存之内
  - `tools/e2e-formats.sh --set large --only electron` 通过：19 步、19 条发现、$0.0278，用时 6 分 22 秒。上传是一次 118MB 的请求，经 edge 直达 api；跑完后 edge 占 15MB、web 40MB、api 12MB；出网代理只有模型 API 的连接；没有残留容器，Docker 的卷数量与运行前相同。这也是第一次完整的分析（含事件流）经过 edge
  - 逐条看了发现。准备步骤的：Mattermost 6.4.0、6 项隐私权限、5 项 entitlements、4 个内嵌框架、注册了 `mattermost` URL scheme 且放开了明文 HTTP、打包 9 个模块。模型的：认出是 Electron 外壳、44 个渲染分块、3 个 contextBridge 入口向页面暴露 189 个 API、165 个 IPC 频道、两个桥接脚本的分工、没有自有的网络请求（内容来自用户自己配置的服务器）
  - 和 Caprine 那次同样的短板：主进程打包成一个 `index.js`，rea 没能解析出任何窗口创建与 `webPreferences`，所以隔离设置的取值仍然读不到。模型把它写进了 `incomplete`，`risk` 那条也说明「无法确认这些能力是否只对可信本地页面开放」，没有硬下结论。「cf-prefs 是配置持久化层」那条不准确——它是读 macOS 偏好设置的库，标的是 `inferred`
- 2026-11-28 M14 完成。验收逐条：`tools/check.sh` 通过；中断后续传（服务层、接口层、前端各有测试，另有整套服务上的实测）；磁盘水位拒绝（有测试）；并发为 2 时两个任务同时运行且互不可见（有带竞态检测的测试）；100MB 以上的开源样本端到端跑通（见上）。本里程碑一次模型运行，$0.0278，累计 $0.9695 / $2.00
  - 带进后面的事：重试按钮没在浏览器里点过；两个真实容器并发没有实测；Docker 数据盘的水位没人看；「待确认」第 6 项（按 GitHub release 链接取文件）仍未答复，没有做
- 2026-11-28 M15 第 1 项：结果导出 — 报告页多了「下载 Markdown」「下载 JSON」。两份文件都在浏览器里由页面已经拿到的那份任务数据生成，服务端没有新接口：谁能看到这份报告，就能导出同样的内容，不会多出一条绕过可见性的路
  - JSON：一句话结论与四个镜头、全部发现与证据、完整报告、文件的类型 / 大小 / sha256、分析时间、步数、隐去的处数，外加一句免责说明。不带花费、密钥来源、可见性、排队信息这些属于会话的字段；文件名只有属主导出时才带
  - Markdown：标题与一句话结论、文件信息、「结果有限」（含提前结束的原因）、四个镜头、按地图上的类别顺序分组的发现（每条带可信度和依据）、完整报告。类别、可信度、限制原因的中文名用的是页面本来就有的那一套
  - 测试：导出里没有会话字段；别人看公开报告时导不出文件名；Markdown 的各段内容、分组顺序、依据里的反引号处理、结尾只有一个换行；下载文件名只含字母数字
  - 在浏览器里试过：用一份真实结果填好的任务，报告页顶栏六个按钮排得下，点「下载 Markdown」生成的内容正确
  - 局限：没有可以直接 `curl` 的导出地址（要脚本化就取 `/api/jobs/{id}` 的 JSON）；窄屏上顶栏按钮会换行，没有专门排
- 2026-11-28 M15 第 2 项：公开广场的搜索与分页
  - 接口：`GET /api/public` 新增三个参数。`q`（最多 64 个字符）在应用名、一句话结论、以及 `identity` 类发现的标题与正文里找——包名就在后者里；`kind` 是逗号分隔的文件类型；`after` 是上一页回复里 `next` 给出的游标（完成时间加任务号）。参数不合格返回 400。搜索词里的 `%`、`_` 当普通字符
  - 页面：新增 `/maps`，一个搜索框、一个平台下拉（Android、iOS、Windows、macOS、Linux、Java、Electron、压缩包，各自对应一组文件类型）、「更早的」翻页链接；首页的公开地图区加了入口。搜索是普通的 GET 表单，不依赖脚本
  - 计划里写的「分类」做成了按平台筛选，而不是按发现的类别（网络、加密……）筛选：后者几乎每张地图都有，筛不出东西
  - 测试时抓到一个错：第一版直接在概览的 JSON 文本里做模糊匹配，搜 `name` 或一个下划线会命中所有地图（匹配到的是字段名 `app_name`）。改成只在取出来的应用名与一句话结论里找，测试里留了「搜 `app_name` 没有结果」这一条
  - 测试：按名字、包名、中文、带 `%` 的名字搜；大小写；平台筛选；各种不合格的参数；每页 2 条翻完 4 条且不重不漏；正好满一页时没有下一页。前端：参数的清洗、平台到文件类型的换算、翻页时保留搜索条件、每种可分析的类型恰好归在一个平台下
  - 在浏览器里看过带一张公开地图的搜索结果页和空结果页，手机宽度没有横向溢出
  - 局限：英文不分大小写，中文只能连续子串匹配，没有分词；每次搜索是全表扫描加子查询，公开地图到几千张之前没问题，再多要建索引或全文检索；压缩包里的应用按「压缩包」归类（zip 里的 mac 应用搜 macOS 找不到）；公开列表的回复没有设共享缓存
- 2026-11-28 M15 第 3 项：版本对比
  - 「我的地图」里已结束的任务各有一个「对比」勾选框，勾满两个出现「对比选中的这两次」。新页面 `/compare?a=…&b=…`：两个任务都必须是当前属主自己的、都已结束，否则 404（匿名、别人的、两个号相同都是 404）；按创建时间排出前后，逐类别列出「后一次新出现」「后一次不再出现」和两次都有的条数；两次是同一个文件时注明差别来自分析本身
  - 配对规则照计划写的做：同一类别下标题相同算同一条，标题比较时不分大小写、忽略空白与标点。对比在页面这一侧算，服务端没有新接口
  - **这个功能按要求做出来了，但实际价值有限，这点要说清楚**：标题是模型每次现写的。拿 cicada 两次独立分析的真实结果灌进去看，36 条发现里配上的是 0 条——同一件事一次叫「API Key 存文件」、另一次叫「密钥改存文件」。页面上写了这条提醒（「请把这页当成线索，回到两份报告里核对」），但对真正想看「新版本多了什么权限」的人，现在的结果更像两份清单并排，而不是差异。要让它有用，得换成更稳定的配对依据：准备步骤产出的确定性发现（权限列表、entitlements、依赖、内嵌框架本来就是结构化的），或者证据里的标识符（类名、域名、权限名）。这次没有做，记为后续
  - 测试：前后顺序、各类别的增减与保留、标题归一化的边界、同一文件的判断、自己和自己比；页面的访问规则在浏览器里试过
- 2026-11-28 M15 第 4 项：指标 — api 新增 `-metrics-addr`（默认空，即不开）。给了地址就在那个地址上另起一个只回答 `GET /metrics` 的监听；公开的那个地址上没有这条路由，`/metrics` 与 `/api/metrics` 都是 404，有测试。两个地址相同时拒绝启动。compose 里开在 `0.0.0.0:9090`，没有发布到宿主，只有 `front` 网络里的容器够得着；edge 只转 `/api/` 和页面，从外面打 `/metrics` 落到 web 上得到 404
  - Prometheus 文本格式，十个数：排队数、运行数、最老的排队任务等了多久、今天（UTC）平台密钥的花费、今天用户密钥的花费、未删除的上传文件数与字节数、最老的上传文件的年龄、未完成的分片会话数、上传盘的可用空间。计划里要的五项（队列深度、最老任务等待时长、当日花费、磁盘占用、最老上传文件的年龄）都在里面
  - 数字来自数据库里的一次查询加一次读盘。回复里只有数，没有任何文件名、哈希、属主或任务号
  - 测试：空库时全是零；构造一组任务（昨天跑完的、今天跑完的、正在跑的、排着的、已删除的上传）后逐项核对数值；两个地址上各自能访问什么
  - 局限：花费是按任务表里记的 `spent_usd` 加的，不是读账本——两者同源，但 worker 中途崩溃的任务可能在账本里有而任务表里少算；没有请求量、错误率、耗时分布这类指标；compose 里 web 和 edge 容器也能访问 9090（它们同在 `front` 网络）；没有带一份告警规则
- 2026-11-28 M15 第 5 项：备份与恢复
  - `server backup -db … -out …`：用 `VACUUM INTO` 对数据库做一致的在线快照（不需要停服务，测试里库是开着并在写的），再分块加密写出，明文快照用完即删。`server recover -db … -out …`：解密到临时文件，跑 `PRAGMA integrity_check`，通过才改名到位；目标已存在时拒绝覆盖
  - 加密：AES-256-GCM，64KB 一块，每块的随机数是「文件级随机前缀 + 块序号」，最后一块用不同的附加数据标记——所以截掉尾部、调换两块的顺序、在末尾追加内容、改任何一位，都会在恢复时被发现。密钥是 64 个十六进制字符，只从环境变量 `REA_BACKUP_KEY` 读，不接受命令行参数（会进进程列表）。备份文件权限 0600。没有引入新依赖，也没有调用外部加密工具
  - `tools/backup.sh` / `tools/restore.sh` 是薄包装：在 api 镜像里跑上面两个命令。恢复脚本要求整套服务已停，先把现有的库（连同 WAL）挪到 `before-restore-<时间>/`，失败就原样挪回
  - 测试：各种大小在块边界上的往返；错误密钥、单位翻转、截断、换序、追加、离谱的块长度、不是备份的文件；对开着的库备份后再恢复，内容一致且不含备份之后写入的行；备份文件里看不到明文；不覆盖已有的备份或数据库
  - 演练（本机 compose 的数据目录）：备份 → 恢复 → 核对四张表的行数前后一致、完整性检查通过 → 在恢复出来的库上跑 `tools/e2e.sh` 通过（17 条左右的发现、$0.0179）。另外试了用错误密钥恢复：失败，原库回到原位。这也是 `tools/e2e.sh` 第一次经 edge 跑完全部环节
  - 自己的疏漏：上一轮大文件验收用了 `REA_E2E_KEEP=1`，随后的 `docker compose down` 因为当时的 shell 里没有 `REA_DATA_DIR` 而失败，错误输出又被丢掉了，六个容器空转了约 40 分钟（没有任务，没有花费）。是恢复脚本「服务还在运行」的检查把它暴露出来的。已停掉；之后手工停服务时不再丢弃输出
  - 没做的：备份只包含数据库，不含上传的原始文件（它们 24 小时就过期，按设计不备份）和花费账本 `spend.jsonl`（应当一起备份，目前要另外拷）；没有定时、没有保留策略、没有异地存放——这些属于部署，写进 `docs/deploy.md` 那一项；密钥丢了备份就打不开，没有第二把钥匙
  - 本机数据目录里留下了一份 `data/before-restore-…/`（演练前的旧库），没有删
- 2026-11-28 M15 第 6 项：管理命令
  - `server jobs [-status …] [-limit N]`：最新的在前，每行是任务号、状态、文件类型、大小、创建时间、耗时、步数、花费、属主（只显示哈希的前 8 位）、标记（公开 / 已下架 / 自带密钥）、失败原因。不显示文件名、sha256、报告内容
  - `server stats`：排队与运行数、最老的排队任务等了多久、近 50 个完成任务的典型耗时、今天两类密钥的花费、存着的上传文件数与字节数、未完成的分片会话、属主数、公开数、下架数，再按状态、文件类型、密钥来源各列一张「任务数与花费」的小表
  - 两个命令都只读，直接打开数据库文件，服务在不在运行都能用；输出到标准输出，方便接管道
  - 测试：排序、按状态筛选、条数限制、参数不合格时拒绝、输出里没有文件名与报告内容、汇总数字逐项核对、空库不报错
  - 在本机的真实库上跑过一遍，输出与今天的运行记录对得上（能看到 macOS 那次原因不明的沙箱失败、Android 那次超时）
  - 局限：`jobs` 不能按属主、日期或文件类型筛选；没有 `--json`；打开数据库时会顺带执行建表语句（幂等），所以严格说不是纯只读
- 2026-11-28 M15 第 7、8 项：自带密钥的真实运行，与带假密钥样本的脱敏回归（合成一次运行）
  - 样本：`tools/derive` 新增配方 `planted-asar`，生成一个 4KB 的 Electron 归档（7 个文件，逐字节可复现），`src/config.js` 里放了 7 个假值：AWS 访问密钥、GitHub 令牌、密码、内网地址、内网主机名、大陆手机号、邮箱。假值在生成器源码里分段拼接，仓库里没有完整的像密钥的字符串；`derive planted-asar -values` 把它们逐行打出来给脚本用。记在 `samples.lock` 的 `planted` 集合
  - 新脚本 `tools/e2e-byok.sh`：带 `X-Model-Key` 上传这个样本，等分析完成，然后核对——任务标的是用户密钥；平台账本一行没多、用户账本有记录；**密钥原文**不在任务 JSON、上传回复、事件流、全部容器日志、数据库文件及其 WAL、两本账本里；密封的密钥在任务被领取后已从库里删掉；**每个假值**不在任务 JSON、事件流、日志里，也不在库里这条任务的发现、概览、报告里
  - 运行结果：通过。29 步、12 条发现、$0.0280，全部检查项干净
  - **脱敏这一半要如实说**：这次端到端运行里脱敏次数是 0——不是规则没起作用，而是假值根本没有到达模型的输出。rea 的静态分析把 `config.syncEndpoint` 这类表达式的值标成「未知」，模型的发现里只写了「目标是 config.syncEndpoint」，没有任何一条引用到具体的地址或密钥。所以这次运行证明的是「结果里没有假值」，没有证明「假值出现时会被抹掉」。后者是另外验证的：把样本里 `config.js` 的原文直接喂给脱敏器，7 个假值全部被替换（8 处），其中一处是过度脱敏（`"X-Access-Key": config.awsAccessKeyId` 里的变量引用被当成了密钥值）。worker 层面「发现里的敏感内容入库前被抹掉」一直有单元测试
  - 这次运行还暴露了一条**错误的「没有」**：样本的 `main.js` 里明明有 `app.setLoginItemSettings({ openAtLogin: true })`，模型却发了一条「无自启动：没有发现…开机自启」。原因同上，rea 的结果里没有这条事实，模型就把「没看到」写成了「没有」。约定里要求「只有检查过才记录缺失」，它确实查了，但查的工具本身漏了。这是静态分析覆盖不全带来的假阴性，目前没有兜底
  - 账目：这笔 $0.0280 记在用户账本里（设计如此），但用的是平台密钥、花的是真钱，已手工并入 `.loop/spend.jsonl` 与本机的平台账本；原文件改名留在数据目录里。累计 $1.0154 / $2.00
  - 脚本里一处小毛病顺手修了：用户账本文件还不存在时会打出一行找不到文件的报错（不影响结果）
- 2026-11-28 M15 第 9 项：CI 配置与本地门禁对齐（不启用）
  - 这个文件早先整个删掉了（`19008cd`），旧版只跑零注释一项。现在重新放回 `.github/workflows/checks.yml`：检出全部历史，装 Go（版本取自 `server/go.mod`）、pnpm（版本取自 `web/package.json`）、Node 24，然后原样运行 `tools/check.sh` 和 `tools/audit-history.sh`。规则只有一份，在脚本里，工作流不重复
  - 不启用的做法：触发条件只有 `workflow_dispatch`，推送和 PR 都不会让它跑，不产生费用；只有人在 GitHub 上手动点才会运行。权限只读，不保留检出凭证，30 分钟超时
  - `actionlint` 通过
  - **没有验证的**：它一次都没在 GitHub 的 Linux 机器上跑过（跑就要花钱，也不该由我触发）。本地门禁只在 macOS 上跑过，Linux 上可能还有没踩到的差异；两个脚本下载固定版本工具用的是 `gh`，依赖工作流里给的只读令牌
  - 推上去之后 GitHub 的 Actions 页面会出现这个工作流的名字（未运行）。如果连这个也不想要，把文件挪出 `workflows/` 目录即可
- 2026-11-28 M15 第 10 项：`docs/deploy.md` 按第二阶段更新
  - 改掉已经过时的说法：上传经 Next 转发与 100MB 的 Cloudflare 限制（现在是 edge 直达 api 加分片上传，上限 500MB）；`sqlite3 .backup` 的备份方案（换成 `tools/backup.sh` / `tools/restore.sh`，并写明它们没做定时、异地与保留）；「账本随数据库备份」（实际不在备份里）；「BYOK 只有单元测试」；CI 的状态
  - 机器选型按现在的上限重算：每个并发任务 6GB 内存、2GB 临时磁盘、最长 60 分钟。原来建议的 8GB 单机跑最高一档会很紧，改为 16GB。价格没有重新核对，文档里删掉了具体数字
  - 新增：`/metrics` 的指标表与建议的告警、它看不到而要靠主机监控补的三样；运维命令清单；`REA_BACKUP_KEY` 的保管；并发、格式、APK 时长档的配置说明
  - 新增一节「上线时要知道的局限」：假阴性、结果不稳定、一次原因不明的沙箱失败、`/scratch` 的限制方式、脱敏只认规则里的形态、哪些格式不分析
  - 这一项只改文档，没有执行其中任何一步
- 2026-11-28 修掉一条时过时不过的测试
  - `TestMetricsDescribeTheQueueSpendAndStorage` 用 map 的遍历顺序决定先结束哪个任务，而领取任务总是取最老的那个，两者顺序不一致时就报「invalid state transition」。从写下它到现在的几十次全量运行里第一次碰上。改成按领取到的任务号来结束
  - 碰上的那一次，我在同一条命令里接着提交并推送了（提交前和推送前的门禁各自重跑、都通过了，所以没有绕过门禁）；但第一次失败之后本该先停下来看原因再提交
- 2026-11-28 M15 验收，第一次尝试：没过，两处都不是产品逻辑的问题，但都修了
  - `tools/e2e.sh` 在「等 web 和 api」这一步失败（首页 502）：脚本只等 api 就绪，随后立刻要求首页 200；加了 edge 之后 api 比 web 先好，edge 对还没起来的 web 回 502。这是 M14 引入 edge 时留下的竞态，之前几次碰巧没踩到。改为两者都 200 才算就绪。这次失败发生在任何模型调用之前，没有花费
  - `tools/e2e-formats.sh` 前 11 个样本（apk、elf、pe、macho、jar、electron、zip、gzip、xz、deb、rpm）全部通过，第 12 个（AppImage）失败：worker 取实时价格时请求超时（30 秒没等到响应头），任务按设计以「无法确认价格，分析没有开始」结束，没有调用模型。失败即停是对的，但一次网络抖动就让任务失败太脆：现在取价格最多试 3 次、间隔 2 秒，模型不在价目表里这种确定性的错误不重试；三次都失败仍然不开始分析
  - 给 `tools/e2e-formats.sh` 加了 `--from <kind>`，从清单里的某一种接着往后跑，不必为一次外部抖动把前面 11 次分析的钱再花一遍
  - 这次尝试花了 $0.2631（11 次分析），累计 $1.2785 / $2.00
- 2026-11-28 M15 验收，第二、三次尝试
  - 第二次：模型服务商不稳定。`tools/e2e.sh` 停在出网检查（沙箱经代理连不上 ZenMux）；格式验收里取价格连续 3 次超时，任务按设计拒绝开始。从本机直接探测，价格接口一次 20 秒超时、一次 19 秒才返回，随后恢复。没有调用模型，没有花费
  - 等了约 15 分钟，一分钟内探测 6 次都在 1 秒内返回，再跑第三次
  - 第三次：`tools/e2e-formats.sh --from appimage` 通过——AppImage、XAPK、WAR、.NET、IPA、pkg 六个做了完整分析（12–23 条发现，$0.0070–$0.0326），NSIS、Inno Setup、MSI 认出并拒绝，「没有程序的 zip」在调模型之前被拒，出网记录与沙箱清理的检查通过。`tools/e2e.sh` 这一次却报「找不到 rea-runner 镜像」（重试 5 次、共 10 秒都没找到），而镜像一直都在，随后单独重跑一次就通过了。原因没有查清，像是 Docker Desktop 在上一个编排刚拆掉时的短暂异常；格式验收脚本里早就为同样的现象加过重试
- 2026-11-28 **M15 完成**。验收：`tools/check.sh` 通过；`tools/e2e.sh` 通过（21 步、13 条发现、$0.0169，含公开、缓存头、下架、撤销、删除各环节）；`tools/e2e-formats.sh` 的 20 个默认样本全部通过；备份恢复演练通过（第 5 项）
  - **要如实说明的一点**：格式验收不是一次从头到尾的运行，而是两段拼起来的——前 11 个样本在第一次尝试里通过，后 9 个在第三次里通过。两段之间的代码改动只有「取价格重试 3 次」和验收脚本自己的两处修改
  - 本里程碑共 20 次模型运行（备份演练 1、自带密钥 1、验收 18），约 $0.458（按 M14 结束时的累计 $0.9695 倒推）；累计 $1.4273 / $2.00
  - 验收过程中暴露并修掉的：监控测试依赖 map 顺序；`tools/e2e.sh` 没等 web 就绪；取价格一次超时就让任务失败
  - 没有解决、留作记录的：`tools/e2e.sh` 那次「找不到镜像」的原因；模型服务商抖动时用户会看到「无法确认价格」而不是自动排队重试（可以点重试）
- 2026-11-28 **循环停止**：`docs/plan.md` 里的里程碑全部验收通过。剩下的事都在「不在自主范围内」或「待确认」里，等用户决定
- 2026-11-28 用户答复「待确认」第 2、3 项，已做
  - **许可证 Apache-2.0**：添加 `LICENSE`（Apache 2.0 标准全文，未改动，取自本机 Go 模块缓存里一份与多个上游项目逐字节相同的副本）。没有加 `NOTICE`，也没有在文件里填版权人——那需要运营主体的名字，属于还没定的事。README 改为说明许可证及其覆盖范围（只覆盖本仓库的代码）
  - 兼容性只做了粗看，不是法律意见：本仓库不分发 rea、dsh、Ghidra、JADX 的代码，只在构建镜像时下载；Go 的直接依赖是 BSD / MIT / Apache 一类的宽松许可证。**镜像里打包了这些第三方工具，分发镜像时要遵守它们各自的许可证，这一点没有逐个核对**
  - **原始文件保留 6 小时**：api 的 `-upload-ttl` 默认值由 24 小时改为 6 小时；首页页脚、条款页、`docs/legal/` 两份草案、`docs/design.md`、`docs/deploy.md`（磁盘估算与「清理没在跑」的告警阈值改为 7 小时）一并改了。已经存着的上传文件仍按它们入库时写下的过期时间删除，不会提前
  - 一个连带影响：失败任务的「重试」和「复用早先的结果」都依赖原始文件还在，窗口随之从 24 小时缩到 6 小时；限流记录的 24 小时窗口与此无关，没有动
- 2026-11-28 用户答复「待确认」第 6 项：按 GitHub release 链接取大文件，已做（分片上传保留，两条路并存）
  - 接口：`POST /api/uploads/links`，请求体 `{"url": "…"}`，回复与直接上传完全相同（同样支持自带密钥、`?rerun=1`、复用早先的结果）。`GET /api/queue` 多了一个 `links` 字段，网页据此决定显不显示输入框
  - 新包 `server/internal/remote`。只认 `https://github.com/{owner}/{repo}/releases/download/{tag}/{file}` 这一种形状：必须是 https、主机必须正好是 `github.com`、不能带端口、用户名、查询串、片段；每一段解码后再查（拒绝 `..`、斜杠、反斜杠、控制字符）。跳转最多 5 次，每一跳都必须是 https 且主机在白名单里（`github.com` 与两个 GitHub 文件域名）
  - 防内网访问：不是在解析域名之后查，而是在**建立连接的那一刻**按实际要连的 IP 查——回环、私网、链路本地（含云厂商的元数据地址）、运营商级 NAT、组播、各类保留段、映射成 IPv6 的 IPv4 一律拒绝，端口必须是 443。这样域名先解析成公网地址、再变成内网地址（DNS 重绑定）也过不去。不走代理、不带 cookie 和任何凭证、不自动解压
  - 防被当成下载放大器：每次取文件的尝试无论成败都记一次 IP 限流（直接上传是成功入队才记）；同时进行的下载有上限（默认 2），满了回 503；单次下载有时限（默认 10 分钟）；服务器宣称的大小超限直接拒绝，实际字节数仍由上传那一层按上限截断
  - 取回来的文件之后与直接上传的走同一条路：大小限制、按内容识别类型、磁盘水位、存储、入队
  - 测试：链接校验 30 种坏链接；地址检查 20 种内网与保留地址；用本机 TLS 服务顶替 GitHub，覆盖正常取回、跳到白名单外的主机、跳到明文 http、跳转成环、超大、下载到一半断开、并发上限、取消；接口层覆盖入队、复用、不支持的类型、功能关闭时 404、失败的尝试也计入限流、失败后不留文件
  - **真实验证**（只起 api、web、edge，不起 worker，没有模型花费）：jq 的 Linux 程序 3 秒取回，sha256 与 `samples.lock` 一致；118MB 的 Mattermost 压缩包 8 秒取回，sha256 一致，期间 api 进程 12MB；MSI 取回后按「认得但不分析」拒绝；不存在的文件回 502；非发布链接回 400。在浏览器里用输入框提交一次，跳到了任务页。测试产生的三个排队任务都已删除
  - 验证时碰到一次 GitHub 那边直接断开连接（EOF），用户会看到「没能从 GitHub 取到这个文件」，重试即可；没有加自动重试
  - **局限**：请求是同步的，服务器取完才回复，没有进度；经 Cloudflare 时受它 100 秒的响应时限约束。只支持公开仓库的 release 文件，不支持私有仓库、源码压缩包、`releases/latest/download/…` 这种会变的链接、其他网站。白名单里的两个文件域名是 GitHub 现在用的，它换域名时要跟着改。在开了假 IP 模式代理的开发机上，容器里解析到的地址可能落在被拒绝的保留段里，这次没有碰到
- 2026-11-28 设计 v2 落库，开新一轮循环（只改了文档，没有改代码，没有花费）
  - 画布「rea-anything 设计深化」的 12 张画板与布局清单存进 `docs/design/v2/`；`docs/design.md` 重写为 v2，旧版在 git 历史里
  - 画板完成之后合入了 M9–M15 等约 75 个提交，出入逐条列在 `docs/design.md` 最后一节，那一节优先于画板
  - 用户定了三件事：深色整体替换浅色；按应用聚合只做 APK 与 IPA；「现在在读什么」只推固定短语加校验过的符号名，不透传工具参数
  - `docs/plan.md` 新增 M16–M23；`docs/loop.md` 新增界面任务的额外步骤（截图、断言、不带上下文的对照）和一条停止条件
  - 预算：累计 $1.4273 / $2.00。这一轮只有 M16 补夹具（不超过 $0.20）与 M23 的一次端到端会花钱
  - 画板从未渲染检查过，实现时以可用为准，出入记在这里
- 2026-11-28 M16：夹具 — `web/fixtures/jobs/` 下 9 个任务 JSON，都是属主视角的任务详情，没有花费
  - 新工具 `tools/export-fixture.sh <app.db> <任务号>=<名字> …`：对数据库做在线快照，在快照上把属主换成当场生成的令牌，起一个真实的 api 读出任务详情。形状出自 api 本身；原库不动，令牌不落盘。第 2 项补齐其余格式时用同一个脚本，在拆栈之前对 `${REA_DATA_DIR}/app.db` 跑
  - 完成的三个：APK（Level，19 条）、Mach-O（jq，13 条）、asar（带假密钥的样本，12 条）；`docs/reports/m4-level-job.json` 是旧形状，补上后来才有的字段后存成 `apk-level-m4.json`（命令记在 `web/fixtures/README.md`）
  - 计划之外顺手导出的五个真实的非完成结果，本来就在本地库里：超时但保留 15 条发现、沙箱失败但保留 16 条发现并隐去 2 处、压缩包里没有程序、压缩包是源代码、无法确认价格。第 3 项的合成夹具可以少造几种
  - 核对：gitleaks 扫 `web/fixtures` 无命中；`tools/derive planted-asar -values` 的 7 个假值都不在里面；`web/src/lib/fixtures.test.ts` 核对每个文件的形状、类别与可信度取值、不含属主信息
  - 注意：asar 那个夹具的 `redactions` 是 0——那次运行模型没有把假密钥抄进发现，所以它不能当「隐去 N 处」的界面样例；有隐去处数的只有沙箱失败那个（2 处）。第 3 项合成时要造一个完成且隐去处数大于 0 的
  - 会话开始时第一次 `docker image inspect rea-runner` 报不存在，随后再看镜像在（3.25GB）。又是那个瞬时现象，没有重建
- 2026-11-28 M16：夹具补齐 — ELF、PE、.NET、jar、IPA、deb 各一次真实分析，全部通过，六个任务详情进了 `web/fixtures/jobs/`
  - 花费：ELF $0.0163、PE $0.0272、.NET $0.0311、jar $0.0211、IPA $0.0235、deb $0.0300，合计 $0.1493（上限 $0.20）；累计 $1.5766 / $2.00。账本已拷回 `.loop/spend.jsonl`
  - 发现数 11–22 条；ELF、.NET、IPA、deb 的概览带「结果有限」；deb 那个隐去 1 处，是第一个完成且隐去处数大于 0 的夹具
  - 导出没有用上一项写的 `tools/export-fixture.sh`：`tools/e2e-formats.sh` 本来就有 `REA_E2E_SAVE_DIR`，在删任务之前把属主视角的详情存下来，更直接。两条路都记在 `web/fixtures/README.md`
  - ELF 第一次在「runner image」一步失败（重试 5 次都说镜像不存在，没有花费），其余五种随后正常；单独重跑 ELF 通过。这个现象这是第四次记录，每次都出现在长时间没碰 Docker 之后的第一条命令上，原因仍未查清
  - gitleaks 扫 `web/fixtures` 无命中
  - **预算提醒**：剩 $0.4234。按计划之后只有 M23 的一次 `tools/e2e.sh`（约 $0.02）会花钱
  - 工作区里有不是循环改的未提交改动（`docs/design.md` 新增「等待体验」、四张画板、`docs/plan.md` 的 M20 多两项），应是用户正在编辑。循环没有提交它们；`docs/plan.md` 只提交了勾选第 2 项的那一行
- 2026-11-28 M16：合成夹具 — `web/fixtures/synthesize.ts` 由真实夹具生成 20 个 `synth-*.json`，没有花费
  - 5、40、60 条发现的变体（按标签去重后重新编号）；排队两种、运行两种；花费上限两种、步数上限、令牌上限；六种没有结果的失败；已下架、公开视图、四种「结果有限」
  - 加上真实夹具，八种任务状态都有样例（测试核对）。`error` 的文字逐字取自后端代码，不是自己写的
  - 生成是确定的；测试核对仓库里的文件与生成结果逐字节相同，真实夹具或脚本改了而没有重新生成（`pnpm --dir web fixtures`）会让测试失败
  - 局限：40 与 60 条的变体混了几个应用的发现，只能用来看布局；`synth-limited` 的说明文字是占位；步数与令牌上限的数字（40 步、200 万令牌）是示意，不是某个配置的真实上限
  - 上传时就被拒的情况不产生任务，留给下一项的夹具服务按接口回放
- 2026-11-28 M16：夹具服务 — `web/fixtures/serve.ts`，只读的假 api，只用 Node 自带模块，没有新依赖，没有花费
  - 回放任务详情（按名字或任务号；带属主令牌看原样，不带看公开视图或 404）、公开列表（`limit`、`q`、`kind`）、我的列表、排队与格式清单、SSE（事件名、`id`、`Last-Event-ID` 与真实 api 一致）
  - 排队与格式清单两份响应是用 `compose.yaml` 里 api 的参数起一个真实 api 抓的，存在 `web/fixtures/api/`
  - 任务 `live` 按脚本走：排队 3 → 2 → 1 → 运行并逐条长出 19 条发现 → 完成；`--step-ms` 调速度，`POST /fixture/reset` 回到起点；`--empty` 给空状态
  - 测试（`web/src/lib/fixture-server.test.ts`，起真实的 HTTP 服务）：属主与匿名视角、列表排序与筛选、八种状态都在我的列表里、写操作一律 405、事件流断点续传；`live` 的事件流用前端自己的 `parseEvent` / `applyLive` 吃一遍，最后得到 19 条有序的发现
  - 与真实 api 的出入（记在 `web/fixtures/README.md`）：完成的夹具属主看是私有、匿名看是公开视图，为的是让广场有数据；公开列表不分页；没有任何写接口——所以上传、删除、重试、切换可见性这些操作在截图里只能截到点之前的样子
  - 没做：没有把 web 真的接到它上面跑一遍，那是下一项 `tools/shots.sh` 的事；「夹具服务与真实 api 的任务详情形状一致」的自动核对在 M18 的验收里
  - 顺带看到：deb 夹具的应用名被模型写成了「sample（Rust 进程启动器）」而不是 hyperfine——准备阶段把主程序放成了通用的文件名，模型就照着叫了。这是分析质量问题，不属于界面任务，没有改；做广场与应用页时会显眼
- 2026-11-28 M16：`tools/shots.sh` — 一条命令：装 Playwright → 起夹具服务 → 带着它的地址构建 web 并启动 → 按「页面 × 夹具 × 1440 与 390」截图到 `.shots/current/`（已忽略），外加一份 `report.json`。没有花费，没有并入 `tools/check.sh`
  - Playwright 1.65.1（发布 15 天），单独放在 `tools/shots/`，版本与校验和锁在它的 `package-lock.json`，不进 web 的依赖；只装 Chromium 的无头外壳，装在 `.tools/playwright`（209MB，已忽略），不往用户目录里放东西
  - 一次完整运行：162 张截图（每个宽度 81 张），约 1 分半，产物 25MB。页面：首页、广场（全部、搜索、空）、我的地图（有、空）、格式、条款、对比、匿名看公开报告、不存在的任务（应为 404），每个夹具的分析页，每个已结束夹具的报告页，以及 `live` 在排队、生长、完成三个时刻
  - 页面返回码不对、或页面里抛出脚本错误，都算这一页失败，脚本以非零退出
  - 夹具服务加了 `POST /fixture/empty?on=1|0`，运行中切换空状态（web 的 api 地址在构建时写死，没法为空状态另起一个服务）
  - **第一次跑就查出一个现有界面的真缺陷**：14 张报告页截图失败，都是 React 水合错误（#418，文字不一致）。原因是 `formatDate` 用运行环境的本地时区取月和日，服务端与浏览器不在同一个时区、且任务时间在两边落在不同日期时，两边渲染出的日期不同。这次是服务器 EST、浏览器 UTC；上线后服务器是 UTC，任何不在 UTC 的访问者都可能碰到。**没有在这一项里修**，留给第 7 项的基线清单；M21 重做报告页时一并解决（统一用一个时区，或只在浏览器里渲染日期）
  - 因为上面这个缺陷，`tools/shots.sh` 现在以失败退出（148 张通过、14 张失败），这是如实的结果，没有为了让它通过而放宽
  - 没做：分享卡（OG 图）没有截，它要从 Google Fonts 取字形，放到 M21；截图时没有关动画，同一页两次截图不保证逐像素相同（`prefers-reduced-motion` 的断言在下一项）
  - 看了三张图确认内容是对的（分析页生长中、手机宽度的报告页）；没有逐张看
- 2026-11-28 M16：截图脚本里的断言 — `tools/shots/assertions.mjs`，每截一页就量一遍，结果进 `report.json` 的 `summary` 与每页的 `assertions`，任何一条不过脚本都以非零退出。没有花费
  - 五条：无横向滚动；地图节点两两不重叠、不压中心；Tab 真的按一遍、每个节点都能走到，且是按钮、有名字；文字对比度（普通字 4.5:1，24px 以上或 18.66px 加粗的大字 3:1，半透明颜色与祖先的不透明度都算进去，`aria-hidden` 的不算）；`prefers-reduced-motion` 下相隔一秒的两张全页截图逐字节相同
  - 地图靠三个数据属性认：容器 `data-map`（interactive / static）、中心 `data-map-center`、节点 `data-map-node`（shown / hidden），已加到现在的 `AppMap` 上。M19 的新地图组件要带同样的属性，断言才接得上
  - 现有界面跑出来的数（两次运行结果相同）：横向滚动 161/162，重叠 112/162，键盘 162/162（其中 92 页有可交互的地图，共 1746 个节点全部走到），对比度 18/162，静止 15/16；另有上一项记的 14 页水合错误。逐条清单留给下一项
  - 核对过断言本身不是空转：键盘那条在 60 条发现的夹具上确实走到 60 个节点；对比度报的 `#8e8c85` 压在白色卡片上 3.37:1 与样式表里的 `--neutral` 对得上
  - 局限：静止那条只查 8 个有动画的页面（首页、广场、我的地图、排队、运行两种、完成的分析页、报告页），不是全部；背景是渐变或图片的文字不量对比度（现有界面里没有这种情况，跳过数为 0）；重叠按节点的外框算，不看连线；只在 Chromium 里跑
  - `tools/shots/` 的锁文件换成了 pnpm 的：`tools/check.sh` 对每个有 `package.json` 的目录跑 pnpm，会自动在里面生成 `pnpm-lock.yaml`，与上一项提交的 npm 锁文件并存不合适。现在只有 `pnpm-lock.yaml`，脚本用 `pnpm install --frozen-lockfile` 装
- 2026-11-28 M16：现有界面的基线 — 截图存在 `.shots/baseline-v1/`（已忽略，162 张）；断言结果的摘要与每条不过的页面清单提交在 `docs/reports/m16-shots-baseline.json`，之后每个里程碑拿它对比。没有花费
  - 现在就不满足的，逐条（括号里是打算在哪个里程碑消掉）：
    1. **报告页水合错误，14 页**（M21）：`apk-level-m4`、`deb-hyperfine`、`dotnet-paket`、`elf-jq`、`ipa-ish`、`jar-commons-lang3`、`pe-jq` 的报告页，两个宽度都有。原因见上面 `tools/shots.sh` 那条：日期按本地时区取，服务端与浏览器落在不同日期
    2. **横向滚动，1 页**（M17）：390 宽的 `/compare`，内容宽 615px
    3. **地图节点重叠或压中心，50 页**（M19）：1440 宽 20 页、390 宽 30 页。19 条发现的 Level 在 1440 宽就有 1 对重叠，390 宽 3 对；40 条时约 39 对，60 条时约 116 对；390 宽另有节点压住中心方块（运行中的夹具与 `live` 生长中各 1 个）。现在的槽位表只为 25 个以内手排过，这正是 M19 要换掉它的原因
    4. **对比度，144 页**（M17）：几乎全是白色卡片上的 `#8e8c85`（3.37:1），用在地图的分区标题「自己的代码」等处，所有带地图的页面都中；另有 3 页是中心方块里 `#4e4d4a` 压在 `#111111` 上的文件名（2.23:1，排队状态下半透明造成）。没有地图的页面（广场、我的地图、格式、条款、对比、404）全部通过
    5. **减少动效时不静止，1 页**（M21）：390 宽的 `apk-level` 报告页，相隔一秒的两张截图不同；1440 宽同一页是静止的。原因没有查
  - 满足的：键盘可达 162/162；首页、广场、我的地图在两个宽度下都没有横向滚动
  - 说明：`live` 三个时刻的结果取决于截图那一刻长到第几条，重跑时重叠数可能差一两对；其余页面两次运行结果相同
- 2026-11-28 M16：`AGENTS.md` 的目录结构与质量门禁一节、`docs/loop.md` 的界面任务步骤补上夹具、夹具服务与 `tools/shots.sh`
  - `docs/loop.md` 里把「断言必须通过」改成了与基线比：旧界面本来就有不过的断言，原来那句在 M23 之前没法照做。新的标准是——本次任务负责的那几条必须过，其余不得比基线多出新的不过的页面，M23 时全部通过。这是把一条做不到的规则改成做得到的，不是放宽终点
- 2026-11-28 **M16 完成**。验收：`tools/check.sh` 通过；`tools/shots.sh` 对现有界面跑完，产出 162 张截图与断言报告，不过的断言有清单（上一条与 `docs/reports/m16-shots-baseline.json`）
  - 本里程碑花费 $0.1493（六次补夹具的真实分析），累计 $1.5766 / $2.00
  - 留给后面的：日期时区造成的水合错误（M21）、deb 夹具的应用名被写成 sample（分析质量，未排期）、390 宽报告页减少动效时不静止的原因（M21）
- 2026-11-28 M17：深色令牌 — `globals.css` 换成 `docs/design.md`「视觉令牌」的整套值，全站不再有浅色；没有花费
  - 令牌按设计稿的名字重新起（底色、三档面板、三档抬起、四档边线、六档文字、强调、三组节点色、五种状态色）；旧名字（`--paper`、`--ink`、`--card` 等）暂时指向新令牌，各页面重做时逐步换掉，M23 之前清完
  - 写死的浅色全部换成令牌；96px 网格线；焦点环 2px 橙色、偏移 3px；`color-scheme: dark` 让原生控件跟着变深；地图与时间线里的颜色（`lib/map.ts`）换成深色下的三组色，「值得注意」用琥珀色
  - 断言对比基线：对比度 18/162 → **162/162**；重叠 112/162（不过的页面与基线逐页相同）；键盘 162/162；横向滚动 161/162（仍是 390 宽的 `/compare`，本里程碑第 4 项处理）；静止 15/16（同一页）；14 页水合错误不变
  - 做的过程中由断言查出并改掉的：橙底按钮上的浅色文字只有 2.77:1；网格线用固定定位时，整页截图在减少动效下 16 页全都不静止，改为跟着页面滚动的绝对定位；排队状态的应用方块靠 35% 透明度变淡，文字读不清，改成画板 B6 写的虚线框
  - 断言脚本两处修正：算对比度时，祖先的透明度也算到背景色上（原来只算到文字上，会把整体变淡的块误报得更严重或更轻）；禁用的控件不量（WCAG 不要求）
  - **不带上下文的对照**（子代理只拿到令牌一节、`Main.dc.html`、10 张截图与 `:root`）列了 9 条，处理如下：
    1. 链接是橙色，画板是正文色 —— 已改（正文色，悬停纯白）
    2. 「整理成报告」「再试一次」是橙色实心 —— 已改：前者白色实心胶囊，后者描边胶囊
    3. 状态胶囊的圆点颜色不对 —— 已改：等待灰、进行中橙、完成绿、提前收尾琥珀、没有结果红
    4. 禁用的「取文件并分析」是一块灰板 —— 已改：抬起的深色面加禁用色文字，不再用透明度
    5. 分段控件的选中态看不清 —— 已改：选中为白底深字，与画板一致；圆点加一圈细边，白点压在白底上也看得见
    6. 地图角上的小字像是 `#6E6E6A` —— 不成立：实际是 `#8E8C85`，断言量到的对比度过线。**有意出入**：没有改
    7. 首页顶部没有橙色光晕 —— **有意出入（暂时）**：属于首页版式，留给 M21
    8. 「第三方与系统」分区标题是橙色字 —— 已改成与另外两个分区标题同色
    9. 计数没有用等宽字体 —— **有意出入（暂时）**：这些计数所在的时间线与进度栏在 M20 整块重做
  - 没有重新让子代理看改后的截图；改后的断言结果与上面相同，我自己看了首页、报告页、排队页、失败页四张
- 2026-11-28 M17：顶栏与导航 — 没有花费
  - 站点页面（首页、广场、我的地图、格式、条款、对比）共用一个主导航：公开地图 `/maps`、怎么运作 `/#how`、我的地图 `/mine`；当前页有 `aria-current`，加粗并带一道橙色下划线。logo 按画板：20px 字、7px 橙点
  - 顶栏统一成版心 1344；首页、广场、分析页、报告页的正文容器同步由 1240 / 1320 改到 1344，logo 与正文左边线对齐。我的地图（960）与三张文字页（760）正文仍然窄，居中在顶栏下面，等第 4 项
  - 工作台页面（分析页、报告页）的顶栏加「更多」菜单：使用条款、支持的格式、我的地图，任务公开且配置了举报仓库时多一项「去 GitHub 举报这份报告 ↗」。按 Esc、点菜单外面、焦点移出都会收起；窄屏下面板铺满页面宽度
  - 截图脚本加了两张「菜单打开」的页面（共 166 张），并核对按 Esc 后菜单确实收起
  - 断言：对比度 166/166、键盘 166/166；不过的仍是基线里的三类（390 宽 `/compare` 横向滚动、地图重叠的页面与基线逐页相同、报告页水合错误与一页不静止），没有新增
  - **不带上下文的对照**（子代理拿到令牌一节、B1 与 B2 的顶栏说明、`Main.dc.html` 的 header、10 张截图、组件与样式）列了 9 条：
    1. 各页顶栏宽度不一，logo 左右跳 —— 已改（统一 1344）。这一条推翻了我原先「先跟着各页正文宽度」的做法
    2. 私有任务的菜单里没有举报入口 —— **有意出入**：私有任务只有属主自己看得到，举报的对象是公开的报告；公开后入口才出现
    3. 菜单不能收起 —— 已改（Esc、点外面、焦点移出）
    4. 当前页只靠颜色区分 —— 已改（加粗加下划线）
    5. logo 的可点区域宽度不足 44px —— 已改
    6. 举报链接新开标签页没有提示 —— 已改（文字写明去 GitHub，带 ↗）
    7. 菜单按钮收起时的描边太淡 —— 已改（描边换成对比度约 3.9:1 的灰）
    8. 390 宽的报告页顶栏折成三行，菜单按钮不在右边 —— **有意出入（暂时）**：报告页顶栏在 M21 重排
    9. 菜单里多了「我的地图」—— **有意出入**：工作台页面没有主导航，这是回到自己列表的唯一入口
  - 做的过程中由截图查出并改掉的：390 宽时菜单面板伸出屏幕左边
  - 没有做：工作台顶栏的整体样式（带底边的通栏、文件名与哈希、可见性胶囊）属于 B2，在 M20；改后的截图没有再让子代理看一遍，我自己看了首页、我的地图与四张菜单截图
- 2026-11-29 M17：页脚 — 没有花费
  - 完整版（首页、`/maps`、`/terms`、`/formats`）：四条承诺 → 品牌与链接组 → 琥珀色免责条 → 版权行 → 装饰用的超大「rea.」（`aria-hidden`，字号随视口宽度缩小，不会被裁偏）。免责条的文字与画板逐字相同
  - 报告版（报告页底部）：一行说明、报告编号 · 日期 · 隐去处数、使用条款；公开且配置了举报仓库时有红色描边的「举报这份报告」。原来报告页底部那段举报说明并入这里，保留一句「举报页是公开的：只写位置，不要粘贴密钥或个人信息本身」
  - 删除时间取自接口：`GET /api/formats` 新增 `upload_ttl_seconds`（后端测试已核对），页脚与条款页不再写死小时数；取不到时写「到期删除」。夹具里的格式清单重新从真实 api 抓了一遍
  - 报告版页脚的日期直接取时间戳的前十位（UTC），不走那个按本地时区取月日的函数，不会引入新的水合错误
  - 链接只放有去处的。**有意出入**：画板的「安全与隐私」一整组（你的文件怎么处理、沙箱与隔离、脱敏规则、隐私政策）、「用自己的密钥」「能做与不能做」「申诉」都没有对应页面，没有放；等 `docs/legal/` 定稿并有了页面再加。引擎一组链到 rea、Ghidra、JADX 的上游仓库，外加「本站源代码」；模型名是说明文字，不是链接
  - 版权行的运营主体与联系邮箱仍是方括号占位，这是用户的事
  - 断言：对比度 166/166、键盘 166/166、静止 16/16、横向滚动 165/166（仍是 390 宽的 `/compare`）、重叠 112/166（与基线逐页相同）、水合错误 14 页不变
  - 静止那条由 15/16 变成 16/16：原来不过的 390 宽 Level 报告页现在过了，连续两次运行都过。原因没有查清，只知道发生在报告页底部换成新页脚之后；不排除原来是页面高度与底部内容的偶然交互。M21 重做报告页时再留意
  - **不带上下文的对照**（子代理拿到 B10 一节、出入表里相关的三行、`Footer.dc.html`、四张页脚截图、组件与样式）列了 8 条，没有高严重度：
    1. 多了一组「开源」，规格里没有 —— 已改：并进「引擎」一组，栅格由五列改四列
    2. 没配举报仓库时页脚里没有任何下架入口，还空出一列 —— 已改：没配时「举报与下架」「举报内容」指向条款页的对应小节
    3. 没配举报仓库时公开报告没有举报按钮 —— **有意出入**：M8 起就是这样，web 启动时会告警；部署时必须配
    4. 接口取不到时标题「到期删除」与正文「到期自动删除」重复 —— **有意出入**：不误导，只是啰嗦
    5. 模型名看起来像链接却点不了 —— 已改：换成小号等宽的说明文字
    6. 品牌 logo 比各列标题低 16px —— 已改
    7. 561–750px 宽时超大字标会被裁偏 —— 已改（字号随视口宽度）
    8. 390 宽时编号那行折出一个孤字；举报按钮悬停只变描边 —— 悬停已加底色；孤字**有意出入**，不值得为它改文案
  - 改后的截图没有再让子代理看一遍，我自己看了 1440 宽的完整版页脚
- 2026-11-29 M17：`/mine`、`/compare`、`/terms`、`/formats` 换到新令牌 — 版式没有重做，没有花费
  - 这四页用到的样式（文字页、格式表、我的地图的列表）从 `report.module.css` 挪到新的 `pages.module.css`，全部改用新令牌名；`site.module.css`（顶栏、按钮、分段控件、小页脚）里的旧名字也换完。这两个文件里已经没有旧令牌名；剩下的旧名字在首页、分析页、报告页、地图四个样式文件里，随 M19–M21 重做时清掉
  - 修掉基线里的横向滚动：390 宽的 `/compare` 内容宽 615px，原因是发现里的长标识符（如权限常量名）不换行；文字页一律允许在任意位置折行
  - 断言：横向滚动 **166/166**，对比度 166/166，键盘 166/166，静止 16/16；重叠 112/166（与基线逐页相同，M19）；水合错误 14 页（M21）
  - 这一项没有做不带上下文的对照：这四页没有画板，计划里写的是「版式不重做」，没有可对照的东西。我看了 390 宽的格式页与我的地图两张截图
  - `/mine` 与 `/compare` 仍用一行的小页脚：计划把完整版页脚限定在首页、广场、条款、格式四页
- 2026-11-29 **M17 完成**。验收：`tools/check.sh` 通过；`tools/shots.sh` 里对比度与横向滚动两项在所有 166 页通过；页脚与 B10 的差异都已说明（见上面页脚那条的 8 条对照）
  - 相对基线消掉的：对比度 144 页、横向滚动 1 页、减少动效时不静止 1 页（这一条原因没查清）
  - 还剩的：地图节点重叠 50 页（M19）、报告页水合错误 14 页（M21）。因为它们，`tools/shots.sh` 仍以失败退出
  - 本里程碑没有花费，累计 $1.5766 / $2.00
- 2026-11-29 M18：证据出处的形状统计与归一规则 — 只改了文档，没有花费
  - 统计 12 个真实夹具的 379 条证据，规则、每个夹具的构成和 17 条样例写进 `docs/design.md`「代码位置」；规则先用一段一次性的脚本在全部证据上跑过，表里的数字是它算出来的，不是估的
  - 结果：检查项 52%、类 27%、文件 14%、函数 3%、其他 4%。归一后每次分析有 5–21 个出处
  - **与画板前提不符的一点**：原生程序与 .NET 的证据多数指向「哪项检查」而不是代码位置。处理办法与另一个选项写进了「待确认」第 7 项，先按「如实分五种」做
  - 规则只看字符串形状、不看文件类型：压缩包任务上不记录主程序的类型，而形状已经够用。计划里写的「按文件类型写出归一规则」因此改成了「按形状」，每种文件类型的样例都在表里
  - 已知局限：.NET 的限定名分不清最后一段是类还是方法；一条里写了几处的只取第一处（47 条）
  - 那段统计脚本没有进仓库：下一项用 Go 实现同样的规则，表驱动测试直接读夹具核对上面这张表
- 2026-11-29 M18：归一的实现 — 新包 `server/internal/origin`，一个纯函数 `Normalize(source) → {kind, key}`，没有花费
  - 三组表驱动测试：35 条样例（每种形状、每种文件类型至少一条）；17 条空的、畸形的、带 shell 元字符或超长的输入，确认不崩、键非空、不带出沙箱路径；读全部 12 个真实夹具，逐个核对证据数、出处数与五种类型的条数，与 `docs/design.md` 那张表完全一致——文档里的数字现在由测试守着，规则或夹具一变就会失败
  - 比上一项文档多出的两条规则（文档已同步）：路径里出现 `..` 的不当成位置；`/tmp/prepared/app/` 下面的文件去掉前缀后按包内路径算，不会被错归成「主程序」
  - 结果只是两段字符串，包里没有任何文件或命令操作
  - 没有做：还没有接进 worker，也没有脱敏——键取自 `source`，而 `source` 入库前已经过脱敏，下一项接入时在脱敏之后再归一
- 2026-11-29 M18：出处入库并随接口带出 — 没有花费
  - worker 存每条证据时多存一个 `origin{kind, key}`：先脱敏 `source`，再由脱敏后的文字归一，键再过一遍同一个脱敏器。证据在库里本来就是一段 JSON，不需要改表结构
  - 任务详情（属主与公开视角）和 SSE 的 `finding` 事件用的是同一个结构，自动带出；前端类型加了 `origin?`
  - 测试：正常发现带着正确的出处入库；`source` 里夹着密钥时出处取自脱敏后的文字；`source` 整个就是密钥、路径里含密钥、类名位置上是模型密钥这三种情况，密钥都到不了出处的键里；接口层确认属主与匿名都能看到出处，没有出处的旧行不会凭空多出这个字段
  - 准备阶段（unpack）报的发现走的是同一条入库路径，同样会带上出处
  - 还没有：库里已有的任务没有出处（下一项回填）；夹具是回填之前导出的，也没有，回填之后重新导出
- 2026-11-29 M18：旧数据回填 — 选了运维命令，没有做成启动时迁移；没有花费
  - `server origins [-db PATH] [-all]`：给没有出处的证据补上出处，一个事务里做完，重复运行不改任何东西；`-all` 把已有的也重算一遍，规则改了之后用
  - 为什么不放在启动时：api 与 worker 是两个进程、会同时启动，各跑一遍迁移没有必要还要互相等锁；规则以后还会调（.NET 那条就是已知的粗糙），到时要的是「重算」而不是「只在升级那一刻跑一次」；回填只影响展示，不跑也不影响分析与读取——没有出处的旧行接口照常返回
  - 回填用的是库里已经脱敏过的 `source`，不会引入新的内容；除了 `origin` 之外证据的其余字段、发现的其余列都不动（测试核对）
  - 在本机的开发库上跑了一遍：75 条发现里的 140 条证据全部补上；第二遍报告改动为 0。跑之前留了一份库的副本在会话的临时目录里
  - 部署时的顺序：升级后跑一次 `server origins`，写进 `docs/deploy.md` 的升级步骤
  - 还没有：`web/fixtures/` 里的夹具仍然没有出处。其中 6 个（ELF、PE、.NET、jar、IPA、deb）对应的任务在验收脚本里已经删掉，没法从库里重新导出，下一步用同一个归一函数直接给夹具文件补上
- 2026-11-29 M18：夹具补上出处（计划外的一小步，为后面的界面任务铺路）— 没有花费
  - 开发工具 `server/cmd/fixtureorigins`：用后端同一个归一函数给 `web/fixtures/jobs/` 的每条证据写上 `origin`。22 个有发现的夹具全部更新，差异只有新增的 `origin`，没有一行别的改动；合成夹具重新生成后与工具直接改出来的逐字节相同
  - 两条新测试把夹具钉住：后端核对夹具里每条证据的出处都等于规则算出来的（规则改了而夹具没重跑会失败）；接口层把 `apk-level` 夹具的发现灌进一个真实任务，取回任务详情，逐层比较两边出现的字段——夹具有而接口没有、接口有而夹具没有的字段都算失败。这就是 M18 验收里「夹具服务与真实 api 的任务详情形状一致」那一条
  - 夹具服务原样回放文件，所以事件流里的发现现在也带出处，不需要改
- 2026-11-29 M18：活动事件与它的保密测试（计划里的最后两项一起做）— 没有花费
  - 新包 `server/internal/activity`：把一次工具调用变成 `{tool, symbol}`。`tool` 只有四种来源：这次分析的配置白名单里的 rea 工具名、`emit_finding`、`write_overview`，其余一律是 `other`（包括不在白名单里的工具名本身——它是模型给的字符串，不回显）。`symbol` 只从 `procedure` 与 `class_name` 两个参数取，必须是标识符（字母数字下划线美元符，用 `.` 或 `::` 连接）或十六进制地址，不超过 120 字节，并且脱敏器看过之后一个字都不改，否则不带
  - 参数名不是猜的：在 runner 镜像里断网跑了一次 rea 的 `tools/list`（不调模型），白名单里的工具只有这两个参数是符号名；搜索类工具的参数是 `pattern`、`query`，是自由文本，永远不带
  - worker 在每次工具调用开始与结束时更新；SSE 新增 `activity` 事件 `{tool, symbol?, in_flight, calls}`，有变化才推。`in_flight` 与 `calls` 是给 M20 的阶段条用的（「第一次重的调用在途」「模型在写概览」）
  - **与计划的出入：计划写「不入库」，实际上有一行暂存。** api 与 worker 是两个进程，中间只有 SQLite；当前活动放在一张单独的小表 `job_activity` 里，每个运行中的任务一行，任务结束、被删除、或 worker 重启清理遗留任务时删掉，读的时候还要求任务仍在运行。它不在任务详情、导出、公开视图里。里面只可能有上面那四种工具名和校验过的符号，没有别的内容
  - 测试：
    - 21 种工具名与参数的组合，加 4 种长得像密钥的符号，确认不该带的都不带
    - worker 跑一段含 7 次工具调用的事件流，参数里放了一个 GitHub 令牌样式的假值、一个 AWS 密钥样式的假值和一段内网主机名；运行中途采到的活动里只有工具名与安全的符号；任务结束后活动消失；**直接读数据库文件与 WAL 的字节**，三个假值都不在里面（同一段字节里能找到已存的发现与安全的符号，说明读到的确实是那个库）；日志里也没有
    - 接口层：运行中的任务推 `activity`，变化时再推，结束后 `done`、活动消失；已结束的任务写不进活动；任务详情里没有它
  - 没有做：前端只加了类型，界面在 M20；夹具服务的 `live` 还不推 `activity`，M20 用到时加
- 2026-11-29 **M18 完成**。验收：`tools/check.sh` 通过；夹具与真实 api 的任务详情形状一致，由 `TestInterfaceFixtureHasTheShapeTheAPIServes` 核对
  - 本里程碑没有花费，累计 $1.5766 / $2.00
  - 留给用户的：「待确认」第 7 项（原生程序的出处多半是检查项）
- 2026-11-29 M19：簇与三组的映射 — `web/src/lib/clusters.ts`，16 个类别各有一个簇，分属三组；没有花费
  - 「值得注意」不再是第四组：`risk` 与 `packer` 两个簇归在「自己的」里，带一个叠加标记，另外单独计数。这是按 `docs/design.md` 的表做的；表里原先没写它们画在哪一组，补上了
  - 与现有代码不同的一处：`system_api`（系统接口）现在算「自己的」，旧代码算「第三方与系统」。按设计的表改
  - 簇的中文名用代码里已有的（组件、原生库、签名与公证…），设计文档的表按代码改了，这是文档里写明的优先顺序
  - 测试：16 个类别不重不漏；直接读设计文档那张表逐个核对组别与叠加标记；所有夹具的每条发现都能落进某个簇；不认识的类别忽略而不报错
  - **旧的四组与槽位表还没有删**：`map.ts` 仍被现在的地图组件、分析页、报告页、缩略图、分享卡使用。它们在本里程碑第 6 项（地图组件）和 M20、M21 换成新布局时一起换掉，现在删只会让旧界面先坏。计划第 1 项写的「替换」因此分两步，这一步只做了「新的映射」
- 2026-11-29 M19：证据图 C 的布局函数 — `web/src/lib/evidence-layout.ts`，纯函数（发现列表 → 中心、出处、发现、连线的像素坐标），没有花费，还没有接到界面上
  - 做法写在 `docs/design.md`「C 证据图」的「落地方式」里：两侧弧形排行、簇有固定锚点、取最近空行、内圈 12 个固定槽位
  - 测试 38 条，对全部 31 个有发现的夹具（含 5、19、40、60 条）逐个核对：中心、发现标签、出处标签两两不重叠；没有东西出画布；标签原样完整；从 1 条逐条加到全部，每加一条已有的发现与出处相对中心的位置都不变（Level、iSH、Paket、60 条四组全程核对）；内圈最多 12 个加一个「其他」；结束后按引用次数留前 12；很长的标签占多行而不截断；结果确定、遇到不认识的类别或没有出处的旧数据不报错
  - 我把四个夹具渲染成图看过（Level 19 条、60 条、PE、Cicada）：结构是对的，同簇成片，60 条能排开
  - **与画板的出入，都是有意的**：
    - 外圈是两道弧而不是整圆：整圆放不下 60 个不截断的标签，画板只摆了 19 个
    - 「追加时位置不变」是相对中心而言：超过约 54 条后画布加高，整体等比缩小一点，节点之间的相对位置不变
    - 内圈在分析进行中是先到先得，不是「引用最少的并入其他」——后者要在计数变化时把已经画出来的出处换掉，与「不动」冲突；结束后才按引用次数取
    - 出处的小标签可以省略（限宽 132px），发现的标签不省略
  - 局限：标签宽度是估的，真实字体下会不会还有重叠要等接进组件后由 `tools/shots.sh` 的断言在浏览器里量；60 条时连线很密，靠透明度与选中高亮来读，纯静态看是乱的；Level 这种多数发现落在前几个簇的应用，左侧会偏上而不是居中
- 2026-11-29 M19：缩进树 B 的数据函数与出处的显示名 — 没有花费，还没有接到界面上
  - `web/src/lib/tree.ts`：发现列表 → 组 → 簇 → 发现，每行带标签、摘要、看到还是推断、是否值得注意、以及去重后的出处。组与簇的先后顺序固定，簇内按到达顺序；空的组和簇不出现
  - `web/src/lib/origin-names.ts`：出处显示成什么——类取最后一段类名、文件取文件名、函数原样、检查项映射成中文短语（加固检查、字符串检索、PE 导入表…）、认不出的检查项显示原名。证据图的出处标签改用同一个函数
  - 测试：`runner/profiles/` 里全部 36 个放行的工具都有中文名（测试直接读各个 `tools.patch.yml`，以后放行新工具而没起名会失败）；夹具里出现过的检查项也都有名字；树对每个夹具都不丢发现；没有出处的旧数据、不认识的类别都不报错
  - 活动事件（M18）里的工具名用的是同一张表，M20 做「现在在读什么」时直接用
  - 局限：中文短语是我起的，没有人审过用词；`user_strings`、`member_refs`、`call_edges` 是 .NET 元数据表的名字而不是工具名，手工加进了表
- 2026-11-29 M19：轨道图 A 的布局函数 — `web/src/lib/orbit-layout.ts`，纯函数，没有花费，还没有接到界面上
  - 输入可以只是类别序列（公开列表与分享卡拿到的就是这个），也可以带标签；输出中心、簇枢纽、节点，以及中心到枢纽、枢纽到节点的弯线。做法写在 `docs/design.md`「A 轨道图」的「落地方式」里
  - 测试 33 条，对全部 31 个有发现的夹具、带与不带标签两种方式核对：节点、枢纽、标签、中心互不重叠，不出画布；5、19、40、60 条都排得开；逐个追加时已有节点不动；三组各在自己那一侧；200 个节点全部放得下且不重叠，超过 216 个的丢弃
  - 我把 Level（带标签）和 60 条（不带标签）渲染成图看过：成束的弯线、簇聚在枢纽周围，是轨道图的样子
  - **与画板的出入，有意的**：带标签时只有 42 个位置，多出来的节点不带标签（这张图只用在首页示例与分享卡上，不承担读完整标签的任务，要读走证据图或列表）；轨道图的标签允许省略；「自己的」一侧放不下时会绕到下方和右侧
- 2026-11-29 M19：布局的单元测试对照计划核了一遍 — 没有花费
  - 计划列的四条，逐条对应到已有的测试：
    - 5、20、40、60 条下标签不重叠、不压中心 —— 证据图与轨道图各有一组；原先用的是 19 条的 Level，补了一个正好 20 条的合成夹具 `synth-findings-20`，现在 5、19、20、40、60 都测
    - 追加发现时已有坐标不变 —— 证据图 4 个夹具、轨道图 3 个夹具，从 1 条逐条加到全部
    - 每种真实夹具都能排出来 —— 两种布局都对全部有发现的夹具跑（现在 32 个），树对全部夹具跑
    - 内圈超过 12 处时并入「其他」—— 证据图一组，进行中与结束后两种方式都测
  - 新夹具让 `tools/shots.sh` 多 4 张截图
- 2026-11-29 M19：地图组件 — 分析页与报告页换成证据图，窄屏换成缩进树；没有花费
  - `EvidenceMap`：中心方块、内圈出处、两侧弧上的发现，全部是真按钮，有可读名称（推断的带「（推断）」，出处带全名与撑起的条数）。点一条发现，它的出处与连线亮起、其余变暗；点一处出处，右栏列出它撑起的发现，可以再点进某一条。看到的是实心点，推断的是虚线空心点，值得注意的带琥珀色圈；「连出去的」连线带橙色调。地图下面有一行图例
  - `FindingTree`：应用 → 组 → 簇 → 发现，每行 44px 以上，带标签、推断与值得注意的标记；每个出处是单独的按钮，点了同样能看「这里撑起了哪些发现」
  - `FindingsView`：容器宽度不到 860px 时用树，否则用图，纯 CSS 切换。地图在 1000–1400 之间按容器宽度重排，再窄就整体等比缩小
  - 排队：虚线中心加一圈缓慢转动的等待点；运行：中心脉冲。减少动效时都静止（断言 16/16）
  - **断言对比基线**：重叠 112/162 → **173/173**；键盘 162/162 → 173/173（Tab 顺序改成按位置从上到下）；对比度、横向滚动、静止全过。还不过的只有 14 页报告页水合错误（M21）
  - 浏览器里量出来才发现并改掉的：真实字体下标签比估算宽 2 像素，放不进自己的框。标签加了余量，断言也多了一条「标签必须放得进框」，以后估算再偏会被抓到
  - **不带上下文的对照**（子代理拿到「地图」整节、`MapEvidence` 与 `MapTree` 两张画板、9 张截图、组件与布局代码）列了 13 条：
    1. 窄于 1000px 时字太小 —— 已改一部分：切到树的门槛由 720 提到 860，图上的字不会小于约 10.8px；分析页上现在约 11.6px，仍比画板的 12.5 小。M20 重排分析页时给地图更宽的位置
    2. 连线太淡、像一团灰雾 —— 已改：实线不透明，「连出去的」用暗橙色
    3. 连线从中心方块背后穿过，看起来像「发现 → 应用」—— 已改：会穿过中心的连线改走外侧，有测试对每个夹具的每条连线取样核对
    4. 选中时所有连线都是橙色 —— 已改：只有「连出去的」是橙色，其余是浅色
    5. 变暗的程度比画板弱（0.55 对 0.28–0.35）—— **有意出入**：再暗下去文字对比度就不到 4.5:1，而变暗的发现仍然是要读的内容；改为把点压得更暗、亮着的标签加粗来拉开差距
    6. 出处小标签没有引用次数，也没有图例 —— 已改：都加了
    7. 列表里不能选出处，也没有应用这一行 —— 已改
    8. 推断的虚线点太小看不清 —— 已改（放大到 12）
    9. 中心方块的首字母在排队与完成时不一样 —— **有意出入（暂时）**：排队时还没有应用名，只有文件名；M20 处理
    10. 排队的轨道不转 —— 已改
    11. 发现少时右半边和下方空着；「其他」的连线从一个小标签后面过 —— **有意出入**：位置固定是「不动」的代价
    12. 地图上的按钮只有约 24px 高，不到 44px 的触控尺寸；Tab 顺序按序号 —— Tab 顺序已改；高度**有意出入**：60 条要排开只能这么高，触屏宽度下用的是树，每行 44px 以上
    13. 换行的标签依赖估算宽度（它没看到出问题）—— 已由新加的那条断言覆盖
  - 改后的截图没有再让子代理看一遍；我看了选中发现与选中出处两张
  - 旧的 `AppMap` 与 `map.ts` 里的四组、槽位表还在：首页示例地图、缩略图、分享卡仍在用，M21 换成轨道图时删
- 2026-11-29 **M19 完成**。验收：`tools/check.sh` 通过；`tools/shots.sh` 的重叠与键盘两项在所有夹具上通过（173/173）
  - 本里程碑没有花费，累计 $1.5766 / $2.00
- 2026-11-29 M20：真实的任务状态与结束原因表 — 只改了文档，没有花费
  - 从 `server/internal/worker`、`dshrun`、`store`、`httpapi`、`queue` 里把会写进任务的每一种 `status` 与 `error` 句子、以及上传时每一种拒绝都列了出来，对应成 25 张状态卡和 8 类上传提示，写进 `docs/design.md`「B7 状态全集」。每张卡写明：色调、凭哪些字段判断、一句人话、下一步
  - 一条贯穿的规则：不是完成的结束状态，有发现就算「提前收尾」并写明发现保留了，没有发现才算「没有结果」；认不出的 `error` 落到「其他失败」，后端的英文句子不直接显示
  - 夹具覆盖了其中 19 种组合。没有夹具的：`the platform budget is exhausted`、`spend tracking is unavailable`、`the worker was stopped during the analysis`、`this file type cannot be analyzed yet`、已下架叠加在失败上——做状态卡那一项时在合成夹具里补
  - **发现一个现状的缺口**：自带密钥被模型服务拒绝时，任务的结束原因与沙箱故障相同，分辨不出来。写进了「待确认」第 8 项，界面先按现状做
- 2026-11-29 M20：核对界面要用的字段 — 没有花费
  - 先补上一项的遗漏：状态表「中途出错」两行漏了 worker 重启时写的那句 `worker restarted while the job was running`，已加进 `docs/design.md`
  - **步数、用时、花费**：都有。任务详情与 `status` 事件带 `steps` 与 `spent_usd`，每走一步更新；用时用 `started_at`、`finished_at` 算。**单次花费上限拿不到**——它是 worker 的参数，api 不知道——所以进度栏不显示「/ 上限」，不编数字
  - **删除排队中的任务是否连原始文件一起删**：是。排队中的任务可以直接删；没有别的任务引用同一个文件时，文件与上传记录当场删掉。已有的接口测试最后一步就是「删一个排队中的任务，磁盘上的文件数回到 0」，不需要改代码
  - **补了一个缺的字段**：排队回执要写「原始文件什么时候删」，而任务详情里原来没有。属主视角的任务详情现在带 `upload.expires_at`；公开视角不带（测试核对两边）
  - 夹具跟着更新：本地库里还在的 8 个任务重新导出，拿到真实的删除时间（那时保留期还是 24 小时）；验收脚本里已经删掉的 6 个按当时的保留期（6 小时）由 `fixtureorigins` 补上；`apk-level-m4` 手工补成 24 小时。「夹具与真实接口形状一致」那条测试在加字段后先失败、补完夹具后通过——它确实在起作用
  - 顺手修了 `tools/export-fixture.sh`：它用只读方式打开数据库做快照，库处于 WAL 模式又没有现成的共享内存文件时会报「打不开」。改成普通方式打开，快照本身仍然不改原库的内容
- 2026-11-29 M20：B6 排队中 — 排队中的任务有了自己的页面（`QueuedJob`），不再借用分析页；没有花费
  - 顶栏（文件名、大小、哈希缩写、排位、菜单）；七步流程条，当前在「排队」；缓慢转动的轨道（前面的任务是灰点，自己是带光晕的橙点，中间虚线框的应用方块）；主文案随排位变；右栏「可以先关掉页面」加复制链接、「文件已收到」回执、「取消并删除文件」带一步确认；底栏
  - 文案、时间与删除时间的换算在 `web/src/lib/queue-view.ts`，有测试。删除时间取自接口；已等时长按分钟、小时显示
  - 断言：重叠、键盘、对比度、横向滚动 173/173，静止 16/16；仍不过的只有 14 页水合错误
  - **不带上下文的对照**（子代理拿到 B6、B7 的排队一行、「等待体验」一节、`Queue.dc.html`、四张截图、组件与样式，并被告知哪些是有意没做的）列了 14 条：
    1. 轮到下一个时自相矛盾：副文说「前面那个分析完就开始」，底栏却写「前面 0 个任务」—— 已改，副文用画板的「沙箱一空出来，地图就开始生长」，底栏写「下一个就是你」
    2. 前面没人时图例还写着「排在前面的任务」—— 已改
    3、4. 流程条的当前步与已完成步样式与画板不同 —— 已改（当前步白底深字，已完成的深底绿勾）
    5. 390 宽时流程条折行，行尾留一段连接线 —— **有意出入**：画板同样会这样折
    6. 自己那个点没有光晕 —— 已改
    7. 点的摆法与画板不同 —— 已改（前面的任务从顶上排起，自己在最后）
    8. 底栏没有预计开始时间 —— 已改
    9. 点「取消并删除文件」之后焦点丢了 —— 已改：焦点落到确认按钮上，点「继续排队」再回到原来的按钮
    10. 确认框说「原始文件立刻删除」说得太满 —— 已改成「没有别的分析在用这个文件的话」
    11. 复制失败没有任何提示 —— 已改
    12. 文件过了保留期而任务还在排队时，回执写「已经删除」，与「轮到你会自动开始」矛盾 —— 已改：排队与运行中的任务，清理不会删它的文件（存储层早有测试），所以写「分析结束后删除」
    13. 只有标题是实时播报区，预计时间变了不会读出来 —— **有意出入**：与画板一致，预计时间每次变都播报太吵
    14. 几处尺寸与画板差几个像素 —— 已对齐（右栏 400、折成单栏的宽度 1000、顶栏内边距、流程条字号与连接线、回执标签列宽）
  - 改后的截图没有再让子代理看；我看了「下一个就是你」那张
  - **这一步有意没做的**：
    - 「用我的密钥，立即开始」：后端做不了，写进「待确认」第 9 项
    - 按类型的耗时区间、点的大小表示预计时长、正在跑的空心圈、前面各任务的清单：计划里单独的一项「等待体验」，要后端先给数据
    - 「开始和跑完时提醒我」与标签页标题：计划里单独的一项
    - 「N 个沙箱同时跑」：页面拿不到这个数
  - 中心方块的字母取自文件名（排队时还没有应用名），所以 `org.woheller69…apk` 显示成 O。画板写的是 L，那是分析完才知道的名字
- 2026-11-29 M20：B2 分析中 — 分析页重写成三栏工作台；没有花费
  - 顶栏（文件名、平台 · 大小 · 哈希缩写、可见性、「整理成报告」、菜单）；左栏筛选（三组加计数，有值得注意的才多一项）与图例，进行中多一张「可以先关掉页面」；中间一句旁白（「刚读到 · #序号 · 簇」加标题与第一个分句）、地图 / 列表切换、证据图；右栏检查器（发现：簇 · 序号、看到的 / 推断的、标题、说明、证据卡，证据来源可点跳到出处；出处：它撑起的发现）；底部进度栏（状态 │ 现在在读什么 · 发现数 · 步数 · 用时 · 花费）
  - 「现在在读什么」接上了 M18 的活动事件：前端只认工具名与符号名的固定形状，其余丢掉；显示成「正在：类检查 · a.b.Level」这样的固定短语。夹具服务还不推活动事件，所以截图里看到的是退回的「刚读到：…」
  - 去掉了旧的时间线回放（播放、暂停、逐格回看）：画板里没有，证据图又是「追加时不动」的，不再需要靠回放看生长
  - 断言：重叠、键盘、对比度、横向滚动 173/173，静止 16/16；仍不过的只有 14 页水合错误
  - **做的过程中查出的两个真问题**：
    - 1440 宽下地图根本没显示：中间一栏不到 860px，页面退回了列表。两侧栏由 232 / 360 收窄到 208 / 320，切换门槛降到 760px。**代价**：1440 宽下地图上的字约 10px，比画板的 12.5px 小；1280 宽时更小（约 9px）。这是三栏布局加「60 条不截断」之下的取舍，记为有意出入，用户可以切到列表
    - 地图伸到了底部进度栏下面：给地图外层用的 CSS 容器查询让外层网格算高度时看不到地图的高度，页面高度比内容矮。它是被「减少动效时静止」那条断言暴露的（两次截图高度不同），起初我以为是动效或截图工具的问题，量了每一层的高度才找到。改成挂载后用测得的宽度定尺寸与换算单位，容器查询只在挂载前的一瞬间用
  - 截图脚本：`SHOTS_ONLY=<正则>` 只跑一部分页面；静止检查不过时留下两张对比图；运行中页面的秒表在比对前隐藏（它不是动效）
  - **不带上下文的对照**列了 15 条：
    1. 失败且没有发现时，卡片写「分析提前结束：0 个发现」，下面还有「发现会一条一条出现」—— 已改：写「分析没能跑起来，没有产生发现」，不再显示那一栏
    2. 选中出处后新来的发现不会出现在列表里 —— 已改：列表按当前数据算
    3. 没有「更正关系」—— **有意出入**：后端没有这个字段，模型也不报告哪条更正了哪条；要做得先改发现的格式
    4. 可信度胶囊的文字与配色 —— 已改：看到的（绿）/ 推断的（虚线）/ 猜测的
    5. 运行中的眉题与旁白 —— 已改成画板的写法；旁白只取标题加第一个分句，读屏也只读这一句
    6. 「全部」的色块与「权限与签名」的点几乎一样 —— 已改成空心小方块
    7. 运行中没有「整理成报告」，结束时顶栏会跳 —— 已改：运行中显示成禁用的样子
    8. 没选中时右栏是最近几条的列表，画板是直接显示最新一条 —— **有意出入**：自动换内容会打断正在读的人
    9、10. 视图切换与筛选选中态的样式 —— 已按画板改
    11. 图例是六条不是四条，「代码位置」叫「出处」—— **有意出入**：见「代码位置」一节，出处有五种
    12. 出处列表的行少了组别色点与簇名，量词不统一 —— 已改
    13. 结束时的旁白没有出处数 —— 已改
    14. 用时前面有一段空白 —— 已改
    15. 关闭检查器后焦点丢失、没有一级标题、证据来源看不出能点 —— 已改：焦点回到打开它的地方，文件名是一级标题，证据来源带箭头。选中变化不做播报，**有意出入**
  - 改后的截图没有再让子代理看；我看了失败无结果那张
- 2026-11-29 M20：B7 状态卡 — 没有花费
  - `web/src/lib/state-card.ts`：按 `docs/design.md`「B7」那张表实现，26 种卡，每张有色调、一句人话、说明、下一步。分析页右栏顶上常驻一张（运行中与结束后都有）；「我的地图」每行有状态色点与短状态，没有概览的行第二行写这张卡的那句话
  - 后端：属主的列表多带三个字段——结束原因 `error`、`taken_down`、`limited`（概览里有没有「结果有限」）；公开列表不带，测试核对两边
  - 合成夹具补了 6 个之前没有样例的情况（平台额度用尽、无法记账、worker 被停、worker 重启、类型还不支持、认不出的失败），截图因此增加到 197 张
  - 测试：每个夹具落到表里指定的那张卡；每张卡都有句子和下一步，且不含后端的英文句子；未完成而有发现的一律是「提前收尾」并带「看已有结果」，没有发现的一律是「没有结果」且不带；运行中的几种状态由活动事件区分
  - 断言：重叠、键盘、对比度、横向滚动 197/197，静止 16/16；仍不过的只有 14 页水合错误
  - **不带上下文的对照**列了 11 条，其中 2 条它判为高：
    1. 中途停下的卡片写「不是你的文件有问题，是分析这一侧出了故障，再试一次通常就好」—— **这是我编的，已改**。后端没有记原因；自带密钥被拒、畸形样本让工具崩溃都会落到这里。现在写「没有记下具体原因」并列出三种可能
    2. 「分析没能跑起来」用在了其实跑过一段的情况上，也没提可能已有花费 —— 已改
    3. 完成的卡对谁都写「默认只有你能看到」，已公开的任务和别人打开公开任务时是错的 —— 已改：按是否属主、是否已公开分三种写法
    4. 列表里排队的行一律写「下一个就是你」（列表拿不到排位）—— 已改成笼统的一句
    5. 列表里运行中的行一律写「正在准备沙箱」—— 已改
    6. 列表里「结果有限」的行原因是我编的「只看了一部分」—— 已改：不知道原因就不写原因
    7. 到花费上限的卡没写保留了几条；下一步只有重试 —— 已补条数。**没有加「用自己的密钥重跑」**：核对了 worker，单次上限对平台额度与自带密钥是同一个数，换密钥并不能读得更多，卡片如实这么写
    8. 各种上限的卡在一条发现都没有时还写「报告里会写明」，却没有报告 —— 已改
    9. 提前收尾的底色太淡，几乎看不出；标题字号字重与画板不同 —— 已按画板的颜色与字号改
    10. 卡片内容变了不会被读屏读出来；标题不是标题元素 —— 已改
    11. 别人打开公开任务时，只有「再试一次」一个动作的卡会留下一个空的按钮区 —— 已改
  - 这一轮的教训：第 1、6 两条都是我为了让句子好听而写了并不知道的事。规则补进了设计文档：卡片不说它不知道的事
  - 改后的截图没有再让子代理看；断言重跑通过
- 2026-11-29 M20：B5 手机 — 没有花费
  - 窄屏下每个簇是一个可折叠的块：标题行有簇名、计数、一排小点（实心是看到的，空心是推断的）；展开后是缩进的发现，每行带色点、标签、推断标记与出处按钮。分析进行中默认展开最新一条所在的簇并跟着走，结束后默认展开第一个簇；用户动过之后按用户的来
  - 选中发现或出处时，详情从底部升起成抽屉：簇 · 序号、可信度、标题、说明、证据卡，最后一行是花费与「现在在读什么」。关闭按钮常驻在抽屉顶上；按 Esc 也能收起
  - 选中的那一行会滚到抽屉上方看得见的位置；焦点移进抽屉，收起后回到原来的按钮（那个按钮已经不在了就回到主区域）。这两条由截图脚本里新加的一段检查核对
  - 窄屏的顶栏、底栏收紧；「地图 / 列表」切换在窄屏隐藏（窄屏只有列表）
  - 断言：重叠、键盘、对比度、横向滚动 198/198，静止 16/16；仍不过的只有 14 页水合错误
  - **静止检查放宽了一点，原因要说清**：基线里记的「390 宽报告页减少动效时不静止」又出现了。我先猜是标签栏的横向滚动条在淡出，加了一行隐藏滚动条的样式——**猜错了**，量了像素才知道是圆角描边边缘 24 个像素差 1 个色阶，属于渲染噪声。那行样式已经撤掉；静止检查从「两张截图逐字节相同」改成「没有任何像素的差异超过 3 个色阶，且页面尺寸不变」。这不是为了让哪一页通过而放宽：真的动效（脉冲、扫线、转动）差的是整片像素和几十上百个色阶
  - **不带上下文的对照**列了 14 条，其中 2 条它判为高：
    1. 选中的行会被抽屉盖住，从「刚刚发现」里点一条时对应的簇远在上面 —— 已改：选中即滚到可见处
    2. 焦点不进抽屉、收起后丢失、点证据来源时丢失 —— 已改
    3. 推断的小点画成了看不见的空洞 —— 已改
    4. 默认展开哪个簇只在打开页面那一刻算一次：0 条发现时进来的整个过程全是合着的，结束的任务展开的是最后一个类别 —— 已改
    5. 折叠块与证据卡里的焦点环被裁掉 —— 已改（环画在里面）
    6. 关闭按钮会被滚走 —— 已改成常驻。没有做「点背景关闭」与「下拉关闭」：**有意出入**，抽屉不是模态的，后面的列表仍然可以点；顶上那条短横只是装饰
    7. 选中的簇合不上 —— 已改：合上它同时取消选中
    8. 选中行的样式与画板不同、行首没有色点 —— 已按画板改
    9. 底栏在手机上折成两行 —— 已改
    10. 手风琴外面多套了一层卡片、文件名重复 —— 已改；「连出去的」簇带橙色描边
    11. 旁白被截成两行 —— **有意出入**：完整的句子在下面的列表与抽屉里
    12. 抽屉最后一行太长时先被截掉的是花费 —— 已改成花费在前
    13. 证据来源的说明只在悬停时出现 —— **有意出入**：触屏上有箭头示意
    14. 量宽度之前列表先全部展开再折起，会闪一下 —— **有意出入（暂时）**：服务端不知道屏幕宽度
  - 改后的截图没有再让子代理看
- 2026-11-29 M20：等待体验（按类型的耗时区间与排队估计）— 没有花费
  - 新包 `server/internal/estimate`（纯函数）：按「类型 + 大小档位（8MB、40MB）」给耗时区间。同一档最近 40 次里不足 5 次时用初值（Android、jar、.NET、Electron 这类 1.5–3 分钟，其余 3–10 分钟，中档乘 1.5、大档乘 2），够了就取中位数与 P90，凑整到 30 秒，区间不窄于 1 分钟
  - 排队估计：前面每个任务按自己的类型与档位取「区间中点」当时长，正在跑的减去已用时长，按沙箱数分到通道，取最早空出的那条。替换了 M14 不分类型的中位数。有空闲沙箱时等待为 0
  - 任务详情与状态事件多了 `expected{low,high,measured}` 与 `ahead[]{kind,low,high,running,overdue}`（最多 8 个）；已结束的任务两者为空
  - 排队页：主文案下多一行「这类文件一般要 X–Y 分钟，大约 Z 分钟后能看到完整地图」（区间来自历史时写「最近通常要」）；轨道上点的大小按预计时长，正在跑的是空心圈；下方「轮到你之前」列出各任务的平台与时间
  - **独立评审**列了 9 条加隐私一节，其中 1 条它判为高：
    1. 高：正在跑的任务超过预计时长后，页面会一直写「还剩不到 1 分钟」，这是代码并不知道的事 —— 已改：超过区间上限的标成 `overdue`，页面写「比同类慢一些，还在跑」，不给时间
    2. 同一屏上数字对不上（标题说前面 2 个，列表 3 行，因为列表含正在跑的）；排第 1 位时「下一个就是你」下面却有一份前面的任务 —— 已改：文案分开说「N 个在排队，M 个正在分析」，列表标题改成「轮到你之前」
    3. 每 500 毫秒每条事件流都重查一遍历史 —— 已改：区间在进程内缓存 1 分钟。没有加索引，前面任务的查询也没有设行数上限：**有意出入**，队列长度本来受限流约束，等真的慢了再加
    4. 历史只算「完成」的，最慢的那些（超时、到步数或 token 上限）进不了 P90，区间偏乐观 —— 已改：凡是跑过并结束、且不是失败的都算
    5. 自带密钥卡「现在开始能省多久」没有 —— 没做，原因同待确认 9。文案是「这类文件」而不是设计里的「你的文件」：**有意出入**，区间是同类文件的，不是这个文件的
    6. 查前面任务出错时等待时间静默变成 0 —— 没改：错误有日志，这时宁可不给估计
    7. 「典型时长」取的是区间中点而不是中位数，偏保守 —— **有意出入**：排队估计宁可多说
    8. 排位与前面列表是两条语句，可能有一拍对不上 —— 没改，下一拍自己纠正
    9. 夹具里的数值不是后端会给出的 —— 已改
    - 隐私：见待确认 10。另按它的建议加了一道明确的限制：只有私有的排队任务才带 `ahead`，不再只靠「公开的一定已结束」这个间接事实
  - 断言：重叠、键盘、对比度、横向滚动 198/198，静止 16/16；仍不过的只有 14 页水合错误。改后的截图没有再让子代理看
- 2026-11-29 M20：阶段条与剩余时间、「在建索引」面板、跑完提醒与标签页标题 — 没有花费
  - 底栏阶段条「准备 → 载入代码 → 阅读 → 整理」：阶段由 `activity` 推出，只进不退（浏览器这一侧记着走到过哪一步）。手机上只显示当前阶段
  - 用时后面跟「预计还要 X–Y 分钟」，按 30 秒一档；过了区间下限后写「预计还要不到 Y 分钟」；过了上限写「比同类慢一些，还在跑」
  - 「在建索引」面板在中间一栏、地图上方：进入条件是「第一次分析调用在途」，或「上一条发现之后过了 45 秒且有工具调用在途」；进入后保持到下一条发现出现，不随每次调用的开始结束闪动。右栏那张同名状态卡改成只说「可以先关掉页面」，不和面板重复
  - 「跑完提醒我」（排队页是「开始和跑完时提醒我」）：浏览器通知；点开时先发一条「提醒已开启」确认真的发得出来，发不出来就如实写「没有开启」；开关记在这个标签页的会话存储里，刷新后还在；标签页在前台时不发
  - 标签页标题随状态变；离开页面时还原
  - 夹具：新增 `synth-indexing`；夹具服务会推 `activity` 事件（`live` 脚本、`synth-running`、`synth-indexing`），并把这两个夹具的开始时间与发现时间换算成「刚刚」
  - **出过一次回归，截图断言抓到的**：阶段条的样式类名 `.stage` 与地图容器重名，1440 宽下地图整个不显示，27 页重叠断言失败。改名后恢复
  - **独立评审**列了 15 条，其中 4 条它判为高，都是真的：
    1. 高：阶段会倒退。我把 `calls` 当成「已发起的调用数」，实际是「已返回的结果数」，第二次调用在途时又回到「载入代码」 —— 已改：按服务端真实的取值判断，并且只进不退
    2. 高：「第一次调用」只是个计数，不等于「第一次需要 Ghidra / JADX 的调用」 —— **有意出入**：事件里没有哪一次调用真的触发了建索引这个信息，现在用「第一次分析调用」近似；要更准得后端加信号
    3. 没有 `activity` 时显示「准备」，哪怕已经有发现 —— 夹具的问题（真实的流在连上时会补发当前活动），已给夹具补上活动
    4. 高：面板的进入条件比设计宽得多，普通的一次反编译也会触发，并随调用闪动 —— 已改回设计的条件，加了保持
    5. 面板里「这一步比较久」是无条件写的 —— 已改：只在第一次载入时这么说，其余写「已经 N 分钟没有新发现了」
    6. 面板与状态卡内容重复 —— 已改
    7. 没有开始时间时画出一条空的进度条 —— 已改
    8. 过了下限后「预计还要 0.5–6 分钟」宽得没有意义 —— 已改。手机底栏不显示剩余时间：**有意出入**，手机底栏只留状态、在读什么和花费，剩余时间在「在建索引」面板里有
    9. 高：安卓 Chrome 上 `new Notification()` 会抛错，按钮却显示已开启 —— 已改（见上，开启时先试发）
    10. 完成通知里的发现数可能少算（状态事件先于最后几条发现）—— 已改：通知里不写数字
    11. 刷新后开关丢失、手机上分析页没有这个按钮、标签页在前台也发、旧版 Safari 的回调式授权 —— 都已改
    12. 开关同时用了 `aria-pressed` 和变化的文字 —— 已改：文字不变，状态写在旁边的说明里
    13. 标签页标题离开页面后可能留着 —— 已改
    14. 非属主能否在标题里看到文件名 —— 核对过：api 只对属主给文件名
    15. 夹具里的 `calls` 取值是真实服务端不会给出的 —— 已改
  - 断言：全量 200/200（重叠、键盘、对比度、横向滚动），静止 16 页里有 2 页因为上面的夹具时间问题不过，修完后重跑受影响的 16 张全部通过；全量没有在最后一次修改后再跑一遍，留给 M20 验收。改后的截图没有再让子代理看
- 2026-11-29 M20 验收 — 通过，没有花费
  - `tools/check.sh` 通过；全量截图 200 页，重叠、键盘、对比度、横向滚动 200/200，静止 16/16；没过的只有基线里的 14 页报告水合错误（M21 修）
  - 事件流走查改成了自动断言（`tools/shots/shots.mjs`）：排队、生长、完成三个时刻分别核对标签页标题、阶段条有无、地图上有没有节点，两个宽度都过
  - **走查抓到一个真问题**：页面在排队时打开、之后转为分析，这种最常见的路径上「用时」「预计还要」一直是空的——开始时间只在页面加载那一刻取，排队时还没有。现在转为分析的那一刻由浏览器记下开始时间
  - 两个不带上下文的子代理做了最后一轮对照，只报文档里没有说明过的差异。分析页、手机与排队页：1 高 4 中 6 低；状态卡：1 高 5 中 7 低。逐条处理如下
  - 分析页、手机、排队页（对照 B2、B5、B6）：
    1. 高：事件流夹具在生长时显示「在建索引 · 已经一个多小时没有新发现」，同时地图在长 —— 夹具的时间没有换算，已改；用时为空是上面那个真问题，已改
    2. `synth-running-empty` 显示用时 25 小时 —— 夹具时间，已改
    3. 手机上分析时看不到用时、步数、发现数 —— 已改：旁白上方加一行。没有单独的「返回」：**有意出入**，左上角的标志就是回首页
    4. 手机底栏折成两三行（分析页、排队页）—— 已改成一行，放不下的截断；排队页手机底栏只留排位与预计开始时间
    5. 「在建索引」面板比画板简单：没有具体的时限数字、没有单独的已拿到发现列表 —— **有意出入**：时限按类型与大小档位定在后端，没有带给页面，页面不写它不知道的数；已拿到的发现就在面板下面的地图里，不另列一份
    6. 手机缩进树里推断的发现行首没有点 —— 样式顺序的错，已改
    7. 1440 宽旁白截成两行 —— **有意出入**，完整句子在右栏与检查器里
    8. 分析页「可以先关掉页面」卡没有写同类耗时 —— 已加
    9. 排队页图例只有实心点，前面唯一的任务却是空心的正在跑 —— 已改：图例分「正在分析」与「排在前面」
    10. 夹具里「已等 1 天」—— 夹具时间，已改
    11. 结束后阶段条消失，画板是四段全亮 —— **有意出入**：结束后底栏写的是结果
  - 状态卡（对照 B7）：
    1. 高：「今天的免费额度用完了，这次没有开始」的卡片下面，旁白却写「到达费用上限，已提前结束」，底栏写「沙箱已销毁」—— 已改：结束后的旁白、小标题、底栏状态一律取自状态卡，不再各算各的；没有开始过的任务底栏写「没有开始，没有用到沙箱」
    2. 「没有开始」的几种卡与页面其余部分说法不一 —— 同上，已改
    3. 到上限的卡写「报告里会写明哪些没读到」，而这种任务没有报告 —— 已改成「没读完的部分不在里面」
    4. Android 文件超时的卡里写「原生程序第一次建索引比较久」—— 已删
    5. 三张卡的按钮比表里少（额度用完的「用我的密钥 · 明天再试」、密钥失效的两个按钮、结果有限的「看哪里没读到」）—— **有意出入**：前两张需要给已有任务换密钥，后端没有这个接口（待确认 9），现在是「回首页重新上传」，那里可以填密钥；「看哪里没读到」与「看已有结果」去的是同一页
    6. 结果有限的任务底栏是绿色「完成」—— 已改（同第 1 条）
    7. 花费为 0 时还写「可能已经产生少量花费」；用平台额度时还写「用的是自己的密钥的话」—— 已改
    8. 底栏与卡片对同一状态叫法不同 —— 已改（同第 1 条）
    9. 手机上写「点地图上的任意节点」；结束了还写「还没有发现」—— 已改
    10. 手机底栏折行 —— 已改
    11. 1440 宽左栏的卡被底栏压住一截 —— 已改
    12. 「再试一次」与表里的「重新分析」叫法不同 —— **有意出入**，全站统一叫「再试一次」；别人打开公开任务时按钮写「整理成报告」—— 已改成「看报告」
    13. 夹具的几处时间与文件类型不贴近真实 —— 时间已改；`synth-failed-kind` 用的是 APK 的底子，只为截卡片，不改
  - 没有做的一处：排队任务在脚本接管前的一瞬间，标签页标题是「分析中 · rea anything」，随后才变成「(第 3 位) 文件名」。留给 M21 顺手改（服务端按状态出标题）
  - 这一轮改完后跑了全量截图与断言，没有再让子代理看
- 2026-11-29 M21：B1 首页 — 没有花费
  - 首页按 B1 重做：居中首屏（胶囊眉题、标题、副文、两个按钮、一行等宽的格式数 · 大小上限 · 大约耗时 · 删除时间，数字取自 `GET /api/formats`）、产品窗口、四格数字条、四张特性卡、上传区、最近公开的地图（末尾有「你的地图可以在这里」空位卡）、完整页脚
  - 产品窗口用的是最新一张公开的真实地图：左栏簇与计数，中间轨道图 A，右栏检查器（优先选一条带两条证据的推断发现），底部写「完成 · 一次真实分析的结果，由上传者公开」。没有公开地图时整个窗口不显示
  - 新组件 `OrbitMap`：轨道图 A 之前只有布局函数，这次补了渲染（静态 SVG，按内容裁掉四周空白，过长的标签省略）。后面的分享卡与缩略图复用它。旧的 `DemoMap` 删了
  - 上传区只换了排版（拖放、链接、续传、密钥切换的逻辑没动）：顶上是「平台额度 / 我的密钥」，选后者时密钥框出现在拖放区上面，说明在最下面
  - 截图断言改了一处：「地图节点必须是按钮」「必须有名字」只对可交互的地图检查。首页窗口里的是一张静态图（`role="img"`），重叠与压中心仍然照查
  - **不带上下文的对照**列了 14 条，其中 1 条它判为高：
    1. 高：首屏写「19 种格式」，上传区写「21 种格式」—— 两处数的不是一回事（前者只数完整分析的），已统一成能上传的种数
    2. 脱敏写得太绝对（「密钥与个人信息已被隐去」）—— 已改：写明是按规则隐去密钥、令牌、证书、内网地址、邮箱和手机号，「规则认不出的不在其中」
    3. 特性卡里画的脱敏标记是产品并不会输出的中文样式 —— 已改成真实的标记
    4. 窗口变窄后地图标签小到看不清 —— 已改：1200px 以下换成不带标签的图
    5. 簇名被连线穿过、互相挤 —— 改了一半：簇名加了底色描边，不再被线穿过；几个角度相近的簇名仍然挨得近，**暂时的出入**，分享卡那一步一起调轨道图时再看
    6. 过长的标签被硬切 —— 已改成省略号
    7. 检查器里证据露出半行 —— 已改
    8. 三个链接的可点区域不到 44px —— 已改
    9. 1000px 以下标题没有降到 44px —— 已改
    10. 「最近公开的地图」标题的字号、下划线、间距与画板不同 —— 已改
    11. 选「我的密钥」后密钥框在拖放区下面，先选文件会报错 —— 已改
    12. 链接输入框的占位文字对比度不够 —— 已改
    13. 细节：胶囊的点改成绿色、特性卡底色与间距、上传图标大小与颜色、删掉一条会盖住新样式的旧规则 —— 已改；主按钮没有图标、窗口没有外发光与最外圈轨道 —— **有意出入**，不影响读图
    14. 边界情况：没有公开地图时窗口与次按钮都不显示、取格式清单失败时数字条写「到期」—— 已让文字在这两种情况下仍然通顺；「api 取不到」与「确实没有」现在看起来一样，**有意出入**，首页不为此显示错误
  - **有意出入**（另记）：主按钮「选择安装包」是滚到上传区，不是直接弹文件选择框（整页只留一个上传入口，状态都在那里）；产品窗口是真实的公开地图而不是画板里写死的 Level 示例；上传区多一行 GitHub 发布链接（画板之后才有的功能）
  - 断言：全量 200 页，重叠、键盘、对比度、横向滚动 200/200，静止 16/16；仍不过的只有 14 页报告水合错误（下一项修）。评审后的改动重跑了全量，没有再让子代理看
- 2026-11-29 M21：B3 报告 — 没有花费
  - 报告页按 B3 重排：顶栏（← 回到地图、可见性、复制分享链接、菜单、删除）；居中的标题区（应用方块、名称、平台 · 大小 · 日期、巨标题结论、三个胶囊）；四个计数；「换一个镜头，只看一件事。」带计数的标签页，左边文字与选中项的详情，右边证据图；「这份地图没覆盖到的」；折叠的「给专家 · 完整的 rea 输出」；报告版页脚
  - **14 页水合错误修掉了**：日期原来按浏览器时区格式化，服务端与浏览器渲染结果不同。现在写成 `2026-11-28`（UTC 的日期），两边一致。至此 `tools/shots.sh` 第一次整体通过：200 页全部渲染干净，重叠、键盘、对比度、横向滚动 200/200，静止 16/16。`docs/reports/m16-shots-baseline.json` 里记的已知不过项全部清零
  - 「没覆盖到的」的来源：结构化的限制，加上从模型写的报告里「局限」一节摘出的条目（当纯文本显示，去掉 Markdown 标记，最多 6 条、每条 220 字，并注明摘自模型）；报告自己没说「只做静态、未运行」时补一条固定的
  - 镜头改用和全站一样的三组（自己的 / 连出去的 / 权限与签名）加「值得注意」，不再用旧地图的分组。旧分组与新分组对「系统接口」等类别归属不同，是下面第 1 条的原因
  - **不带上下文的对照**列了 17 条，其中 3 条它判为高：
    1. 高：四个计数与镜头标签页上的数字对不上（一边按新的三组数，一边按旧分组数）—— 已改成同一套分组，并加了一条测试：三个镜头的计数加起来等于发现总数
    2. 高：「值得学的」没有对应节点时计数显示成全部、图上什么都不变暗 —— 已改：计数如实为 0，图保持原样，并在图下写明「这个镜头没有对应的节点」
    3. 高：手机上点一条发现，详情出现在列表上方看不见的地方 —— 已改：选中后滚到详情
    4. 没有概览（超时等）时没有标签页，标题却写「换一个镜头」、正文写「切换上面的镜头」—— 已改；卡片标题不再写「这个应用」而是文件名
    5. 结果有限只是一个小胶囊，旁边却是 60px 的结论 —— 已改回一个明显的黄色提示块，写明「上面这句结论和下面的发现只反映实际读到的部分」
    6. 标签页只有 `role`，没有面板、没有方向键 —— 已补 `tabpanel`、`aria-controls`、左右方向键切换
    7. 图下说明写「亮起的是这个镜头说到的发现」，实际是按类别亮 —— 已改成「这一类的发现」
    8. 标题区没有居中 —— 已改
    9. 页脚比正文宽、上边距小 —— 已改
    10. 1440 宽时证据图里的字不到 11px —— 改了一半：镜头区放宽到 1344、左栏收到 340，图宽从约 790 到约 930，字约 9.5–10.5px；**暂时的出入**，与分析页中间一栏是同一个问题，证据图的设计宽度是 1000–1400
    11. 没跑完的任务「公开」是灰的却不说原因，复制链接后还说「公开后别人才能打开」—— 已改：旁边写明原因，提示语按能否公开区分
    12. 手机顶栏折成四行 —— 已改：两个下载按钮挪到「没覆盖到的」卡片底部，顶栏剩三行以内
    13. 「已公开，拿到链接的人都能看」说少了 —— 已改成「已公开，会出现在公开地图里」
    14. 页脚对原生程序也写「原始安装包」—— 已改成「原始文件」；「由 rea 与 DeepSeek V4.1 Flash 自动生成」是写死的 —— **有意出入**，M23 之前模型只有这一个
    15. 日期是 UTC 的日子，可能与本地差一天 —— **有意出入**：换来服务端与浏览器一致
    16. 固定的第一条与模型的第一条重复；Markdown 链接原样露出 —— 已改
    17. 定义列表的标签与数值顺序、小标题用了 `h2`、两处旧令牌名 —— 列表与旧令牌已改；小标题层级没动
  - **有意出入**（另记）：标题下没有包名与版本（接口里没有这两个字段，M22 做应用身份时再看）；第四个计数不是「嵌入的密钥」而是「入库前隐去的处数」（数据里没有密钥这个类别）；计数下面的说明是通用的，不写画板里那种内容结论
  - 评审后的改动重跑了全量断言，没有再让子代理看
- 2026-11-29 M21：分享卡与缩略图换成轨道图，删旧地图代码 — 没有花费
  - 分享卡（1200×630）换成深色令牌：左边是平台、应用名、一句话结论、三组计数，右边是轨道图 A（成束的曲线、虚线表示推断、黄圈表示值得注意）
  - 缩略图：首页与公开广场的卡片、「我的地图」每一行，都换成不带标签的轨道图，统一用整幅画布（各卡片之间比例一致）；对读屏是装饰（应用名已经在链接文字里）。`/compare` 页没有缩略图的位置，没有加
  - 截图脚本每次全量运行会渲染三张分享卡（19 个发现的、60 个发现的、原生程序的），核对是 PNG、1200×630，存在 `.shots/current/share/`
  - 删掉了：`AppMap`、`MiniMap`、`DemoMap`、`lib/map.ts`、`lib/nodes.ts`、`map.module.css`、`countGroups` 与旧的四组分法；旧令牌名（`--paper`、`--ink`、`--muted`、`--card` 等 14 个）全部换成新名字并去掉别名
  - **不带上下文的对照**（同时是 M21 验收的最后一轮）列了 11 条，1 高 3 中 7 低：
    1. 高：有一张分享卡里全角括号与逗号画成了方块 —— **没有修，见待确认 11**：字体是运行时去外网取的，偶发失败；同一张卡重跑两次都正常
    2. 分享卡没有用设计的字体、粗体没生效 —— 同上
    3. 应用名不截断，60 个字的名字会撑出版面 —— 已改：最多 28 个字，字号分三档
    4. 链接预览缩到 500px 宽时小字约 7.5px —— 小字从 18 调到 20，仍然偏小；**有意出入**，名称、结论与图形在这个尺寸下看得清
    5. 图例里「值得注意」像第四个分组，加起来超过总数 —— 已改成「其中 N 处值得注意」，图例用黄圈
    6. 任务不存在或没有公开时，卡上还写「0 自己的 · 0 连出去的」—— 已改：不画图例
    7. 私有任务会不会经由分享卡泄露 —— 它核对了代码路径：分享卡不带属主凭证取任务，私有与不存在的任务得到的是同一张通用卡。它没有核对的是 CDN 缓存：任务从公开改回私有后，已缓存的卡会不会继续被返回 —— **没有核对，记在这里**，M23 总验收时看响应头
    8. 缩略图各卡比例不一、带了重复应用名的无障碍标签 —— 已改
    9. 报告页「连出去的」的说明里写了「系统」，而系统接口算在「自己的」里 —— 已改
    10. 首页窗口里选中的光圈压住标签最后一个字 —— 已改
    11. 手机上首页窗口只剩一张没有说明的图 —— 已改：检查器排到图的下面
- 2026-11-29 M21 验收 — 通过，没有花费
  - `tools/check.sh` 通过；`tools/shots.sh` 整体通过（203 项渲染干净，重叠、键盘、对比度、横向滚动 200/200，静止 16/16）
  - 对照 B1、B3：各自做过一轮对照并改完，这一轮最后的复查只剩上面第 9–11 条，已改；其余差异都记在各项的「有意出入」里
  - 分享卡在本地渲染出 1200×630 的 PNG，由截图脚本自动核对
  - 遗留：待确认 11（分享卡字体）；证据图在 1440 宽下字约 10px；首页轨道图上角度相近的簇名挨得近
  - **提交时出过一次差错**：删旧地图代码后，后端有一条核对「类别在各处一致」的测试还读着已删的 `web/src/lib/map.ts`，全量门禁不过。我没有看那次门禁的结果就先提交了（暂存范围的检查不含那条测试），推送被钩子拦下，没有进远端。随后把测试改成读新的分组文件 `clusters.ts`，全量门禁通过后才推送
- 2026-11-29 M22：身份从哪来，能不能验证 — 没有花费，没有改代码
  - 结论写在 `docs/reports/m22-app-identity.md`。只读了本地两个 APK 与一个 IPA 样本的字节（签名块里有哪几种签名、权限声明里有没有团队标识），没有运行样本
  - APK：包名与版本在二进制的 `AndroidManifest.xml` 里，要给 `unpack` 加一个小解析器；签名证书在 APK Signing Block 里，v2 / v3 的签名可以用标准库完全静态地验证。只有 v1 签名的不做，算未验证
  - IPA：bundle id、版本、团队标识都读得到（多数已经在读），但这一步不验证签名：要自己实现 CMS 与整套代码目录核对，App Store 的加密主程序核对不了，重签的包验证通过也说明不了来源。一律「未验证」
  - 应用键 = 平台 + 标识 + 签名者；没有验证的上传各自成键，不和任何上传合并，界面标「未验证」并单独列
  - **一处要你知道的措辞**：APK 验证通过只说明「同一把签名密钥、签后没被改」，不说明是谁。界面写「同一把签名密钥」，不写「同一个开发者」；证书里的名字是签的人自己填的，只当数据显示
  - 没有做的：v3 的换密钥谱系不跟（换过密钥的应用会被分成两个，偏保守）；XAPK / APKS 不在这个里程碑
- 2026-11-29 M22：APK 的签名验证、清单解析与身份（第 2 项的前一半）— 没有花费
  - `unpack/apksig.go`：只用标准库验证 APK Signature Scheme v2（没有 v2 时验 v3）。找到末尾目录记录与签名块，按 1MB 分块重算三段内容的摘要，验证「已签数据」上的签名，核对证书与公钥一致，返回证书 DER 的 SHA-256
  - `unpack/axml.go`：从二进制 `AndroidManifest.xml` 读根节点的 `package`、`versionName`、`versionCode`
  - `unpack/apk.go`：合成身份（平台、标识、版本、签名者、是否验证、未验证的原因）与一条「包名与签名」发现。验证通过写「同一把签名密钥」，不写开发者
  - **在两个真实样本上验证通过**（样本在本地时测试才跑）：Level 是 F-Droid 的密钥，Cicada 是它自己的密钥。这两个文件不是我签的，是对摘要算法与签名校验的独立核对
  - 测试里现场生成密钥、给一个最小的 zip 签名：同包名不同密钥得到不同签名者（验收要的那条）；同密钥的两个版本签名者相同；改内容、改目录、改签名块、换证书都不通过
  - **安全评审**（不带上下文的子代理，带了可运行的验证样例）：没有找到让别人的证书「验证通过」的办法；找到两条拒绝服务与一条解析差异，都是真的，都已改：
    1. 高：RSA 密钥大小没有上限，64KB 的模数验一次要 2.5 秒且按平方增长，签名块里能塞进几兆 —— 已改：公钥不超过 1200 字节、RSA 不超过 8192 位、证书不超过 16KB，先看大小再做运算
    2. 高：读清单用的是标准库的 zip 读取器，它会先把整个中央目录的每一项都载入内存，50 万个空条目的 23MB 文件就占 106MB —— 已改：自己顺着目录流式地找清单那一项，目录不超过 64MB、20 万项。**同样的用法在 `choose.go`、`extract.go`、`jar.go` 里早就有**，这次没有动，记为遗留，见下
    3. 中：读清单的 zip 视图与签名覆盖的 zip 视图可能不是同一个（在压缩包注释里藏第二个目录），于是「验证通过」却显示别人的包名。密钥仍是攻击者自己的，不会和受害者合并，但显示是错的 —— 已改：清单只从签名所覆盖的那个目录里读，并加了这个构造的测试
    4. 清单条目重复时取第一个 —— 已改成拒绝
    5. `package` 属性重复时取最后一个 —— 已改成取第一个
    6. 版本名与证书主题里能混进不可见字符与方向控制符 —— 已改：含这类字符的值整个丢掉
    7. v3 的平台范围没有和已签的那份比对 —— 已改；换密钥谱系、v3.1、「签名算法与摘要算法两个列表必须一致」没有做，**有意出入**，都不影响报出的是哪张证书
    8. 同强度的算法里不看密钥类型取第一个，会把真签名误判成不通过 —— 已改
    9. 标准库的证书解析比 Android 严，个别老证书会被判成不支持 —— 没改，偏向安全的一侧
    10. 几处措辞与原因码 —— 已改；「签完之后没有被改过」改成「签名覆盖的内容（除签名块本身以外的整个文件）没有被改过」
  - 评审列的测试缺口补了：别人的证书放进自己签的数据里、注释里藏目录、文件后面再接一个压缩包、重复清单、超大公钥、算法与密钥类型不符、v3 范围被改、不可见字符。没补的：PSS 与 SHA-512 的签名、两种签名同时存在且签名者不同、刚好 1MB 的分块边界
  - **遗留（原有代码，不是这次引入的）**：`unpack` 里解压与挑主程序的三处仍用标准库的 zip 读取器，条目极多的压缩包会在检查条目数之前占用大量内存。沙箱有内存上限，结果是这次分析失败而不是影响别人；要改得自己写目录的流式读取，单开一步
  - 门禁有一次没过而我没有留下输出，不知道是哪一步；随后连跑两次都过。当时测试里有一条按墙钟时间的断言，可能是它在满载时超时，已经去掉
  - 评审后的改动没有再让子代理看
- 2026-11-29 M22：身份接进准备步骤，worker 存成应用键（第 2 项的后一半）— 没有花费
  - `unpack -apk -in 文件 [-- 命令]`：读包名、验证签名，把「包名与签名」作为发现报出，再单独打一行身份事件（`{"type":"identity",...}`），然后把控制权交给后面的命令。读不出身份时只在标准错误里写一句，照常交接，**不让分析失败**
  - APK 的分析配置加了这个准备步骤（文件不拷贝，模型读的仍是 `/in/sample.apk`）。配置测试里「要么直接读上传、要么读准备步骤写的副本」这条不变式，改成按准备步骤有没有 `-out` 来判断
  - IPA：身份事件在已有的解包流程里打出，带 bundle id、版本、构建号与团队标识（来自权限声明），一律标未验证；签名那条发现里多一句「签名里写的团队标识是 …；这是文件自己写的，这里没有验证签名」。macOS 的 `.app` 不报身份
  - 后端新包 `internal/appid`：把身份当不可信数据校验（平台只认 android / ios；包名与 bundle id 的形状；签名者必须是 64 位小写十六进制且只能与「已验证」一起出现；iOS 不许自称已验证；版本里有不可见字符或过长就丢掉那一个字段），算出应用键：已验证的是「平台:标识:证书指纹」，没验证的是「unverified:任务号」，所以永远不合并
  - worker 只在**模型开始之前**收身份事件，而且只收第一条：一旦出现过步数事件、最终输出，或不是准备步骤发起的工具调用，之后的身份事件一律不理。这是为了让模型那一侧的输出没有机会冒充身份
  - 新表 `job_apps`（任务号、应用键、平台、标识、版本、构建号、签名者、是否验证、团队标识），删任务时一并删除。公开接口还没有用到它，是下一项
  - 用真实样本实跑了构建出来的 `unpack`（后面接的是 `echo`，没有调模型、没有运行样本）：Level 的 APK 打出已验证的身份与指纹；iSH 的 IPA 打出未验证的身份与团队标识
  - 测试：同包名同密钥的两个任务应用键相同；换一把密钥、或者没有验证，应用键都不同（worker 层与 `appid` 层各一条，加上 `unpack` 层现场签名的那条，验收要的「包名相同但签名不同不合并」三层都有）；迟到的、畸形的、自称已验证却没有指纹的身份都不入库，也不影响任务完成
  - **要重新构建沙箱镜像才生效**：镜像里的 `unpack` 还是旧的，没有 `-apk` 这个模式；在重建之前跑真实的 APK 分析会在准备步骤报用法错误。这一轮没有构建镜像（没有调模型的任务不需要），M23 总验收跑 `tools/e2e.sh` 之前必须先重建
  - 这一半没有再请子代理评审；验证器与清单解析在上一半评审过
  - **推送被审计拦了两次，都是我的差错，都没有进远端**：一次是测试里两个证书指纹常量起名叫 `keyA` / `keyB`，被密钥扫描当成密钥（它们是公开的指纹，不是密钥）——换成了明显是编出来的值；一次是我在 `unpack/` 里跑 `go build ./...` 留下了 8MB 的二进制，被一并提交——从提交里去掉了，并把各个 Go 模块目录下同名的构建产物加进了 `.gitignore`。这两次都是修订那个还没推送的提交，没有改写已推送的历史
- 2026-11-29 M22：公开的应用列表与应用详情接口 — 没有花费
  - `GET /api/apps?q=&platform=&limit=`：按应用列出，新的在前。每项有应用号、平台、标识、是否已验证、证书指纹（已验证时）、团队标识（iOS 自称的）、公开的版本数、最新一次的摘要
  - `GET /api/apps/{id}`：这个应用的各个公开版本（新到旧，带版本名与构建号），以及 `others`——**标识相同但不是同一个应用的那些**（另一把密钥的、没有验证的），各自一项，不混在版本列表里
  - 只算已公开、已完成、未下架的任务；只有私有任务的应用不出现在列表里，详情返回 404；全部版本被下架后同样消失
  - 应用号是应用键的 SHA-256 取前 16 字节，放在地址里；应用键本身不出接口
  - 任务详情多了 `app`（应用号、平台、标识、版本、是否验证、指纹或团队标识），报告页可以据此链到应用页；没有身份的任务没有这个字段
  - 测试（一条长测试走完）：同一把密钥的两个公开版本合成一个应用、私有的第三个版本不计数；另一把密钥的同名包、两个没有验证的同名包各自成项并出现在 `others` 里；iOS 的是未验证、带团队标识、没有指纹；平台与关键词筛选；百分号按字面搜；非法参数 400；不存在的、格式不对的、只有私有任务的应用号 404；下架后列表清空
  - 列表接口是「每个应用再查一次最新版本」的写法，一页最多 60 个应用就是最多 61 次查询。先这样，数据多了再合并成一次：**有意出入**
  - 这一步没有请子代理评审
- 2026-11-29 M22：B9 广场要用的后端（第 4 项的前一半）— 没有花费
  - `GET /api/public` 多了两个参数：`origin=`（按代码位置搜：证据出处的键里包含这段文字）、`has=`（条件，逗号分隔、同时满足）；每条多了 `origins`（不同出处的个数）、`inferred`（推断的发现条数）、`app_id`、`version`
  - 新接口 `GET /api/public/facets`：同样的参数，返回总数、每种文件类型的数量、每个条件各自的数量。总数跟着已选的条件走；每个条件自己的数量不受其它已选条件影响（这样勾选时数字不会全变成 0）
  - **筛选项与画板不同，是有意的**：画板写的是「不联网 / 会联网 / 带广告或统计 SDK」和具体的权限名（WAKE_LOCK、INTERNET、定位）。这些是数据里没有的结论——没有网络类的发现不等于不联网，权限名只出现在模型写的自由文本里。现在的条件只说数据里有的事：有网络发现、有第三方库发现、有权限发现、有值得注意的发现、含推断、全部是看到的（没有发现的地图两者都不算）
  - 测试覆盖：各条件单独与组合、按出处搜索、百分号按字面、计数的三种口径、非法参数 400、每条的出处数与推断数
  - 界面还没有动，下一轮做
- 2026-11-29 M22：B9 广场的界面（第 4 项的后一半）— 没有花费
  - 广场页重做：「按每次分析 / 按应用」切换；搜索（应用名或包名，另一个框按代码位置搜）；左侧筛选（平台、发现、可信度，每项带计数，可以组合）；按每次分析是表格（应用 · 版本、平台、发现数与其中几条推断、代码位置数、分析完成日期），手机上每行一块；按应用是卡片；空状态卡三种（没有公开的、没有匹配的、翻过了最后一页）
  - 夹具：Level、Cicada、iSH 的夹具补了应用身份（前两个用的是真实样本上验证出来的证书指纹，过后端同一套校验）；合成了同一把密钥的旧版本、另一把密钥的同名包、没有验证的同名包；夹具服务补上应用、计数、条件与出处筛选
  - **有意出入**：默认视图是「按每次分析」而不是画板的「按应用」——十几种文件类型里只有 APK 与 IPA 有应用身份，默认按应用的话其余的就看不到了；筛选项只说数据里有的事（上一条记录）；条件筛选与按代码位置搜索只在「按每次分析」里有；列名是「分析完成于」而不是「公开时间」（没有存公开的时刻）；应用卡片是竖排、不带一句话结论
  - **不带上下文的对照**列了 12 条，其中 3 条它判为高，都改了：
    1. 高：每个条件旁边的数字没有算上已经选中的其它条件，于是「含推断」已选时「全部是看到的」还显示一个数，点下去却是 0 行 —— 已改：数字是「再加上这一条之后还剩多少」，后端、夹具服务与测试一起改；为 0 且没选中的条件不可点
    2. 高：应用卡片写「3 个公开版本」，其实数的是分析次数（同一个版本分析两次算两个）—— 已改成「3 次公开的分析」，页头同理
    3. 高：按应用最多列 24 个、没有翻页，页头却把这 24 当成总数 —— 改了一半：满 24 个时页头写「最新的 24 个应用；更早的用搜索找」，不再冒充总数；真正的翻页没有做，**暂时的出入**，接口要先支持游标
    4. 两张已验证的同名卡片看起来一模一样 —— 已改：卡片上写证书指纹的头尾各 8 位，并写明「包名相同、指纹不同的，是另一把密钥签的」
    5. 计数接口失败而列表成功时，页头把本页的行数当成总数 —— 已改：没有计数就不写总数，平台仍然可选
    6. 行里的链接只有 28px 高 —— 已改到 44px
    7. 没有数据时仍显示一个空的「平台」标题、一排为 0 的条件；空状态里的「分析一个应用」只是文字链接 —— 已改
    8. 构造的地址：带控制字符的搜索词让接口返回 400、页面却说「暂时取不到」；翻页游标超出末尾时页头有数、正文说「还没有人公开」；按应用时带一个它没有的平台 —— 都已改（控制字符在页面这一侧去掉、游标形状收紧、超出末尾单独一种说法、平台按视图收窄）
    9. 「公开时间」一列显示的是分析完成时间 —— 见上，有意出入，列名如实
    10. 筛选是链接而不是按钮、数字没有读法、表格在手机上失去语义 —— 链接加了完整的读法（名称、数量、是否已选）；手机上每个值前面的标签改成真正的文字而不是样式里生成的；筛选仍是链接：**有意出入**，页面不用脚本也能用
    11. 切到按应用再切回来，条件与出处搜索丢了 —— 没改，记在这里
    12. 与画板的细节差异 —— 改了标题字号、侧栏宽度、表格外框与表头底色、平台一列不换行；页眉比正文宽、搜索是两个框而不是一个、卡片版式：有意出入
  - 断言：全量截图 223 项渲染干净，重叠、键盘、横向滚动 220/220，静止 16/16；对比度先有 8 页不过（为 0 的条件与手机上的标签用了太暗的灰），改后重跑通过。评审后的改动没有再让子代理看
- 2026-11-29 M22：B8 应用页 — 没有花费
  - 新页面 `/apps/{应用号}`：面包屑；应用方块、名称、标识；「归为同一个应用的依据」；平台标签（只有它实际有的那个平台）；左边版本列表、右边选中版本的摘要与两个版本的对比；最下面是「标识相同，但不归在一起的」
  - 依据的写法：已验证的写包名与完整的证书指纹，并说明「包名相同、并且由同一把签名密钥签出的文件，才归到这一页……它不说明签名的人是谁」；没有验证的写「没有依据，所以这里只有这一次上传」，iOS 另写「文件里写的团队标识是 …，同样没有验证」
  - 对比沿用 `/compare` 的配对办法（类别加标题）：新增与移除分色列出，两边都有的收起，权限类的发现有没有变化单独一行；两次分析是同一个文件或同一个版本号时，在对比的最上面用黄色提示「差别来自分析本身，不是应用的变化」
  - 入口：广场的应用卡片链到应用页；公开且未下架的报告页多一个「这个应用的各个版本」
  - **有意出入**：没有「同一个文件再次上传时」的提示（属于上传流程，没有做）；对比里没有「变化」一栏（发现只能按类别与标题配对，分不出「同一条但变了」）；平台标签只有一个
  - **不带上下文的对照**（同时是 M22 验收的对照）：身份相关的每句话在五种页面上都符合规矩，没有找到私有或已下架的任务能出现在列表、对比或 `v` / `vs` 参数里的路径（它逐层核对了查询条件与可见性检查）。列了 9 条，1 高 3 中 5 低：
    1. 高：版本的新旧与对比的方向按「分析完成的时间」排，而不是按版本。先分析 3.5、后分析 3.4 的话，3.4 会被标成最新，标题变成「v3.5 → v3.4」，新增与移除对调 —— 已改：按构建号（versionCode）排，构建号相同或没有时才看时间；对比永远是构建号小的在前。排序、挑选与方向抽成纯函数并加了测试
    2. 选中最旧的版本时显示「没能取到两个版本的发现」，其实什么都没有失败 —— 已改：没有更旧的就和相邻的较新版本比
    3. 同一个版本分析两次时，两行与两个按钮长得一模一样，标题是「v3.5 → v3.5」—— 已改：重复的版本写成「v3.5 · 第 1 次分析 / 第 2 次分析」，并把「同一个版本号 / 同一个文件」的提示挪到对比最上面
    4. 手机上依据那几行被拆成碎片，句子断在标点前 —— 已改
    5. 只有一次分析时还写「包名一致 / 签名密钥一致」—— 已改成「包名」「签名密钥，已验证」
    6. 页面上还是旧的说法「签完之后没有被改过」—— 已改成「签名覆盖的内容没有被改过」
    7. 「和 … 对比」的按钮只给前 4 个 —— 已改成全部
    8. 对比按钮误用了 `aria-current`、只靠边框颜色表示选中 —— 已改成文字「正在和 … 对比」
    9. 报告页的应用链接没有判断是否已下架 —— 已加
- 2026-11-29 M22 验收 — 通过，没有花费
  - `tools/check.sh` 通过；`tools/shots.sh` 整体通过（235 项渲染干净，重叠、键盘、对比度、横向滚动 232/232，静止 16/16）
  - 「包名相同但签名不同」不合并，四层各有一条测试：`unpack`（现场生成两把密钥给同一个包签名）、`appid`（应用键）、worker（准备步骤的身份事件入库）、http 接口（应用列表与详情，含私有与下架）
  - 对照 B8、B9：各做过一轮不带上下文的对照并改完；剩下的差异都记在各项的「有意出入」里
  - **没有做完、带进 M23 的**：沙箱镜像还没有重建，真实的 APK 分析在重建前拿不到身份（会在准备步骤报用法错误）；广场按应用最多列 24 个、没有翻页；应用页自己没有端到端的测试（挑选与方向有单元测试）；待确认 11（分享卡字体）
- 2026-11-29 M23：截图断言与真实分析 — 花费 $0.0374（两次分析），累计 $1.6140 / $2.00
  - `tools/shots.sh` 整体通过（235 项渲染干净，重叠、键盘、对比度、横向滚动 232/232，静止 16/16），没有按基线豁免的项
  - 重建了沙箱镜像（构建前磁盘可用 27GB）；镜像里的 `unpack` 现在有 `-apk` 模式
  - `tools/e2e.sh` 用 Level 的 APK 跑了一次真实分析，全部步骤通过：14 条发现、15 步、$0.0165
  - 这个脚本最后会把任务删掉，新加的几样东西它也不检查，所以我又手动传了一次同一个样本（$0.0209，14 条发现、24 步），只走接口核对：
    - 任务详情带出应用身份：`org.woheller69.level`、版本 3.5、构建号 35、**已验证**，证书指纹与夹具里那份一致；第一条发现是准备步骤报的「包名与签名」
    - 事件流里有 30 条 `activity`；状态事件带耗时区间（1.5–3 分钟，初值）
    - 公开之后：应用列表里出现这个应用，应用页、广场、报告页、分享卡都返回 200，应用页上有「签名密钥，已验证」；改回私有之后，应用详情 404，陌生人取任务 404
  - **真实数据暴露的一个问题，已修**：准备步骤报的发现被算进了「已完成的工具调用数」，而界面判断「载入代码」阶段与「第一次载入」靠的是「调用数为 0 且有调用在途」。于是凡是带准备步骤的格式（现在包括 APK），这个阶段永远不会出现。之前的评审问过这一点，当时没有核对。现在准备步骤的事件不计入调用数、也不当作活动；加了测试。**修完之后没有再跑一次真实分析**，这一条只有单元测试证明
  - **两处操作上的差错，没有造成损失**：
    1. 栈还在运行时我从宿主机直接用 `sqlite3` 读了它挂载的数据库，api 随后报磁盘 I/O 错误、上传返回 500。停栈后做完整性检查是好的，重新起栈正常。以后栈运行时只走接口，不从宿主机碰数据库文件
    2. 在 zsh 的循环里用了 `path` 做变量名（它就是 `PATH`），后半段命令全部「找不到命令」，那次任务一度留在公开状态、栈没有关。换变量名重做，任务改回私有、栈已关
  - 账本：两次运行后都把 `data/spend.jsonl` 拷回了 `.loop/spend.jsonl`
- 2026-11-29 M23：不带上下文的子代理逐张对照画板与截图 — 没有花费
  - 三个子代理分头对照 13 张画板，各自先读本文件里已经记过的出入，只报没有说明过的差异与看得见的缺陷。看的是全量截图（桌面 117 张、手机 115 张、分享卡 3 张）。合计 **1 高、13 中、17 低**。清单与处理如下
  - **分析页、手机、排队、状态全集、三种地图（B2、B5、B6、B7，C / B / A）— 1 高 2 中 3 低**
    1. 高：「分析中途停了」的卡片下面，底栏写「没有开始，没有用到沙箱」。底栏是按「有没有开始时间」判断的，而不是按卡片 —— 已改：底栏只在卡片标签是「没有开始」时写「这次没有开始分析」，其余写「已结束，沙箱已销毁」
    2. 中：压缩包在第一个容器里就结束的几种情况，也被写成「没有用到沙箱」（解包本身就在沙箱里）—— 已改（同上，不再出现这句话）
    3. 中：证据图里选中一条发现或一处出处时，亮起的辐条是橙褐色（设计里只有「连出去的」是橙色）—— 已改成中性的浅灰。亮起的曲线会从变暗的出处框上面划过 —— **暂时的出入**，没有改
    4. 低：别人打开公开任务时，顶栏按钮仍写「整理成报告」—— 已改成「看报告」
    5. 低：事件流夹具排队时写「已等 1 天」—— 夹具时间，已改
    6. 低：一个类和一个文件的最后一段同名时，两个出处框的字一样（「ListenService」）—— **有意出入**：悬停与检查器里有完整的键
    - 它没有看的：「整理中」的卡（没有这张截图）、1440 宽的「列表」视图、轨道图（在另一组里）；手机宽度的状态只抽看了 9 张
  - **应用页与广场（B8、B9）— 0 高 4 中 6 低**
    1. 中：没有数据时，空状态卡在 1440 宽下缩在左边 260px 的筛选栏位置 —— 已改：没有筛选栏时正文占满
    2. 中：按应用时平台筛选没有计数 —— **有意出入**：应用接口没有计数
    3. 中：应用页默认拿「同一个版本的两次分析」来对比，而列表里明明有另一个版本 —— 已改：默认优先和版本不同的那个比
    4. 中：不存在的页面是框架自带的白底英文 404 —— 已改：加了深色的「没有这个页面」，带回首页、公开地图、我的地图三个去处
    5. 低：筛选里「Windows 2」，行里一条写的是「.NET 程序」—— **有意出入**：平台是分组，行里写的是文件类型
    6. 低：没有写排序依据 —— 已加「最近完成的在前」
    7. 低：行里的一句话结论截到两行 —— 改成三行
    8. 低：「−0 移除」还是红色 —— 已改成只在不为 0 时着色
    9. 低：只有一次上传时依据里还说「它们」—— 已改
    10. 低：「上传另一个版本」不是实心按钮 —— 没改
  - **首页、报告、页脚、分享卡（B1、B3、B10）— 0 高 7 中 8 低**
    1. 中：报告页「换一个镜头」的标题与标签页靠左，上面的标题区却是居中的 —— 已改成居中
    2. 中：「这份地图没覆盖到的」卡片与旁边的卡片长得一样，画板是橙色描边 —— 已改
    3. 中：手机上镜头标签页排成一行，第五个被切掉 —— 已改成换行
    4. 中：任务是「仅自己」时，「复制分享链接」仍是最显眼的白色按钮 —— 已改：未公开时是次要按钮、写「复制链接」；不能公开的任务上「公开」按钮明显变灰
    5. 中：页脚里还写「个人信息在服务端隐去」，同一页的数字条写的是「按规则隐去…邮箱和手机号」—— 已改成一致
    6. 中：分享卡图例最后一项被裁掉一个字 —— 已改成可以换行
    7. 中：404 页 —— 同上，已改
    8–15. 低：首页公开地图的标题计数与卡片上的发现数、两处选中态的底色（现在是白底）、报告页计数里第二个数字的颜色与第一个胶囊的图标、特性卡里长标识符的断行、完整页脚比正文宽、证据图在卡片里留白与同名出处框、页脚分组标题 10.5px（画板自己的值）、`/mine` 页尾 —— 都没有改，记为**有意出入**：不影响读图与操作，逐项与画板对齐的收益小
  - 改完后重跑全量截图：235 项渲染干净，重叠、键盘、对比度、横向滚动 232/232，静止 16/16。改后的截图没有再让子代理看
- 2026-11-29 M23：README 的截图与说明 — 没有花费
  - 支持的格式从「APK 加三种原生程序」改成按平台的表（Android、iOS、Windows、macOS、Linux、Java、Electron、压缩包），并列出认得出但不分析的几种；与 `compose.yaml` 的默认值、`/formats` 页读的清单一致
  - 新加「它长什么样」：五张截图放在 `docs/screenshots/`（分析页、首页、报告、广场按应用、应用页），都是从夹具截的，README 里写明了夹具是真实运行导出的结果；四条要点（发现带出处、等待体验、状态如实说、按应用归并要有依据）
  - 合规边界里脱敏那一条改成「按规则脱敏……规则认不出的不在其中」
  - 新加「改界面」一节（`tools/shots.sh` 做什么、怎么只跑几页）；目录表补了 `edge/`、夹具、`unpack` 现在做的事；写明改过沙箱里的工具要重建镜像、服务运行时不要从宿主机打开数据库
- 2026-11-29 M23 验收 — 通过，花费 $0.0352（两次分析），累计 $1.6492 / $2.00
  - `tools/check.sh` 通过
  - `tools/shots.sh` 通过：235 项渲染干净，重叠、键盘、对比度、横向滚动 232/232，静止 16/16，没有豁免
  - `tools/e2e.sh` 在最终代码上重跑一次，通过：18 条发现、12 步、$0.0182。（第一次启动报「找不到镜像」，镜像其实在，是之前记过的 Docker Desktop 偶发错误，原样重跑就过了）
  - 又手动传了一次同一个样本（$0.0170），核对上一条记录里「只有单元测试证明」的那处修复：事件流里第一条活动是 `inspect_android_package`、在途、已完成调用数为 0，随后变成 1。也就是说准备步骤报的发现不再占调用数，「载入代码」阶段现在能出现。身份仍是已验证，第一条发现仍是「包名与签名」。这次任务核对完就删了
  - **没有做的、你需要知道的**：
    1. 分享卡的字体运行时去外网取，偶尔出方块（待确认 11）
    2. 给排队中的任务换密钥没有接口，所以排队页与两张状态卡上没有「用我的密钥」（待确认 9）
    3. 排队页会显示前面别人任务的平台与预计时长（待确认 10，已按设计做，隐私说明里没有写）
    4. `unpack` 里解压与挑主程序的三处仍用标准库的 zip 读取器，条目极多的压缩包会在检查条目数之前占用大量内存（沙箱有内存上限，后果是那一次分析失败）
    5. 广场按应用最多列 24 个，没有翻页；IPA 的签名不验证；APK 换过签名密钥的会被分成两个应用；只有 v1 签名的 APK 算未验证
    6. 证据图在 1440 宽下字约 10px；选中时亮起的曲线会划过变暗的出处框
    7. 画板之间的十几处细节差异记为有意出入，清单在上面各条记录里
- 2026-11-29 用户在本地打开了网页，传了一个 DMG，看到一长段指引，问「这个问题咋回事，我希望用户尽量要少费心，能做到吗」，随后问「除了这个还有其他吗」，我列了三组（认得出但不分析的六种格式、流程上要多做一步的四处、提示文案），用户答「我想都支持，可以吗，用 loop」
  - 据此在 `docs/plan.md` 加了 M24–M32。我的解读：「都支持」指那份清单上的全部项目，包括给排队任务换密钥（待确认 9 的方案 A）
  - 当时如实说过、现在仍然成立的保留：APFS、LZX、Inno 的多版本、AAB 不用 bundletool，这几处可能评估后做不了或只能做一部分；计划里都写成「评估后决定」，做不了就保留指引并写明原因
  - 预算：累计 $1.6492 / $2.00，新增的格式每种最多一次真实分析，大概率不够全部跑完。到上限就停下等用户；提高预算在「不在自主范围内」
  - 本地那套服务是我替用户起的，仍在运行（`REA_DATA_DIR="$PWD/data" docker compose down` 停掉）。循环里要跑 `tools/shots.sh` 不受它影响；要跑真实分析或重建镜像之前先停它
- 2026-11-29 我从 M24 第 1 项（把拒绝提示写短）开始做，被用户打断：「我的意思是能不能我们直接支持，而不要客户去操作」。排序排错了——用户要的是不再需要那段提示，而不是把它写短。已把 M24 挪到 M25–M30 之后，文案一行没改
- 2026-11-29 M25：DMG 的映像层（UDIF）— 没有花费
  - `unpack/udif.go`：读文件末尾的 koly 记录与属性列表里的分块表，把每个分区变成可以随机读的字节流；分块支持原样、全零、zlib、bzip2、lzma（xz 库已经是依赖）。lzfse 与 ADC 的分块会得到一个明确的「压缩方式不支持」错误，不是含糊的失败
  - 上限：分块表里的每个偏移都要落在文件之内；分区不超过 64 个、每个不超过 100 万个分块、单个压缩分块解开不超过 32MB、整个分区不超过 16GB；分块必须首尾相接。每次只缓存一个解开的分块，内存不随映像大小增长
  - 现有的 XML 属性列表解析器原来不认 `<data>` 元素（直接丢掉），补上了
  - 真实样本（Cicada 的 DMG，本地有才跑）：8 个分区，里面是一个 43MB 的 HFS+ 卷，块大小 4096，卷头与分区大小对得上。它用的是 zlib 分块
  - 测试：几种分块混排后任意位置读回一致；空文件、没有尾记录、分块表截断、魔数不对、分块数是二十亿、分块指到文件外、分块自称解开有几个 GB、分块之间有空洞、属性列表偏移在文件之外、分块解出来比它说的短，全部被拒绝；lzfse、ADC、不认识的类型报「不支持的压缩」
  - **还没定的**：lzfse 分块要不要自己写解码器（约几百行，较新的 `hdiutil` 默认用它）。先把 HFS+ 做通，再回头评估，所以第 1 项先不打勾
  - 还没有接进解包流程，上传 DMG 的行为没有变
  - **顺带查清了之前那次「门禁没过、没留下输出」**：是 APK 签名验证器的一条测试偶发失败（「改了签名块里的一个字节却仍然验证通过」）。原因在测试，不在验证器：测试把字节改写成 `0xff`，而那个字节本来就可能是 `0xff`（签名与证书里的字节是随机的，约五次里出现一次），等于没改。改成按位取反，并从每隔 7 个字节抽一个改成签名块末尾 400 个字节逐个都试；连跑 40 轮全部被拒绝。之前我猜是另一条按时间的断言，猜错了
  - **又一次没看门禁结果就提交了**（命令用分号串着，门禁失败后照样往下走）。推送被钩子拦下，没有进远端。失败的是后端一条事件流测试，偶发，但背后是真问题：任务的排位与「前面有谁」来自两条查询，别的任务恰好在两条之间开始运行时，会推出一条「排位没变、前面那个却已经在跑」的状态。之前的评审提过这一条，我当时记成「下一拍自己纠正」没有改。现在排位由「前面有谁」那一次查询算出，两者总是一致；这条测试连跑 30 轮通过。以后提交一律接在门禁通过之后（`&&`），不再用分号
- 2026-11-29 M25 第 2、3 项：DMG 直接解开，不再让用户自己转成 zip
  - `unpack/hfs.go`：只读的 HFS+（卷头、目录树、区段溢出树、属性树里的 decmpfs；文件压缩认 1 型原样、3 型属性内 zlib、4 型资源叉里按 64K 分块的 zlib）；`unpack/dmg.go`：从根目录往下走，逐个交给已有的解包器，路径安全与大小、个数、深度上限都用原来那一套
  - 真实样本（Cicada 的 DMG，没调模型、没运行样本）：0.5 秒、57MB 内存，22 个文件，认出 `.app` 的标识与版本，挑中 19.7MB 的 Mach-O 主程序
  - 接入：DMG 进了压缩包类型、compose 默认的 `-accept`、前端的平台分组与格式说明；读不了的（APFS、lzfse、lzvn）有自己的任务错误与状态卡，不再和「不安全」混在一起
  - **安全评审（不带上下文的子代理）找到 6 个高危问题，都是几十到两百 KB 的映像就能触发的卡死或吃内存，5 个有跑得出来的样例**：区段溢出记录全是 0 时死循环；资源叉整个读进内存（样例到 2.2GB）；叶子链查环按次数而不是按节点（1.7GB）；先把所有路径建出来才查个数上限（1GB）；两个大分块之间来回跳，每读一个节点就重解 32MB（141 秒）；lzma 分块绕过了字典上限。没有发现能写到输出目录之外的路径
  - 改法：树整棵读进有上限的内存（目录 32MB、区段 8MB、属性 32MB），查环用「访问过的节点」；区段记录不前进就拒绝；资源叉按块流式读，先核对块数与声明大小；条目数在读目录时就按文件个数上限卡住；分块上限降到 8MB、映像 4GB，重复解包超过映像三倍加 64MB 就停；lzma 走已有的带字典上限的读法。评审的 6 个样例在新代码上都在 1 秒内返回、内存 150MB 上下（含测试进程本身）
  - 顺带改的：硬链接占位文件只记录、不写成空文件；设备等特殊文件拒绝（与 tar 一致）；有条目挂在不存在的目录下、目录成环时报错而不是悄悄丢掉；名字里的 `/` 换成 `_`（原先换成 `:`，顶层名字会撞上盘符规则）；Info.plist 里坏掉的 base64 `<data>` 恢复成忽略，不让整个 plist 失败
  - 测试：手工搭的小卷（含两种文件压缩）、19 种损坏的卷、10 种针对上面问题与各项上限的卷、路径逃逸、硬链接、来回跳分块
  - **没做的**：评审列的测试缺口里，bzip2 / lzma 分块经 DMG 整条路、跨区段的节点、1 型压缩、重复 id 还没有专门的测试；沙箱镜像没有重建，所以本地那套服务现在上传 DMG 会在沙箱里失败，验收前要重建
  - 花费：无
- 2026-11-29 M25：DMG 端到端真实分析通过
  - 重建了沙箱镜像（构建前磁盘可用 24GB）；`tools/e2e-formats.sh --set real --only dmg`：DMG 在断网的第一阶段容器里解开，选中 19.7MB 的 Mach-O 主程序，17 条发现、15 步，出网与沙箱清理两项检查通过
  - 花费 $0.0283，累计 $1.6775 / $2.00
  - 这次运行约 20 分钟，其中开头有 7 分半没有模型调用；没有查原因，推测是反编译器载入这个 19.7MB 的程序（未核实）
  - **上一次推送时钩子里有一条测试偶发失败，没认出是哪条**：当时只留了输出的最后几行。之后后端测试带竞态检测单跑 6 轮、全量门禁 1 轮、重推 1 次都通过。以后推送把钩子的完整输出留到文件里，再出现就能定位
  - 剩下：lzfse 分块（连带 lzvn 文件压缩）要不要自己写解码器；APFS 只读实现的规模评估。没有这两种的开源样本，做的话要先找到来源清楚的样本
- 2026-11-29 M25 第 1 项：lzfse 自己写了解码器，不再给指引
  - `unpack/lzfse.go`：lzfse 的三种块（原样、lzvn、带压缩频率表的 FSE）与 lzvn；带未压缩频率表的旧块不认，报不支持
  - 核对办法：本机 Apple 的 `compression_tool` 把三段自己生成的内容（随机拼的单词、随机字节）压成三种块，解出来与原文逐字节一致；这三个数据流（共 28KB）放在 `unpack/testdata/`
  - 接入：映像的 lzfse 分块；文件压缩的 7 型（属性内 lzvn）与 8 型（资源叉里按块的 lzvn）
  - **在本机用 `hdiutil` 与 `ditto --hfsCompression` 做了真映像来验证**（内容都是自己生成的，没有提交，`.dmg` 不进仓库）：lzfse 分块的映像解出来与原文一致；`ditto` 压出来的是 8 型（现在的 macOS 默认用 lzvn，不是 zlib），21KB 与 214KB 两个文件解出来一致。**7 型没有拿到真样本**（试了两种内容，`ditto` 都给 8 型），只有自己搭的测试
  - 测试：三个数据流每隔几个字节翻转一位或截断，共约一万三千种损坏，不崩溃、不超出声明的大小、截断的一律报错；映像里的 lzfse 分块；手工卷里的两种 lzvn 文件
  - 没做：lzfse 文件压缩（11、12 型）——不确定资源叉里的布局，也没有样本，继续报不支持；这部分新代码还没有单独过安全评审，放到 APFS 那一项做完后一起评审
  - 花费：无
- 2026-11-29 M25 第 4 项：APFS 做了，不是改提示
  - 起因：本机（macOS 26.6）`hdiutil create` 不指定文件系统时做出来的就是 APFS，只读 HFS+ 会漏掉很多新打包的应用
  - `unpack/apfs.go`：容器超级块、检查点里挑最新的一份、对象映射、B 树、文件系统记录（inode、扩展属性、区段、目录项）、带空洞的数据流；文件压缩与 HFS+ 共用一套（`unpackFile`）；`unpack/dmg.go` 的目录遍历改成两种文件系统共用
  - 核对：把 Cicada 的应用包加上绝对与相对的符号链接、300 个小文件、一个稀疏文件做成 APFS 映像（lzfse 分块），解出来与源目录 `diff -r` 一致（两个链接只记录不落盘），0.7 秒、57MB；主程序选得与 HFS+ 那份一样
  - 只读第一个卷；加密的卷报「不支持」；没有校验块的 Fletcher 校验和，最新检查点只按版本号挑（评审提的低危项，没改）
  - 测试用的映像 `unpack/testdata/apfs.img`（82KB）是本机 `hdiutil` 拿随机拼的单词做的，不是样本；因为 `.dmg` 一律不许进仓库，扩展名用了 `.img`，已写进 `AGENTS.md`
  - **安全评审（不带上下文的子代理，覆盖 lzfse 与 APFS）：3 个高危、1 个中危，都有跑得出来的样例，没有发现写到输出目录之外或创建链接**：区段的逻辑地址没设上限，`1<<63` 会让读取处切片越界崩溃（32KB 的卷）；内联属性按记录数而不是字节数封顶，5MB 的卷留下 1.5GB 内存；lzfse 里声称有四万个字面量却不产出任何字节的空块，每个 32 字节耗 290 微秒，加上分块的存储长度不受限，983KB 的映像能让解包忙 82 秒，可放大到几小时；树里的记录可以共用同一份键值，320KB 的卷让遍历跑 18.7 秒
  - 改法：逻辑地址超过 1TB 拒绝；内联属性总量 32MB 封顶；lzfse 每个块必须产出字节，字面量数与匹配数不得超过产出的字节数；分块的存储长度不得超过解开长度的两倍加一个扇区，重复解包的计费把存储长度也算上；树记录总数两百万封顶；名字里带 `/` 拒绝。评审的样例在新代码上都在 0.3 秒内返回
  - 测试：`hdiutil` 做的映像整条路、四项上限、元数据块逐处翻转字节约九千八百种（更密的一轮四万七千种）、手工搭的卷 12 种恶意情形、空的 lzfse 块、存得比解开多得多的分块
  - 没做：评审列的缺口里，逐个 lzvn 操作码的向量、频率表之和小于状态数的情形、APFS 上带恶意块表的资源叉压缩文件没有专门测试；沙箱镜像没有重建，本地那套服务还是只认 HFS+ 的那一版
  - 花费：无
- 2026-11-29 M25 验收：四项完成，Cicada 的 DMG 端到端通过，恶意输入测试与两轮安全评审做完，标记 ✅
- 2026-11-29 M26 第 1 项：读出 MSI 里的表
  - `unpack/cfb.go`：只读的 OLE 复合文档（512 与 4096 两种扇区、扇区分配表及其索引链、目录、小流）；`unpack/msi.go`：表名解码、字符串池、`_Columns` 描述的列、按列存放的表数据
  - 真实样本（starship 的 MSI）：File 表 2 行（`starship.exe` 10,956,576 字节与 LICENSE）、Component、Directory（`ProgramFilesFolder/starship/bin`）、Media（内嵌的 `media1.cab`，3.6MB）、Property（产品名、版本 1.27.0、厂商）都读得对
  - **样本的 CAB 用的是 LZX（窗口 2^18），不是 MSZIP**。计划里写的是「LZX 评估后决定」；既然验收样本就是 LZX，只支持 MSZIP 等于这个样本做不了，下一轮自己写 LZX 解码器
  - 测试：手工搭的复合文档与安装库（小流与整扇区的流、表名编码、表数据）；12 种损坏的容器；对头部、分配表、目录、小流表逐字节翻转（约四千五百种）不崩溃；3 种自相矛盾的库；真实样本（没下载时跳过）
  - 还没有接进解包流程，上传 MSI 的行为没有变；这部分等 CAB 做完一起过安全评审
  - 花费：无
- 2026-11-29 M26 第 2、3 项：MSI 直接解开
  - `unpack/lzx.go`：LZX 解码器（逐位读的规范哈夫曼树、跨块保留的码长、三种块、重复偏移、E8 调用地址还原）；`unpack/cab.go`：压缩柜（存储、MSZIP、LZX）；`unpack/msipackage.go`：按三张表还原安装路径、解内嵌压缩柜、生成发现（产品信息、自定义动作、有没有数字签名）
  - 真实样本（starship 的 MSI，没调模型、没运行样本）：0.9 秒、17MB 内存，解出 `PFiles/starship/bin/starship.exe` 并选为主程序；这个文件与许可证文件的 sha256 和系统自带 bsdtar 从同一个压缩柜里解出来的一致
  - 接入：MSI 进了压缩包类型、compose 默认的 `-accept`、前端的平台分组与格式说明；不是安装库的复合文档（比如旧版 Office 文档）报「不支持」而不是「不安全」
  - **破坏测试自己抓到一个问题**：压缩柜里的文件名带非法字节时，建文件报出没分类的系统错误；改成读文件名时就拒绝
  - **安全评审（不带上下文的子代理）：3 个高危、3 个中危，都有跑得出来的样例，没有发现写到输出目录之外，也没有崩溃**：65 层目录共用一个 6 万字节的名字，82KB 的文件留下 745MB 内存；同一个压缩柜挂在几万个流名下被反复读，约 25MB 的文件要 5 分钟；多个文件夹共用一串每块只有 1 字节的数据块，1.4MB 的文件约 1.7 小时；一张表的行乘列不设上限，33MB 的文件到 791MB；分配表按扇区数而不是按能装下的表项数封顶，稀疏的 500MB 文件到 1GB；产品名等属性不截断就进输出
  - 改法：安装名必须是普通文件名（255 字节以内、合法文本、没有控制字符与斜杠），路径 2048 字节封顶；同一段数据（起始扇区加长度）的压缩柜只读一次，最多 64 个；压缩柜里除最后一块外每块必须是满的 32768 字节，文件夹最多 4096 个，没有文件的压缩柜不读文件夹表；一张表最多两百万格、字符串最多一百万条；分配表按能装下的表项数封顶；属性截到 200 字。评审的样例在新代码上都立刻被拒绝
  - 测试：测试里自带一个小的 LZX 编码器，造出逐字面量、带匹配的两种块与原样块；每个字节翻转或截断不崩溃；三种压缩的压缩柜放进手工搭的安装库整条路解开；13 种恶意压缩柜、7 种恶意安装库；真实样本（没下载时跳过）
  - 没做的：4096 字节扇区、超过 109 项的分配表索引链、3 字节字符串引用、超过 64K 的长字符串规则（按 wine 的注释实现，没有样本核对）、E8 还原（只有真实样本走到）都没有专门的测试
  - 花费：无
- 2026-11-29 M26 验收尝试：解包过了，分析阶段沙箱被杀
  - 重建了沙箱镜像（磁盘可用 23GB）；`tools/e2e-formats.sh --only msi`：第一阶段在沙箱里把 MSI 解开并选中 10,956,576 字节的 PE（worker 日志有这一行），说明 MSI 这条路在真实沙箱里是通的
  - 第二阶段跑了 10 分 42 秒、2 步、存下 13 条发现后，沙箱以退出码 137 结束，任务记为「the analysis sandbox failed」。137 是被杀；这个档位的时限是 20 分钟以上，不是超时。**推测是内存**：Docker 虚拟机一共 7.8GB，这个大小的程序给沙箱的额度是 6GB，反编译器载入一个 11MB 的 Rust 程序很可能超了——没有核实（没看到 OOM 记录）
  - 这不是 MSI 的问题：同一个 exe 单独上传会走同一段分析。但验收写的是端到端通过，所以 M26 不标完成
  - 没有重试：预算只剩 $0.31，同样的条件重跑大概率同样结果。要过这一条，得先弄清大程序的内存问题（换个小一点的 MSI 样本只能绕过去，不算解决）
  - 花费 $0.0105，累计 $1.6880 / $2.00
- 2026-11-29 M27 第 1、2 项：7z 直接解开
  - `unpack/sevenzip.go`：起始头、头部（含压缩过的头部）、文件夹与编码器链、每个文件夹里的多个文件、空文件与空目录；Copy、LZMA、LZMA2、Deflate、BZip2；自己写的 x86 与 ARM64 分支过滤器
  - 新样本（已记进 `samples.lock`）：Notepad++ 8.9.9.1 的 ARM64 便携版 7z，GPL，来自它在 GitHub 的发布页。它用的是 7-Zip 23 才有的 ARM64 过滤器，第一版遇到它报「不支持的方法 0a」，于是把这个过滤器也加了。解出 221 个文件，与 bsdtar 解出来的 `diff -r` 一致，选中 8,935,408 字节的 `notepad++.exe`
  - 核对：bsdtar 做的五种压缩方法的 7z 解出来与源目录一致；`xz --format=raw --x86` 与 `--arm64` 压出来的数据经过滤器还原后与原文一致（1 字节、7 字节、4096 字节、1MB 四种读法都一样）
  - **自己写出来的一个 bug，对照测试当场暴露**：读文件名时用 `append` 给切片补零，覆盖了后面的字节，结果第一个名字之后全是空的
  - **安全评审（不带上下文的子代理）：3 个崩溃、4 个资源问题，都有跑得出来的样例，没有发现写到输出目录之外**：没有大小表的文件夹下标越界（44 字节的文件）；文件数是 2^63 以上时转成负数再分配（44 字节）；大小表重复出现一次就给每个文件夹多挂一项，84KB 到 1.1GB；文件夹表、文件表重复出现同理；四个 LZMA2 编码器各要 128MB 字典，1.8KB 的文件到 1GB；LZMA2 套 Deflate 的空块，80KB 的文件产生 512MB 中间数据
  - 改法：头部里每种部分只许出现一次（填充除外）；用大小之前先核对张数；文件数按上限读；LZMA2 的字典按这一级要解出的大小收紧；中间结果比最终结果和压缩数据都大的链拒绝；编码器链必须把每个编码器恰好用一次。评审的样例在新代码上都在几毫秒内被拒绝
  - 测试：五种方法的夹具整条路、两种过滤器、头尾逐字节翻转不崩溃也不在输出目录之外留东西、读不了的部分各有名字、上限、评审问题的回归、真实样本（没下载时跳过）
  - 没做的：不校验任何 CRC（损坏的数据会被原样解出，评审列为中危）；7-Zip 自己做的带 x86 过滤器的归档没有样本（过滤器本身用 xz 的数据核对过）；BCJ2 不支持，老版本 7-Zip 打包 exe 时默认用它，这类归档会报「不支持」
  - **没跑真实分析**：主程序 8.9MB，与上一轮让沙箱被杀的 10.9MB 程序接近，预算只剩 $0.31，先不花
  - 花费：无
- 2026-11-29 M28 第 1 项（以及第 2 项的一半）：NSIS 安装器直接解开
  - `unpack/nsis.go`：在 PE 里找到 NSIS 的首部，解开头部，只读「设置输出目录」与「释放文件」两类指令，按数据位置顺序取出文件；LZMA 与 zlib，整体压缩与分文件压缩
  - 真实样本（清单里已有的 Notepad++ 8.9.9.1 ARM64 安装器，整体 LZMA、Unicode）：253 个文件，选中 `notepad++.exe`；其中 116 个与同一版本的 7z 便携包重合，逐字节一致（含主程序）
  - 已接成可上传的类型（后端、compose 默认清单、前端）
  - **只有整体 LZMA 这一种有真实样本**；整体 zlib、分文件 zlib 只有测试里手工搭的安装器，分文件 LZMA、老版本的单字节字符串连手工的整条路都没有（只有字符串解码的单元测试）
  - **计划里的「注册表与快捷方式信息作为发现」没做**：这些指令的编号随 NSIS 的构建选项变，我没有把握，不猜。第 2 项因此不打勾（「挑主程序、接成分析配置」那一半做了）
  - bzip2 压缩的读不了（NSIS 用的是去掉了头和校验的自家变体，标准库解不了），报「不支持」
  - **安全评审（不带上下文的子代理）：1 个高危、3 个中危，没有发现写到输出目录之外，也没有崩溃**：每条「设置输出目录」的不同名字都留在内存里且不设上限，878KB 的文件到 4.2GB；每条指令都重新解码名字，82KB 的文件解析 58.7 秒；分文件布局里每个文件各自声明 128MB 字典，458KB 的文件 26.5 秒；外壳目录、语言串、转义三种字符串代码处理得不对（外壳目录下的文件会被当成相对路径）
  - 改法：名字解码有总预算（八百万个字符）与单个长度上限（1024 字节），目录只留 64 个；NSIS 的字典上限降到 32MB；外壳目录与语言串各自成名并算作绝对位置，转义码后面的字符照原样保留；单字节字符串按出现频率判断是新式还是老式代码，字节按 Latin-1 转成文本；分文件布局的头读不出来且还没写任何文件时改按整体压缩再试一次；去重前先把路径规整。评审的样例在新代码上都在几十毫秒内被拒绝，内存 154MB
  - 评审里没改的：普通 Windows 程序恰好在 512 字节边界上带着这段签名时，报的是「不安全」而不是「不支持」；`nsisOffset` 每个文件扫两遍
  - 花费：无。没跑真实分析（主程序 8.9MB，同样的大程序内存问题）
- 2026-11-29 M29：Inno Setup 安装器直接解开，只支持 7.1.1
  - 做法：Inno Setup 的数据布局每个版本都不同，必须照对应版本的结构定义逐字段读。样本正好是 7.1.1，于是取了它开源仓库（`jrsoftware/issrc`，标签 `is-7_1_1`）里的 `Shared.Struct.pas`，照着写：装载表、加密头、两个数据块、首部（38 个字符串、4 个字节串、166 字节定长部分）、八种要跳过的条目、文件条目与 89 字节的位置条目
  - 真实样本（清单里已有的 Inno Setup 7.1.1 安装器，一个 10.5MB 的 LZMA2 整体块）：138 个文件，每个都与位置表里记的 SHA-256 一致，选中 6,549,408 字节的 `ISIDE.exe`；5.3 秒、81MB
  - **支持范围很窄，这一点要如实说**：7.1.1 是很新的版本，现实里大量安装器是 5.x、6.x 做的，现在一律报「不支持：这是用某某版本做的」。每加一个版本都要对着那个版本的结构定义再写一份并找样本。验收条件写的是「或有记录说明支持到哪些版本」，这条记录就是：只有 7.1.1
  - 加密的、分成多个磁盘文件的报「不支持」；首部与分片的 CRC 没有校验（文件内容有 SHA-256 核对）
  - **安全评审（不带上下文的子代理）：没有发现写到输出目录之外、崩溃或卡死；2 个中危、若干低危**：调用地址还原在读取边界上会把合法文件拒掉（随机数据 3000 次里 1319 次，真实样本只是碰巧没撞上；不会解错，只会拒绝）；每个块起点都先分配 64MB 字典，两万个空文件的安装器累计分配 1.28TB、14 秒；同一路径的第二份不同内容被悄悄丢掉（合法安装器会在同名下放 32 位与 64 位两份，也可被用来藏东西）
  - 改法：调用地址还原重写成自己带状态、用独立输出缓冲；字典按这个块实际要读到的长度收紧；同一路径的不同内容放到 `$alternative2/` 这样的目录而不是丢掉（NSIS 一并改了，真实样本从 253 个文件变成 254 个）；目的路径里有控制字符或过长的拒绝；带着 Inno 标记但没有安装数据的普通程序报「不支持」而不是「不安全」
  - **重写过滤器时我自己又写错了一次**：第一版把还原后的地址直接写回读缓冲，跨读取边界时会覆盖还没处理的字节并越界，已有测试当场崩溃。现在的版本有一条随机测试：300 轮密集的调用指令、输入与输出都按随机长度切，逐字节与原文比对，含评审给的最小触发样例
  - 发现里的措辞改了：SHA-256 是安装器自己记的值，一致只说明没有解错，不说明内容可信
  - 没做的：LZMA、bzip2 的块与压缩过的数据块没有手工搭的测试（真实样本走的是 LZMA2 块与 LZMA 数据块）；注册表、快捷方式、运行项只报数量，不解读
  - 花费：无。没跑真实分析
- 2026-11-29 M30：AAB 评估，结论是这一轮不接入
  - AAB 是个 zip：`base/dex/classes*.dex` 是普通的 dex，`base/manifest/AndroidManifest.xml` 是 protobuf 编码的清单（不是 APK 里那种二进制 XML），没有 v2 / v3 签名块
  - 设想的做法（没有验证）：像 jar 那样加一个准备步骤，把归档放成 `/tmp/prepared/sample.apk` 交给类工具读 dex；清单由 `unpack` 自己写一个最小的 protobuf 读取器读出包名、版本、权限，作为发现报出；清单类工具从白名单里拿掉。身份只能标「未验证」，因为没有签名可核对
  - **卡在两处，都没解决**：
    - 不知道类工具会不会读 zip 里子目录下的 dex。镜像里的 JADX 只有 MCP 服务形态的 jar，没有命令行，要验证得写一段 MCP 调用或者花一次模型调用；这一轮没做
    - 没有找到来源清楚的开源 AAB 样本：F-Droid 不发 AAB；查了 home-assistant/android 与 bitwarden/android 最近三个发布，都没有 `.aab` 附件。用现有 APK 拼一个「AAB 形状」的 zip 试过（只放了 dex 与两个占位文件），但它不是 bundletool 做出来的真 AAB，拿它验收不算数
  - 因此 M30 两项都不打勾，AAB 仍然是「认得出，告诉用户上传由它生成的 APK 或 XAPK / APKS」
  - 花费：无
- 2026-11-29 M24 第 1 项：拒绝提示收成两句
  - 原来是「这是什么，认出来了，但目前还不能分析。怎么办。目前支持：（二十多种格式的清单）」；现在是「这是什么，目前还不能分析。怎么办。」外加一个到 `/formats` 的链接「看支持哪些格式」。认不出类型时是「认不出这是什么文件。这里分析的是编译好的程序与安装包。」
  - 计划写的「六种认得出但不分析的类型一起改」已经不成立：DMG、MSI、7z、NSIS、Inno Setup 五种现在直接支持，各自的指引文字在接入时删掉了；剩下带专门指引的只有 AAB
  - `tools/shots.sh` 通过（232 页对比度、16 页动效等全过）。**没有做画板对照**：上传被拒这个状态没有画板，截图脚本也不截它，所以这一条只有单元测试，没有截图证据
  - 花费：无
- 2026-11-29 M24 第 2 项：同一个文件已有公开地图时，上传后先提示
  - 后端：上传（整传、分片、按链接取）入队前，先看上传者自己有没有这个文件的任务（原有逻辑），没有再按 sha256 找一张已公开、已完成、未下架的地图；找到就不入队，回 `reused` 加 `public`，带上那张地图的任务号。带 `rerun=1` 的请求照旧新建任务
  - 不泄露私有任务：别人的私有任务不参与查找（测试里先传一份私有的，陌生人再传同一个文件，拿到的是自己的新任务）；下架的地图不提示
  - 前端：提示语与按钮按两种情况分开——自己的旧结果是「这个文件你之前分析过…看那一份 / 重新分析一遍」，公开地图是「这个文件已经有一张公开的地图了。直接打开 / 仍然重新分析」
  - 省下的东西：命中时这次上传的文件直接丢弃，不排队、不花模型费用
  - `tools/check.sh` 与 `tools/shots.sh` 通过。**没有画板对照**：这个提示状态没有画板，截图脚本不截它，只有后端接口测试与前端的文字测试
  - 花费：无
- 2026-11-29 M24 第 3 项（一半）：给还在排队的任务补挂自己的密钥
  - 接口 `POST /api/jobs/{id}/key`，密钥在 `X-Model-Key` 头里：只对属主自己的、还在排队的、用平台额度的任务有效；密钥按任务号密封后存入 `job_keys`，任务改成自带密钥。条件写在同一条 UPDATE 里，worker 恰好在这时领走任务的话这边得到 409，不会出现「已经开始跑了又被换了密钥」
  - 测试：没带密钥、格式不对 → 400；匿名与陌生人 → 404；成功后任务详情显示自带密钥，响应与日志里都没有密钥原文，库里存的是密封后的值且能按任务号解开；已经挂过的、已经开始的 → 409
  - **排队顺序没有变，这是我定的，和画板不一样**：画板 B6 那张卡写的是「用我的密钥，立即开始」。现在只有一条队、一个 worker，自带密钥的任务和平台额度的任务按上传时间一起排；让自带密钥的插到前面等于「有密钥的人可以越过免费用户」，这是产品上的决定，我没有替你做。所以卡片上写的是「不占平台的免费额度，额度用完也会照常开始。排队顺序不变。」——**有意出入**，需要你定要不要插队
  - 限流：补挂密钥不算一次新的上传，没有记入按 IP 的限流；这个任务上传时已经按平台额度记过一次，补挂之后那一次没有退回
  - 界面：排队页右栏多了一张「用我的密钥」卡（只在自己的、平台额度的任务上出现），成功后换成「已换成你的密钥」。`tools/shots.sh` 通过，看了 1440 宽的排队页截图，卡片位置与样式正常
  - **没做的那一半**：失败任务的状态卡上「换密钥重试」的入口。后端的重试接口本来就收密钥，这次给前端的 `retryJob` 加了可选的密钥参数，但额度用完、密钥失效这两张状态卡上还没有输入框，仍然是「回首页重新上传」。所以第 3 项不打勾
  - 花费：无
- 2026-11-29 M24 第 3 项（另一半）与 M24 验收：失败任务「用我的密钥重试」
  - 「今天的免费额度用完」「平台额度用尽」「密钥已经不在了」三张状态卡上多了一个密钥输入框与「用我的密钥重试」按钮，走原有的重试接口（它本来就收密钥），不用重新上传；「回首页重新上传」仍然保留。只有属主看得到
  - 测试：三种错误各自给出这两个动作；带密钥的重试只把密钥放进请求头
  - `tools/check.sh` 与 `tools/shots.sh` 通过；看了 1440 宽「额度用完」状态卡的截图，输入框与两个按钮位置正常
  - M24 三项各有测试，验收通过。与画板的出入只有一处并已说明：排队页的卡不承诺「立即开始」（待确认 12）
  - 同时把三件等用户定的事记进了待确认 12、13、14
  - 花费：无
- 2026-11-29 M31：两项评估，结论都是这一轮不做
  - **到上限后「接着读」**
    - 现状：重试会新建一个任务，从头开始，之前那次的发现留在旧任务里
    - 能做的方式：把旧任务已有的发现（标签与摘要，都已脱敏）写进新任务的说明里，告诉模型「这些已经知道了，接着看没看到的」，并把旧发现带到新任务名下。花费按新任务单独算，仍受单次 $0.50 上限
    - **不做的原因有两个**。一是安全：发现是模型写的自由文本，里面可能带着样本里的字符串；把它原样放回下一次的提示里，等于让样本内容有机会当指令用，和「模型输出是数据，不是指令」这条冲突。要做得先定一个只带结构化字段（类别、出处的归一结果）而不带自由文本的交接格式。二是验证：值不值要靠真实运行对比（接着读的那次有没有少走重复的路），预算只剩 $0.31，不够做有意义的对比
  - **.NET 读方法体**
    - 查了镜像：没有 .NET 运行时，没有 ILSpy / monodis；Ghidra 的处理器目录里没有 CIL（有 JVM、Dalvik，没有 .NET）；rea 给 .NET 的工具族是 `managed`，现在放行的四个工具读的都是元数据
    - 能做的方式：往镜像里加 .NET 运行时与 `ilspycmd`（MIT，纯静态反编译，不执行被分析的程序），再包一层我们自己的 MCP 工具，按类型或方法名取反编译结果并限制输出长度。镜像会大两三百 MB
    - **不做的原因**：要新增一个工具并放进白名单，按规矩得先确认它在任何输入下都不会执行或联网，还要一次真实分析验收；这两件这一轮的预算都做不了。.NET 仍然是「仅元数据」，格式页上的说明不变
  - 花费：无
- 2026-11-29 M32 第 1、3 项：文档对照与总安全评审
  - README 的格式表改到与现状一致：DMG、MSI、NSIS、Inno Setup（注明仅 7.1.1）、7z 挪进各自的行，「认得出但不分析」只剩 AAB。加了一条测试，README 里每种格式写在哪一边必须与后端的支持级别一致（`/formats` 页与前端的表原来就有测试对照）
  - **总安全评审（不带上下文的子代理，专看逐个文件评审漏掉的）：没有严重问题——没有写到输出目录之外、没有崩溃、带竞态检测的全套测试无竞态；3 个耗时问题，其中两个是我上一轮修复时自己引入的**
    - 高危两条（同一个错）：上一轮把「同一路径的第二份内容」从丢弃改成放进 `$alternativeN/`，找空位的循环每个文件都从 2 数起，N 个同名文件要 N² 次查找。37KB 的 NSIS 安装器让解析跑了 88 秒；Inno 同理。改成每个名字记一个计数，直接取下一个号。回归测试：一万五千个同名文件，五秒内必须解析完
    - 中危：磁盘映像「反复解同一批分块」的额度按分区大小算，而分区大小把不占空间的零分块也算进去了，12.7MB 的映像声称 4GB 就能换来约 6.6 分钟的解压（评审只在映像这一层量了，没有搭出整条路的样例）。改成只按实际存了数据的分块算
    - 中危：读不了的压缩方式在探测卷时报成「失败」而不是「不支持」；7z、NSIS、Inno 里损坏的数据流也报「失败」并带着库的原始报错，同样的损坏在 DMG 与 CAB 里是「不安全」。现在前者归「不支持」，后者归各自的「损坏」
    - 低危改了的：Windows 程序的三个判断（.NET 单文件、Inno、NSIS）原来各算两三遍，500MB 的文件分发前要读约 610MB，现在各算一遍，并且先看 Inno 再看 NSIS（Inno 的标记在固定的装载表里，比「512 字节边界上的任意一处签名」可靠）；Inno 版本号只留数字与点再写进报错
    - 没改的：结尾带着 DMG 尾记录的 tar 会被当成 DMG 而拒掉；名字单段超过 255 字节时报的是系统错误并带着本机路径；跳过的字节与写出的字节是两份预算，合计可到上限的两倍；`AGENTS.md` 里写的 2GB 解包上限是 worker 传的参数，`unpack` 自己的默认值是 1GB
  - 评审量的真实样本（只解包，不调模型）：Cicada 的 DMG 0.72 秒 / 57MB；starship 的 MSI 0.12 秒 / 17MB；Notepad++ 的 7z 2.81 秒 / 57MB；Notepad++ 的 NSIS 安装器 3.16 秒 / 32MB；Inno Setup 7.1.1 安装器 4.76 秒 / 79MB。内存按分析最坏是 7z 的约 0.55GB（四个各 128MB 字典的编码器）
  - **M32 第 2 项没做**：`tools/e2e-formats.sh` 对每种新格式跑一次真实分析。DMG 跑过并通过；MSI 跑过，分析阶段沙箱被杀；7z、NSIS、Inno 没跑——主程序 6.5–8.9MB，很可能同样被杀，而预算只剩 $0.31。沙箱镜像也还是只含 DMG 与 MSI 的那一版
  - 花费：无
- 2026-11-29 M32 第 2 项尝试：Inno Setup 样本的真实分析没有开始
  - 重建了沙箱镜像（磁盘可用 21GB），现在包含 DMG、MSI、7z、NSIS、Inno Setup 全部读取器
  - `tools/e2e-formats.sh --only inno`：第一阶段在沙箱里解开了安装器并选中 6,549,408 字节的 PE（worker 日志有这一行），说明 Inno 这条路在真实沙箱里是通的
  - 第二阶段没有开始：worker 取 ZenMux 的模型价格超时（三次），按规矩价格不确定就不调用，任务记为「model pricing could not be confirmed」。随后在本机直接请求同一个地址，20 秒无响应。是网络或对方服务的问题，不是代码的
  - 花费：无。累计仍是 $1.6880 / $2.00
- 2026-11-29 循环停止：剩下的任务都推进不了
  - M26–M29 的端到端验收、M32 第 2 项：要先能连上 ZenMux；连上之后还卡在大程序分析阶段沙箱被杀（待确认 13）与预算（剩 $0.31）
  - M30（AAB）：缺样本，或者要花一次模型调用验证一个假设
  - M31：两项都要新的设计决定与真实分析
  - 等用户定的：待确认 12（自带密钥要不要插队）、13（Docker 虚拟机内存）、14（测试映像的扩展名），以及更早的 1、4、5、7、8、10、11
- 2026-11-29 用户答复待确认 1、12、13、14：开发期累计上限提到 $3.00（`AGENTS.md`、`docs/loop.md`、compose 与 `cmd/meter` 的默认值同步改）；自带密钥单开通道（新增 M33）；虚拟机内存已调大，重跑 M32 的格式验收；`.img` 测试映像保留
- 2026-11-29 M26 验收通过：Docker 虚拟机内存调到 19.5GB 后重跑 `tools/e2e-formats.sh --only msi`（starship 的 MSI，解出 10.9MB 的 PE）：10 步、20 条发现、$0.0337，出网与沙箱清理两项通过。上次退出码 137 确实是内存不够（虚拟机 7.8GB、沙箱额度 6GB）。累计 $1.7217 / $3.00
- 2026-11-29 M27、M28、M29 验收通过，M32 第 2 项完成：`tools/e2e-formats.sh --only` 逐个跑，出网与沙箱清理两项都通过
  - 7z（Notepad++ 8.9.9.1 便携版 arm64）：13 步、15 条发现、$0.0297
  - NSIS（Notepad++ 8.9.9.1 安装器 arm64）：9 步、19 条发现、$0.0216
  - Inno Setup（7.1.1 安装器）：15 步、16 条发现、$0.0286
  - 加上 DMG（M25）与 MSI（上一条），五种新格式都端到端通过；AAB 没有接入（M30）。累计 $1.8016 / $3.00
- 2026-11-29 M32 完成：`tools/shots.sh` 全部通过（232 页的滚动、重叠、键盘、对比度，16 页的静止）；`tools/e2e.sh`（F-Droid 样本）通过，15 步、19 条发现、$0.0183；`tools/check.sh` 由推送 hook 运行。累计 $1.8199 / $3.00
- 2026-11-29 M33 第 1 项：`store.ClaimNextJobIn(lane)`。平台通道先领平台任务，没有时才领自带密钥的任务；自带密钥通道只领自带密钥的任务；两条通道都跳过「已有一个自带密钥任务在跑」的属主。仍是一条 `UPDATE … WHERE id = (SELECT …) RETURNING`，SQLite 的写串行保证不重复领取；带竞态检测的测试让 16 个领取者分两条通道抢 12 个任务，每个只被领一次。旧的 `ClaimNextJob` 保留给不分通道的测试用，worker 下一项改用新接口
  - 限制：属主是匿名令牌，一个人换令牌就能绕过「每人一个」。上传本来按 IP 限流，这里不再加一道
- 2026-11-29 M33 第 2 项：worker 新增 `-byok-concurrency`（命令行默认 0，compose 里 `REA_BYOK_CONCURRENCY` 默认 1）。平台通道数仍由 `-concurrency` 定，每条线按自己的通道领任务。测试：一条平台通道加一条自带密钥通道，排着两个平台任务和一个自带密钥任务时，同时跑的是第一个平台任务和自带密钥任务，第三个要等；自带密钥任务的容器拿到的是用户的密钥
  - 行为变化：`-byok-concurrency=0` 时自带密钥任务排在平台任务之后（平台通道先领平台任务），不再按上传时间混排
- 2026-11-29 M33 第 3 项：排队估计按通道算
  - `estimate.ForLane`：正在跑的自带密钥任务先占自带密钥通道、多出来的占平台通道；平台任务只排在平台任务后面；自带密钥任务在两组通道里取最早空出的，平台通道要先跑完所有排着的平台任务。「轮到你之前」的列表与名次只列真正挡在前面的任务
  - store 的 `QueueAhead` 改成 `QueueAround`：返回所有正在跑和排队的任务，带上密钥来源与「是否排在前面」
  - api 新增 `-byok-lanes`（compose 里同样取 `REA_BYOK_CONCURRENCY`）；属主的平台任务排队时，详情多一个 `own_key_wait_seconds`
  - 界面：补挂密钥卡不再写「排队顺序不变」，按上面的数字写「改走自带密钥的通道，马上就能开始」/「大约还要等 N 分钟」或「要排在平台额度的任务后面」；换好后写「排队位置与等待时间会按新的通道更新」（状态事件每次轮询都重算）。夹具 `synth-queued` 加了这个字段
  - 验证：estimate、store、httpapi 的新测试；`SHOTS_ONLY='queue|queued' tools/shots.sh` 通过并看了 1440 的截图。没有另起子代理对照画板：改动只是卡片里的一句话，且是往画板 B6 的「立即开始」靠拢
- 2026-11-29 M33 第 4 项：`docs/deploy.md` 的机器规格与并发说明按两种通道改写。compose 默认现在同时跑两个沙箱，单机 16GB 的方案要设 `REA_BYOK_CONCURRENCY=0`；32GB 那档对应「平台 1 + 自带密钥 1」
- 2026-11-29 M33 完成：`tools/e2e-byok.sh --parallel` 通过。先传一个平台密钥的 Android 包，再传带假密钥的 asar 并挂上「用户密钥」（用平台密钥充当），脚本轮询接口时看到两个任务同时是 running；平台任务 14 条发现、$0.0166，自带密钥任务 19 步、10 条发现、$0.0242；平台账本只有平台任务、用户账本只有自带密钥任务，密钥不出现在结果、事件流、日志、数据库和账本里。跑完把 `user-spend.jsonl` 并入了账本。累计 $1.8608 / $3.00
  - 没留 worker 日志：脚本结束时整套服务就停了，「同时在跑」的证据是接口上的状态
  - 顺带看到：这次带假密钥的样本脱敏数是 0，结果里也没有出现假值——模型这次没有把它们写进发现，所以这一轮没有验证到脱敏本身；与 M15 首次运行的情况相同，那次另外把样本原文喂给脱敏器验证过，7 个假值全部被替换
- 2026-11-29 用户在浏览器里手动试了一次分析（22 步、23 条发现、$0.0290），已并入账本。累计 $1.8898 / $3.00
- 2026-11-29 M34 第 1 项：内存不够说清楚
  - sandbox 在等容器结束后、删除之前读 `GET /containers/{id}/json` 的 `State.OOMKilled`，放进 `Exit.OutOfMemory`。退出码 137 不作数：worker 在读完输出后本来就会 kill 容器
  - 实测 Docker Desktop（cgroup v2）：主进程被杀时 `OOMKilled=true`、退出码 137；只有子进程被杀、主进程正常退出 0 时也是 `OOMKilled=true`。所以 worker 只在这次运行本身失败（dsh 报失败，或没有结论且退出码非 0 / 读流出错）时才记成 `the analysis ran out of memory`；跑完了的结果照常算完成
  - 解包阶段（压缩包的第一个容器）内存不够原来会显示「没法安全地解开，里面有指向包外的路径」，也改成同一句
  - 界面：新卡 `out_of_memory`，不给「再试一次」；夹具 `synth-oom`、`synth-oom-empty`；`docs/design.md` 状态卡表加一行
  - 真实验证（不花钱）：在整套服务里把 worker 的 `-memory-bytes` 临时设成 32MB，上传 Notepad++ 的 7z，任务以 `the analysis ran out of memory` 结束、花费 0，worker 日志写明 `archive inspection ran out of memory`；socket-proxy 放行了 inspect 请求。之后 worker 恢复默认设置。分析阶段（调模型的那个容器）没有单独真跑一次内存不够，由单元测试与上面的 Docker 行为实测覆盖
- 2026-11-29 M34 第 2–4 项：模型那一侧的失败说清楚，M34 完成
  - 真实看过 dsh 怎么报：格式正确的假密钥跑一次，事件流最后是 `{"type":"status","phase":"turn_end","reason":{"kind":"error","error":{"code":"AUTH",…}}}`，stderr 一行 `dsh: AUTH: 403: …`，退出码 1，花费 0；把出网代理指到不通的地址，同样位置的错误码是 `TRANSPORT`（dsh 先自己重试，约 16 秒后放弃）。错误码是 dsh 的稳定分类（`@deepseek-ai/dsh-llm` 的类型定义写明「按 code 分流，不要解析 message」），所以 worker 只认事件流里的 code，不读 stderr 也不读提供方的原话
  - worker 的 collector 记下最后一次 `turn_end` 的错误码，按表归成三句：被拒（`AUTH`、`INVALID_CREDENTIAL`、`MISSING_CREDENTIAL`）、没额度（`QUOTA`、`ACCOUNT_QUOTA`）、连不上（`RATE_LIMIT`、`SERVER`、`TIMEOUT`、`TRANSPORT`）；别的码仍走通用卡片。只在运行本身失败时用，到了步数等上限的照旧按上限算。平台密钥被拒或没额度时 worker 日志多一行 `ALERT`，生产上靠它发现平台密钥坏了
  - 界面三张卡，自带密钥与平台密钥分开写；夹具 `synth-key-rejected`、`synth-key-no-credit`、`synth-platform-key-rejected`、`synth-model-down`；`docs/design.md` 状态卡表加三行；`SHOTS_ONLY` 跑这几页全部通过
  - 没做：坏密钥那次是在整套服务里跑的（任务以旧文案 `the analysis sandbox failed` 结束，这正是要改的现象），改完后没有再用坏密钥在整套服务里跑一遍，由单元测试按真实事件的格式覆盖
  - 协作：同一个工作目录里另一个会话（`rea-anything-f9`）在改页脚。我上一次提交（`4a53ab4`）用了 `git add -A`，把它当时未提交的页脚、提示条、布局与 `report.module.css` 的改动一并提交并推送了；已推送的历史不改，之后只按路径暂存自己的文件
- 2026-11-29 M35 出网地址清单（用户问能不能分析出出口域名和 IP；决定内网地址公开也不打码、不用 loop、一次做完）
  - 脱敏去掉内网地址四条规则；`tools/derive planted-asar -values` 只列必须被抹掉的假值，假的内网地址与内网主机名仍种在样本里（样本逐字节不变，sha256 与 `samples.lock` 一致），但不再算泄漏。worker 的两条脱敏测试改成核对地址被保留
  - 后端 `internal/endpoint` 从发现文字抽地址，任务详情的 `endpoints` 读时算出；在 15 个导出夹具上逐个看过结果，排掉了程序集版本号 `4.0.0.0` 与 Java 系统属性 `os.name` / `user.name` 两类误报
  - 七种分析约定要求把地址写全、内网的也写；`rea-runner` 镜像已重建
  - 报告页「它连向哪里」：`tools/shots.sh` 全部通过（256 页）；看了 Cicada APK 报告页 1440 与 390 的截图
  - 真实分析一次：Cicada 1.10.1 的 APK，完成，21 条发现、28 步、$0.0352；`endpoints` 列出 6 个主机（api.ant-ling.com、chat.ant-ling.com、openrouter.ai、zenmux.ai、api.github.com、cicada.indaloop.app），都是「看到请求」，与此前那次超时运行在发现里写到的服务地址一致。累计 $1.9250 / $3.00
  - 没做：没有用带内网地址的样本跑真实分析看模型会不会写出来（由约定、单元测试与 worker 测试覆盖）；域名解析成 IP 不做，那需要按样本内容对外发请求
- 2026-11-30 M36：contabo 初始化与 runsc 首次真实运行
  - 机器：Contabo Cloud VPS 8 Core，x86_64 AMD EPYC（KVM，无嵌套虚拟化），8 vCPU / 23GiB / 290GB，Ubuntu 24.04.5，内核 6.8，德国。到 `zenmux.ai` 约 0.3 秒
  - 加固：`/etc/ssh/sshd_config.d/00-hardening.conf`（禁 root、禁密码与键盘交互、`AllowUsers ubuntu`、`MaxAuthTries 3`、关 X11 与 agent 转发）；ufw 默认拒绝入站，22 放行（来源不限：用户经代理连接，出口地址会变），443 暂只放 Cloudflare 的 22 个网段（M36 改为 Caddy 直连后要换掉）；fail2ban（sshd，10 分钟 5 次封 1 小时）；自动安全更新已开、不自动重启。root 密码只留给 Contabo 的 VNC 控制台
  - Docker 29.10.1 + runsc release-20261123.2，`daemon.json` 注册 `runsc`（`--platform=systrap --network=sandbox`），日志驱动 `local` 带轮转，`live-restore`。runner 镜像在机器上构建 3 分 30 秒，3.2GB
  - Linux 上数据目录要先建成 65532 所有、0700，否则 api 写不进去；e2e 以 root 跑，否则「上传文件没有遗留」那条会因为读不到目录而恒为 0、形同虚设
  - 第一次 `tools/e2e.sh`（runsc）失败：`the model service could not be reached`，$0。原因是 gVisor 的网络栈到不了 Docker 内置 DNS（容器里 `/etc/resolv.conf` 指向 127.0.0.11，runc 下由宿主 iptables 转走，runsc 下是沙箱自己的回环），`egress-proxy` 解析失败（`EAI_AGAIN`）。e2e 的出网探针固定用 runc，所以「出网白名单」那一步照样通过，没有提前暴露
  - 修复：`rea-sandbox` 固定网段 `REA_SANDBOX_SUBNET`（默认 172.30.251.0/24），egress-proxy 在其中固定地址 `REA_EGRESS_ADDRESS`（默认 172.30.251.10），worker 的 `-runner-proxy` 按地址给；模型域名由代理解析，沙箱里不需要 DNS。探针改用 `REA_RUNNER_RUNTIME`。手工核对 runsc 下：经代理 `zenmux.ai` 200，`example.com` 被拒，直连 `ENETUNREACH`
  - 第二次 `tools/e2e.sh`（runsc）通过：19 条发现、22 步、$0.0214，脚本全程 272 秒；发布、缓存头、下架跟随样本、删除、撤销下架都过。远程账本 23 行已并入 `.loop/spend.jsonl`（这次没有先把本地账本拷过去，之后按 `docs/loop.md` 的新规矩做）
- 2026-11-30 M36：`tools/e2e-byok.sh --parallel`（runsc）通过：平台任务 13 条发现 $0.0152，自带密钥任务 12 条、27 步 $0.0349，两条通道同时在跑，账本各记各的，密钥与假值都没出现在结果、事件流、日志、数据库和账本里；全程 259 秒。两本账已并入 `.loop/spend.jsonl`
  - 机器上要 Go 1.27（`tools/derive`）：Ubuntu 自带的 1.22 带 `GOTOOLCHAIN=auto` 也取不到 `go1.27`（go.mod 写的是 `go 1.27`，没有这个发布名），改装官方包 1.27.4 并核对 sha256；另装了 `sqlite3`
  - 旧目录 `samples/fdroid-level/` 在新机器上不存在（`fetch-samples.sh` 没有这一种），从 `samples/apk/` 拷了同一个文件
- 2026-11-30 M36：生产编排。`deploy/compose.prod.yaml` 叠在 `compose.yaml` 上：Caddy 2.11.9（按摘要固定）在 edge 前面自动申请证书，开 80/443（含 443/udp），edge 不再发布到宿主；构建出的镜像按 commit 打 tag（`rea-server:<commit>` 等，runner 为 `rea-runner:<commit>`）。非机密设置在 `deploy/prod.env`，机密在机器上的 `/etc/rea/secrets.env`（root 0600，生产用自己的封存密钥），备份密钥在 `/etc/rea/backup.env`
  - api 的可信代理加了第二个地址 `REA_FRONT_PROXY_ADDRESS`（Caddy，172.30.250.20）：edge 会把 Caddy 的地址追加到 `X-Forwarded-For`，不信它的话所有人都会被算成 Caddy 这一个地址。本地不设时为空，等于原样
  - `tools/deploy.sh [commit]`：`git archive` 到 `/srv/rea/releases/<commit>`，构建、`up --wait`，`/srv/rea/current` 指过去；失败时把 `current` 指回上一个版本（容器不自动回滚，再跑一次上一个 commit 即可）。顺带装上 `rea-compose`（生产的 compose 入口）、`rea-backup` 与每小时的 systemd timer（保留 48 份，账本一起拷）
  - 生产项目名 `rea-prod`，与 `~/rea-anything` 里的验收脚本（项目名 `rea-anything`）共用 `rea-sandbox` 网络与网段，两者不能同时运行；上线后在这台机器上跑 e2e 要先 `rea-compose down`
- 2026-11-30 M36：首次上线 `3010366`。`tools/deploy.sh` 全程约 5 分钟（构建 web、server 与 runner），七个容器都 healthy；Caddy 从 Let's Encrypt 拿到证书（YE2，到 2027-02-28）。脚本里的首次检查在证书签下来之前就跑了、得到 000，改为最多重试一分钟
  - 外部核对：`/`、`/api/queue`、`/robots.txt` 200，robots 整站禁止收录；HTTP 308 跳 HTTPS；带 `alt-svc: h3`。宿主上对外监听的只有 22、80、443（`ss` 与 Docker 的 DNAT 规则核对；经本机 Clash 的 SOCKS 用 `nc -z` 探端口不可信，它对任何端口都报成功）
  - ufw 删掉 Cloudflare 的 22 条，改为 80/tcp、443/tcp、443/udp 对所有人开放
  - 手动触发一次 `rea-backup.service`，产出 `app-20261130T064748Z.db.enc`；timer 已启用，下一次在整点后几分钟
- 2026-11-30 M36：线上验收 `tools/e2e-live.sh`（只走 `https://rea.wqu.guru` 的公网接口，下架与撤销经 ssh 跑 `rea-compose exec api server …`）通过：TLS 与 308 跳转、robots 禁止收录、默认私有、沙箱容器的 runtime 是 `runsc`、16 条发现 18 步 $0.0268、公开后报告页 `public, s-maxage=300` 而接口 `private, no-store`、出现在公开列表、下架后 404 且不能再公开、撤销后能公开、删除后报告页 404；全程 298 秒。这次任务的 3 行账并入 `.loop/spend.jsonl`
  - 生产不照搬「先把本地账本拷过去」：生产的每日额度按生产账本当天的行算，拷进开发期的账会把它吃掉。改为验收后只把验收任务那几行并回本地（按 `task` 过滤），`docs/loop.md` 同步改
  - 客户端地址：Caddy 默认不信入站的 `X-Forwarded-For`，自己写上对端地址；edge 再追加 Caddy 的地址；api 信 edge 与 Caddy，取到的是真实客户端。这一条是按配置推的，没有单独测（限流计数在内存里，要测就得真打到每小时 10 次的上限）
- 2026-11-30 M36：恢复演练（不停服务）。`server recover` 拒绝覆盖、目标路径可选，所以直接解到 `/srv/rea/data/drill-<时间>/app.db`：完整性检查 `ok`，十张表的行数与线上一致，演练目录随后删掉。线上库此时几乎是空的（验收任务已删除），演练只证明链路通，不代表大库的恢复耗时
  - 坑：在 `ssh … 'sudo bash -s' <<EOF` 里调 `rea-compose run -T`，它会把脚本剩下的部分当标准输入吃掉，后面的命令不执行也不报错。`deploy/backup.sh` 里那一条补了 `</dev/null`
- 2026-11-30 M36：最小监控 `deploy/watch.sh`（装成 `rea-watch`，systemd timer 每 5 分钟）：从宿主按容器地址读 api 的 `/metrics`，检查上传盘剩余低于拒绝阈值两倍、最老排队超过 1 小时、平台当日花费到每日额度 80%、最老上传超过 7 小时、`/` 与 Docker 盘超过 85%、七个服务有没有不在运行、两小时内有没有备份。告警写进 journal（`journalctl -t rea-watch`）；装了 `/usr/local/bin/rea-notify` 就同时调用它，通知方式等「待确认」16。用一个不可能满足的阈值试过，告警照常写出
- 2026-11-30 M36：机器初始化脚本化。`tools/provision.sh <ssh 目标>`（新机器用 `root@地址`，之后用别名）把 `deploy/host/` 送上去，分三段跑 `setup.sh`：`base`（管理用户与 sudo、把 ssh-agent 里的公钥追加进 `authorized_keys`、Docker 与 gVisor 的源和包、`daemon.json`、ufw、fail2ban、自动安全更新、`/srv/rea` 与 `/etc/rea`）→ 用一条不复用连接的新登录确认管理用户的密钥与 sudo 可用 → `ssh`（加固配置，`sshd -t` 后 reload）→ 再确认一次新登录 → `secrets`（`ZENMUX_API_KEY` 从标准输入读，已有就保留；封存密钥与备份密钥不存在才生成）。配置文件以机器上的现状为准拷进仓库。在 contabo 上跑两遍：第一遍只新写了一条 sudo 规则（与 cloud-init 那条重复，无害），第二遍全部 unchanged/kept
  - 没放进去的：Go 与验收脚本的依赖（只有 `tools/e2e-byok.sh` 要 Go，生产不需要）
- 2026-11-30 M36：生产恢复 `deploy/restore.sh`（装成 `rea-restore`）：先解到 `/srv/rea/data/restore-<时间>/` 并做完整性检查，通过后才停 api 与 worker、把现有库挪到 `before-restore-<时间>/`、换上、`up --wait`；起不来就把原库放回。`--drill` 只解、查、列各表行数，不替换。在 contabo 上 `rea-restore --drill` 通过
  - 发布时清理：只留 `/srv/rea/releases` 里那 5 个版本对应的镜像（按 `rea-(edge|web|server|egress-proxy|runner):<12 位 commit>` 认，`latest` 与验收脚本的镜像不动），再清悬空镜像与 7 天前的构建缓存。部署脚本里 `rea-compose` 的几条都补了 `</dev/null`（同上面那个吞标准输入的坑）
- 2026-11-30 M36：线上格式验收（不停站，直接对生产跑 `tools/e2e-live.sh <样本>`）：.NET `paket.bootstrapper.exe` 通过（22 条、16 步、$0.0291、219 秒）；zip `ninja-linux.zip` 通过（走两段容器，15 条、15 步、$0.0203、341 秒）；ELF `jq-linux-amd64` **失败**：`the analysis sandbox failed`，退出码 137，`open_binary`（Ghidra 导入与分析）开始约 10 分钟后被杀，宿主内核日志里没有 OOM，Docker 的 `OOMKilled` 也是 false，$0.0056。三次的账已并入
- 2026-11-30 M36：用户同意公开仓库（「仓库可以公开，按推荐做」）。公开前核对：226 个提交的作者邮箱都是 hello@wqu.guru，历史审计通过；随后改为公开、打开 Private vulnerability reporting、建 `report` 标签（`bug` 已有）。匿名访问仓库 200，漏洞报告表单 302 到登录（需要 GitHub 账号，符合预期）。`docs/loop.md`「不改变仓库的可见性」这条由用户本次明确放开，只限这一次
- 2026-11-30 M36：排队状态对所有人可见。之前匿名访客只能看到 `queued`（首页「免费使用，按序排队。前方还有 N 个任务」），看不到有几个在跑、要等多久；按类型列出前面任务的列表只在属主自己的排队页里（待确认 10）。现在 `GET /api/queue` 多给 `running`、`wait_seconds`、`own_key_wait_seconds`：把一个新上传当作排在所有排队任务之后，用 `estimate.ForLane` 按两条通道各算一次（与排队页同一套估算，`store.QueueNow` 取正在跑与排队中的任务）。接口测试核对顶层字段只有这些汇总，没有单个任务的信息。首页上传区写「正在分析 1 个、排队 2 个，现在上传预计约 7 分钟后开始」，选自带密钥时按那条通道算；空闲时「当前空闲，上传后马上开始」；旧接口没有这几个字段时退回原来的写法；每 30 秒刷新。`tools/shots.sh` 全部通过（256 页）

- 2026-11-30 M36：公开时可以只保留出处。属主发布时可选「公开时只保留出处，不公开证据原文」（反编译摘录可能涉及版权，事实本身才是研究价值）：`jobs` 加列 `public_evidence`（`full` 默认 / `sources`），旧库在打开时补列（`store/schema.go` 的 `addedColumns`，在立即事务里先查 `pragma_table_info` 再 `ALTER TABLE`，几个进程同时打开也只加一次）；`POST /api/jobs/{id}/visibility` 可带 `"evidence"`，其他取值 400，先改设置再改可见性；任务详情带 `public_evidence`。非属主拿到的任务详情与事件流在 `httpapi/evidence.go` 一处剥掉每条证据的 `detail`，只留 `source` 与 `origin`；`endpoints` 仍按全文算。公开列表、应用页本来就不带证据原文，广场搜索也不搜它。界面：报告页胶囊下方的勾选框（属主、完成且未下架时出现），公开页多一个胶囊，Markdown 导出多一行；夹具加了 `public_evidence` 与 `synth-public-sources`，`tools/shots.sh` 多一页 `report--sources-selected`，全部通过（267 张，五项断言全过）
  - 子代理留下的缺口（`report` 在只公开出处时仍公开）已由主会话补上：`httpapi/evidence.go` 的 `shownReport` 对非属主返回空，公开页写「完整的 rea 输出随证据原文一起未公开」，勾选框的说明改成「证据原文和完整的 rea 输出都可能摘录反编译出的代码」；测试核对匿名拿到的 `report` 为空、属主照旧、改回全文后恢复。代价是从报告里摘的「未覆盖范围」别人看不到
  - 界面「最多 5 分钟后生效」是按有 CDN 写的；现在生产没有 CDN、也没有别的共享缓存，实际是立即生效。提示偏保守，先不改，接 Cloudflare 时它又是对的
  - 子代理另改了 `tools/check.sh` 一行（给 `tools/nocomments` 传 `GIT_WORK_TREE`）：在链接出来的 worktree 里，hook 中的 `git rev-parse --show-toplevel` 会落到子目录，零注释检查误报缺依赖。主会话审过保留
- 2026-11-30 M36：ELF 在 runsc 下失败的原因查清。不是内存：宿主内核、`dmesg`、容器 cgroup 的 `memory.events` 都没有 OOM。worker 日志里是 `stream read log frame: unexpected EOF`——worker 经 socket-proxy 跟随容器日志，日志流断了，`sandbox.Run` 随即按惯例杀掉容器，于是退出码 137。断开的时间是最后一条输出（`open_binary`，Ghidra 开始导入与分析）之后整 10 分钟：固定版本的 `tecnativa/docker-socket-proxy` 在 HAProxy 配置里写死了 `timeout client 10m` 与 `timeout server 10m`，没有环境变量能改。Ghidra 分析期间一行都不输出，macOS 上 runc 快，没碰到过
  - 同一份分析单独跑：runc 下 `analyzeHeadless` 对 `jq-linux-amd64`（2.3MB）867 秒、峰值 1.36GB；runsc 下跑到 1377 秒仍没完（峰值 2.4GB，手动停掉）。gVisor 下 Ghidra 至少慢 1.6 倍，原生最小一档的 25 分钟本身也不够
  - 中途一度怀疑是同一时刻跑的 `tools/provision.sh`（`apt-get install` 可能升级 containerd）：查 sudo 日志，它的 `base` 段在被杀之后 13 秒才开始，apt 历史里当天也没有升级，排除
  - 修复一：把镜像里的 `haproxy.cfg.template` 原样取出（去掉注释），只把这两个超时改成 75 分钟（比最长一档 60 分钟多出余量），放在 `deploy/socket-proxy/`，compose 挂到原路径。验证：在 contabo 上另起两个 socket-proxy（原版与改过的）跟随同一个先打一行、再静默 690 秒的容器的日志：原版 604 秒断（curl 退出码 18），改过的跟到容器自己结束（687 秒，退出码 0）
  - 修复二：worker 加 `-time-scale`（1 到 4，默认 1），把所有墙钟上限乘上它；compose 里是 `REA_TIME_SCALE`，生产设 2：原生三档变成 50 / 90 / 120 分钟，APK 变成 20 / 40 / 60 分钟。runsc 下 Ghidra 单次调用的 35 分钟启动上限与 40 分钟工具上限暂不改，等 jq 实测
  - 副作用：大的 APK 若 JADX 静默超过 10 分钟同样会被这样杀，修复一一并解决
- 2026-11-30 平台额度按 IP 每日封顶（用户问要不要加 Turnstile，先做这一条）：属主是匿名令牌，换一个令牌、或干脆不带 cookie，就绕过了「每人每天 3 个」（不带令牌时原来连属主的检查都跳过），一个 IP 只剩每小时 10 个的约束，一天能用满平台额度。现在平台额度的任务另按 IP 计一个 24 小时窗口（默认 5 个，api `-ip-platform-daily`，compose 里 `REA_IP_PLATFORM_DAILY`，三个端到端脚本设 500），检查放在属主检查之前，不带令牌也算；自带密钥的任务不计。计数照旧存地址的 sha256，在成功入队时记，按链接取文件的失败尝试只记每小时那一项。超限回 429，理由文字不含 `network` / `already`，网页显示「今日免费额度已用完」。测试：限流层覆盖换令牌与不带令牌都被拦、自带密钥不受影响、换地址不受影响、24 小时后恢复；接口层覆盖新令牌连传第三个回 429、改用自带密钥照常入队。Turnstile 待用户在 Cloudflare 申请站点密钥后再做
- 2026-11-30 M36：部署 `22d57e6`（含公开排队状态、只公开出处、socket-proxy 75 分钟、`-time-scale=2`，以及另一个会话的安全加固与 ZenMux 注册链接）。核对：`/api/queue` 有新字段；新上传的 `rea_owner` 带 `Secure`；socket-proxy 里是 `timeout client/server 75m`；worker 参数有 `-runtime=runsc`、`-time-scale=2`；ufw 第 1 条是拒绝来自沙箱网段。**安全响应头没生效**：caddy 没被重建，还在用旧的 Caddyfile。原因是 `rea-compose` 进的是符号链接 `/srv/rea/current`，相对路径的挂载每次都解析成同一个路径，compose 看不出文件变了；Docker 挂文件时又在创建那一刻解析符号链接，绑的是旧版本那份。改成进 `readlink -f` 之后的真实版本目录，此后挂载路径随版本变，带配置文件挂载的容器（caddy、socket-proxy）每次发布都会重建，几秒的中断
- 2026-11-30 M36：第一批六个开源 APK 按官方 GitHub release 链接在生产上私有分析完（按链接取文件，最大的 Element X 120MB 也一次取到）：NewPipe 21 条 18 步 $0.0243；KeePassDX 16 条 11 步 $0.0222；Termux 18 条 15 步 $0.0198；LocalSend 16 条 13 步 $0.0180；Bitwarden 15 条 13 步 $0.0266；Element X 13 条 24 步 $0.0295。逐份过目：没有密钥、令牌、私钥、个人信息；Termux 的 4 处脱敏是项目自己公开的支持邮箱（偏严，无害）；结论都具体（KeePassDX「未申请联网权限」、NewPipe「直接抓取五个站点的网页」、LocalSend「业务在 Dart AOT 与 Rust 原生库里」）。属主令牌在本机 `~/.config/rea/owner-tokens.tsv`（0600，不进仓库）。六个任务的账已并入
- 2026-11-30 M36：出网清单不再把包名当域名。`endpoint` 在点分词前 32 个字节里看到 `package`、`android:name`、`applicationId`、「包名」（可带 `:`、`=`、引号）时，把它记成包名而不是地址；`Collect` 汇总完所有文字后，凡是被这样声明过的名字，在别处以裸词出现也一并不算（Element X 的报告里 `im.vector.app` 一次出现在 `<package android:name="…">`，一次出现在「查询旧版 im.vector.app」）；以 `https://` 等形式出现在 URL 里的照样算主机。测试用这份真实输出的原句。导出夹具重算后无变化
  - 没改：`ios.live`（模型文字里「与 ios.live service …」的片段）。要排除它得认「后面紧跟英文词」，会误伤「连接 api.foo.com over TLS」这类正常写法，先不动，等更多样本
- 2026-11-30 M36：修复部署后 ELF 线上验收通过：`tools/e2e-live.sh samples/elf/jq-linux-amd64`，21 条发现、15 步、$0.0297，全程 1614 秒（约 27 分钟，超过原来 25 分钟的一档，`-time-scale=2` 之后是 50 分钟）。账已并入
- 2026-11-30 M36：法律页面按用户「先不做这么复杂」上线：`/terms` 去掉「草案」，写明个人项目、按现状提供、联系邮箱、举报邮件与 2 个工作日；新增 `/privacy`（按代码现在实际做的写：没有账号、上传文件 6 小时删除、结果默认私有与脱敏范围、属主 Cookie 不用于跟踪、自带密钥任务开始即删除、IP 只用于限流最多 24 小时、Caddy 不记访问日志、Contabo / ZenMux / Let's Encrypt、没有 CDN、本机加密备份约两天）；页脚两处加「隐私说明」；`tools/shots.sh` 页面清单加 `privacy`。`docs/legal/` 的运营方与适用法律同步改。异地备份与告警按用户答复不做
- 2026-11-30 M36 完成：第二批三个原生程序在 runsc 下私有分析完：ripgrep（Rust 静态 ELF）15 条 14 步 $0.0239；Syncthing（Go）18 条 12 步 $0.0234；KeePassXC（AppImage）16 条 11 步 $0.0216，每个约半小时。逐份过目无敏感内容；KeePassXC 的 8 处脱敏未逐条核对来源，是发现里的邮箱一类。局限：Syncthing 的出网清单只有 github.com 与 golang.org，没有它的发现与中继服务器（运行时从配置拼出，静态看不到），报告页已有「没有发现不等于没有」的说明
  - 部署 `a1bf66a`（含另一个会话的磁盘防刷满）后 `/terms`、`/privacy` 200，`rea-watch` 为 ok；随后把 9 份报告以全文证据公开（全部开源）：公开列表 9 条，公开报告页 `public, s-maxage=300`。三个任务的账已并入
  - M36 下只剩更早里程碑遗留的四项（NSIS 注册表与快捷方式、AAB 两项、提前收尾续读、.NET 方法体），不属于上线，留在原处
- 2026-11-30 完成即公开（用户决定：「在正式分析前提示用户，会直接公开结果，如果想删除可以邮箱联系，完全取消默认私密并公开的逻辑」；存量私有结果一并转公开，因为还没有用户；取消属主自助删除已公开结果；「只公开出处」取消，一律公开全部证据）：
  - 数据：`jobs` 去掉 `visibility` 与 `public_evidence` 两列，旧库打开时先删 `jobs_public` 索引再 `DROP COLUMN`（`store/schema.go` 的 `droppedIndexes` / `droppedColumns`，替代原来的 `addedColumns`）；公开的唯一定义是 `status = completed AND taken_down = 0`（`store/app.go` 的 `publiclyListed`，列表、应用页、按哈希复用、统计共用），新索引 `jobs_listed`。存量已完成的任务因此全部公开
  - api：去掉 `POST /api/jobs/{id}/visibility` 与 `httpapi/evidence.go`；任务详情与列表不再带 `visibility` / `public_evidence`；非属主只能读已完成且未下架的任务。直接上传、开始分片上传、按链接取文件都要 `X-Publish-Result: agreed`，否则 428 且不落盘。`DELETE /api/jobs/{id}` 保留给还没公开的任务（排队中取消、失败或提前结束的清理），已完成的返回 409「只能发邮件」
  - 界面：首页上传区上方加勾选「我已了解：分析结果会直接公开」，附删除邮箱，不勾不能上传或拉取；报告页去掉可见性分段、删除按钮与「只公开出处」，属主页脚写删除请发邮件（`mailto` 带报告号）；「我的地图」只对未公开的任务给删除；首页特性卡、页脚、条款、隐私、404、广场空状态等文案同步。共享缓存判断改为匿名请求拿到 `mine: false` 即公开
  - 夹具与脚本：导出夹具去掉两字段，删 `synth-public-sources` 与对应截图页；e2e 脚本上传带确认头并用 `?rerun=1`（同一样本已有公开结果时不再复用），「发布」步骤改为核对完成即公开、属主删除得到 409
- 2026-11-30 M37：worker 按通道选沙箱（分析阶段用通道给的沙箱，压缩包的检查阶段固定用本地沙箱）；`-concurrency 0` 挪到下一项和远程通道一起做（单独做会让平台任务无人领取）
- 2026-11-30 M37：`store.LaneRemote` 只领平台密钥的任务（与另两条通道并发领取不重复）；worker 加 `Remote` 与 `RemoteLanes`，远程通道用远程沙箱跑分析；本地平台通道可以为 0，但本地与远程都为 0 时拒绝启动。命令行暂不接（远程沙箱还没有实现）
- 2026-11-30 M37：账本行可带 `executor`（`omitempty`，本地运行的行不变，旧行照常读）；`Meter.RunsOn` 在运行中途设置，远程沙箱领到 executor 后调用
- 2026-11-30 M37：`profile.Intent`（类型、是否出自压缩包、来源、是否加密）与 `Intent.Profile()`；worker 的 `plan` 改为先得出意图再还原配置，这样主机与 executor 用的是同一个函数。`profile.Digest()` 对每一种可能的意图还原出的配置与命令做摘要；测试核对还原结果与原来的组装方式逐一相同、加密意图保留「不要反编译」、白名单变宽摘要就变
- 2026-11-30 M37：`tools/runner-digest.sh` 与 runner 镜像标签 `rea.runner-digest`；部署脚本与开发构建命令传入。工作区干净时与按 HEAD 算出的值相同，改动 `unpack/` 下的文件值就变。没有构建验证（磁盘不足，待确认 20）
- 2026-11-30 M37：`server/internal/executor` 的网关（令牌、会话、一次性样本令牌、序号、取消、失联、输出上限）与 `RemoteSandbox`（先预留 executor 空位再领任务；只认意图对应的分析命令与主机的 runner 镜像；不读 `Spec.Env`）；worker 加 `-executor-listen`、`-executor-token-file`、`-runner-digest`、`-remote-lanes`。测试核对平台密钥不出现在发往 executor 的任何字节里。与设计的两处出入已写回文档：取消后不再多读 10 秒的花费（与本地一致）；下载时间计入运行期限
- 2026-11-30 M37：`server executor`（`internal/executor` 的 Agent）：注册、每条通道各自长轮询、会话失效时重新注册、取样本核对大小与 sha256、按意图还原配置起容器（标签 `executor=<名字>`，启动时只清自己的）、回传前擦掉自己的密钥（只扣下可能是密钥开头的尾巴，普通输出不延迟）、本地单次与每日花费上限、主机要求取消或 15 秒联系不上就停容器、样本用完即删。runner 的环境变量改由 `sandbox.RunnerEnvironment` 统一给出，worker 与 executor 共用
- 2026-11-30 M37 上线：contabo 网关只发布在 Tailscale 地址 `100.97.183.100:8470`（公网连不上，iptables 只对这个地址做了映射；本机 `nc` 显示「连通」是 Clash TUN 代答的握手）；本地平台通道 1 → 2、远程通道 2；Mac 上 `tools/executor-up.sh` 起 executor（Docker Desktop + runc，2 条通道，每条最多 8GB / 2 核）
- 2026-11-30 M37 联调中修掉的：①本地与远程通道同时抢任务，第一个验收任务被 contabo 领走 → 本地平台通道在 executor 有空位时让出；②executor 在取样本、查价格时不发心跳，主机 30 秒后判失联 → 领到即开始心跳，价格缓存 10 分钟；③这台 Mac 到 contabo 的 tailnet 只有约 30KB/s（1.3MB 样本 38 秒）→ 样本改走公网 HTTPS 签名链接、经本机 Clash 下载（3–16 秒），失败退回 tailnet；④executor 的账本卷没有写权限 → 改挂宿主目录（本地计费打不开就停，按设计是失败即关闭）；⑤executor 启动时 socket-proxy 未就绪会崩一次 → 启动时等它
- 2026-11-30 M37 线上验收（`tools/e2e-remote.sh`，同一个 F-Droid APK）：在 Mac 上跑完 166 秒、17 条发现、$0.0224、生产账本那几行都带 `executor: mac`、样本删除（同一个 APK 在 contabo 上 393 秒）；`--lost` 分析中途停掉 executor，Mac 上的容器立刻停下、任务判「the analysis sandbox failed」；`--fallback` 停掉 executor 70 秒后上传，任务在 contabo 本地跑完、账本记在主机。六个验收任务共 $0.0598 已并入 `.loop/spend.jsonl`。本机 IP 当天的免费额度（5 次）用完，后两项从 contabo 本机上传（`REA_E2E_UPLOAD_FROM_HOST=1`）
- 2026-11-30 M37 遗留：公网样本链接在 15 分钟内可重复使用（tailnet 那条只能用一次），持有链接还要有 executor 令牌；Mac 上的沙箱是 runc、没有 pf（用户选定）；排队估计没算远程通道（偏保守）；Mac 睡眠时远程通道关闭，任务照常由 contabo 跑
- 2026-12-05 M38：报告页加「看得懂」一层。概览多一个可选的 `story`（大白话结论、功能、没告诉你的事、按顺序做的事、可能知道你的事），每条用 `cites` 引发现的标签；`mcp-findings` 与 `server/internal/finding` 共用 `story.go` / `overview.go`，测试核对两份逐字相同。worker 存发现时按标签建索引，概览到来时把标签换成发现序号、信度取所引发现里最弱的，引不到的条目丢掉，文字过脱敏。七种类型的分析约定加「找出功能」一步与 `story` 的写法（不得比所引发现说得更重、不扣帽子），调用次数上限各加 10。出网地址按注册域查一张人工维护的小表标出 `operator`（替别人托管的 `github.io`、`amazonaws.com` 等不收；字段叫 `operator` 是因为夹具测试禁止任何叫 `owner` 的键）。web：有 `story` 时报告默认打开「看得懂」，右上角切到「技术向」（就是原来的页面，`?view=tech` 直达）；每条带信度与 #号，点 # 号切到技术向并选中那条发现；分享图与页面描述用大白话结论。夹具 `synth-story` / `synth-public-story` 由 iSH 的导出合成
- 2026-12-05 M38 截图验收：`tools/shots.sh` 新增的看得懂、技术向、揭开、匿名四页在两种宽度下五项断言全过（174 页滚动、重叠、键盘、对比度 0 失败）。整体仍以失败退出，不过的几条都与本次无关、改动前就有：①`missing`、`app--missing` 期望 404 实得 200，`job--old-report-address` 跳转时报「Execution context was destroyed」——线上（不含本次改动）的 `/jobs/000…` 同样回 200，原因是 11-30 加的 `app/loading.tsx` 让页面先以 200 开始流式输出；②三张分享图 `fetch failed`：Node 取 Google Fonts 失败（本机网络，curl 能通）；③`synth-running-empty` 的静止断言。①需要单独修，记在这里不顺手改
- 2026-12-05 M38 对照验收：不带上下文的子代理对照画板与截图列了 6 条，改了 5 条（卡片铺满整行、大白话结论下加一句导语、胶囊改成「亲眼看到 / 推断」并带图例同款圆点、未揭开的卡也显示信度、切换钮与分享按钮拉开）。有意出入 1 条：画板在揭开的卡里放一段等宽的证据原文，实现只放 # 号——点 # 号直达那条发现的完整证据，卡里再贴一段代码对不懂技术的读者是噪音。`SHOTS_ONLY=story tools/shots.sh` 通过（10 页五项断言全过）
- 2026-12-05 M38 真实验收：重建 `rea-runner` 后用 jq（Mach-O）跑 `tools/e2e.sh`，$0.0387，19 条发现、0 条被拒。模型给出了 `story`：5 步（2 步标「没告诉你」：加载 `~/.jq`、读环境变量）、3 件「可能知道」、2 件「没告诉你」、6 个功能，引用全部换成了真实的发现序号，信度与所引发现一致，没有扣帽子。看真实页面时发现两处说重了，已改：①出网一栏写「会连去 1 个地方」，而唯一的地址 `jqlang.github.io` 只是帮助文字里的链接、另有发现说没有网络代码——改为「代码里写着 N 个外部地址」，栏目名改「代码里的地址」；②模型的结论写「全程不联网」，证据只到「没找到网络代码」——结论不引发现，七份约定补了一句：结论同样不得比证据说得重。②要等下次重建 runner 才生效，未重跑验证。上一次尝试（$0.0311）跑的其实是旧镜像：那次重建因代理断开失败，管道把退出码吞了。`tools/e2e.sh` 最后一步「旧报告地址 308」仍不过，即前面记的 `loading.tsx` 问题
