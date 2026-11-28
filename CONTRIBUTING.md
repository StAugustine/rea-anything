# 参与贡献

先读 [`AGENTS.md`](AGENTS.md)：合规边界、安全原则和工程约定都在那里，对人和对编码 agent 是同一套。

## 不接受的贡献

- 任何执行或动态调试样本的功能。
- 任何破解类功能：绕过授权或付费校验、去除 DRM、注册机、补丁生成、免杀。
- 往沙箱白名单里加会执行样本或会联网的工具。拿不准一个工具是否静态，就当它不是。
- 让原始文件可以被上传者以外的人下载，或让结果默认公开的改动。

## 开发环境

```sh
git config core.hooksPath .githooks
npm ci --prefix tools/nocomments
tools/check.sh
```

需要 Go、Node.js 与 pnpm，以及 GitHub CLI（`gh`，质量门禁用它下载固定版本的工具并校验 sha256）。跑端到端还需要 Docker、`jq` 和 ZenMux 的密钥，见 [`README.md`](README.md)。

## 质量门禁

唯一入口是 `tools/check.sh`，提交和推送时由 hook 自动运行：

| 时机 | 内容 |
| --- | --- |
| 提交前 | 零注释 → gofmt → go vet → golangci-lint → 改动包的测试；前端 lint、类型检查、测试 |
| 推送前 | 同上，全仓库，Go 测试带 `-race`；再跑 `tools/audit-history.sh` |

不要用 `--no-verify`。规则不合理就改配置，并在 `AGENTS.md` 里写明理由。

## 代码零注释

代码里不写注释，意图靠命名、类型和小函数表达；背景、取舍和安全理由写进 `AGENTS.md`、`docs/` 或提交信息。只允许机器指令（`//go:`、shebang、Dockerfile 的 `# syntax=` 等）。`eslint-disable`、`@ts-ignore`、`nolint` 这类抑制注释也不允许：遇到就改代码或改配置。由 `tools/nocomments` 强制执行。

## 样本规则

- 样本文件、安装包、`.env`、密钥**永远不进仓库**，包括历史。`tools/audit-history.sh` 会检查每一个提交。
- 测试只用开源、来源可追溯的发布物，在 `samples.lock` 里记一行（类型、文件名、sha256、许可证、https 下载地址、用途，制表符分隔）；`tools/fetch-samples.sh` 按它下载到被忽略的 `samples/` 并校验。找不到公开发布物的格式可以由已有样本派生：在 `tools/derive` 里写可复现的生成步骤，清单里的地址写 `derived:<配方>`，哈希记生成结果的。只做静态分析，不运行。
- 文档、测试和 issue 里不要出现真实的密钥或个人信息。需要长得像密钥的测试值时，在测试代码里拼接出来，不要写成一个完整的字面量；也不要把这类值抄进文档。

## 改动的形状

- 小而可审查，一次只做一件事，不夹带无关的重构。
- 所有外部输入（上传、参数、模型输出）在边界处校验；模型输出是数据，不据此执行命令或拼接 shell。
- 改了 finding 的校验规则，`mcp-findings` 与 `server/internal/finding` 两处要同步改。
- 新增的行为要有测试；涉及沙箱、出网、脱敏、限流、费用上限的改动，要有证明它拦得住的反例测试。

## 报告问题

- 缺陷：用 issue 模板。不要上传样本，不要粘贴密钥或个人信息。
- 安全漏洞，或必须贴出敏感内容才能说清的举报：走私密报告，见 [`SECURITY.md`](SECURITY.md)。
