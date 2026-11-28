# 进度

## 当前
- 里程碑：M1 费用熔断 + 首次模型调用
- 累计模型花费：$0.00 / $2.00

## 待确认
（暂无）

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
