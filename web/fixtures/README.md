# 界面夹具

界面任务（M16 起）不调模型，全部用这里的数据。每个文件是 `GET /api/jobs/{id}` 的属主视角响应，来自真实运行，入库前已经过后端脱敏；这里没有未脱敏的副本。

## 怎么来的

两条路，出来的都是真实 api 的响应：

- `REA_E2E_SAVE_DIR=<目录> tools/e2e-formats.sh --only <kind>`：验收脚本在删掉任务之前把任务详情存一份（M16 补齐 ELF、PE、.NET、jar、IPA、deb 用的是这条），再用 `jq --sort-keys .` 排好键放进来。
- `tools/export-fixture.sh <app.db> <任务号>=<名字> …`：给数据库做一份在线快照，在快照上把属主换成一枚当场生成的令牌，起一个真实的 api 读出任务详情，按键排序后写到 `web/fixtures/jobs/`。原库不动；令牌与快照用完即删。形状出自 api 本身，不是手写的。

提交前对本目录跑 gitleaks，并核对 `tools/derive planted-asar -values` 列出的假密钥一个都不在里面。

属主视角里的 `upload.expires_at` 也是后来才有的字段：库里还在的任务重新导出得到真实值，其余由同一个工具按「创建时间加 6 小时」补上（它们确实是在保留期改成 6 小时之后跑的）。

出处（每条证据的 `origin`）是后来补的：夹具导出时后端还没有这个字段，其中几个任务也已经不在库里。`go run ./cmd/fixtureorigins ../web/fixtures/jobs`（在 `server/` 下）用后端同一个归一函数给每个文件补上或重算，只增改 `origin`，别的不动。归一规则改了之后要重跑它，再跑 `pnpm --dir web fixtures`；后端的测试会核对夹具里的出处与规则一致。

出网地址（任务详情的 `endpoints`）也由它按后端的 `endpoint` 规则算出并写进每个导出夹具；`synth-*` 不带这个字段（发现被重新编号，引用对不上），`synthesize.ts` 会把它去掉。规则改了同样要重跑，测试会核对。

## 现有夹具

| 文件 | 样本 | 结果 |
| --- | --- | --- |
| `jobs/apk-level.json` | F-Droid `org.woheller69.level` v35 | 完成，19 条发现（画板用的就是这个应用） |
| `jobs/apk-level-m4.json` | 同上，M4 时的一次运行 | 完成，17 条发现 |
| `jobs/macho-jq.json` | jq 1.7.1 的 universal Mach-O | 完成，13 条发现 |
| `jobs/asar-planted.json` | `tools/derive` 生成的带假密钥的 asar，自带密钥运行 | 完成，12 条发现 |
| `jobs/elf-jq.json` | jq 1.7.1 的静态 ELF | 完成，15 条发现，带 2 条「结果有限」 |
| `jobs/pe-jq.json` | jq 1.7.1 的 Windows 程序 | 完成，18 条发现 |
| `jobs/dotnet-paket.json` | `paket.bootstrapper.exe`（.NET Framework） | 完成，19 条发现，带 2 条「结果有限」 |
| `jobs/jar-commons-lang3.json` | commons-lang3 3.14.0 | 完成，11 条发现 |
| `jobs/ipa-ish.json` | iSH 的 IPA | 完成，22 条发现，带 1 条「结果有限」 |
| `jobs/deb-hyperfine.json` | hyperfine 2.0.0 的 deb | 完成，17 条发现，隐去 1 处 |
| `jobs/apk-cicada-timeout.json` | Cicada 1.10.1 的 APK | 超时，保留 15 条发现，没有概览 |
| `jobs/zip-cicada-failed.json` | Cicada 1.10.1 的 macOS zip | 沙箱失败，保留 16 条发现，隐去 2 处 |
| `jobs/zip-no-program.json` | 空 zip | 压缩包里没有程序 |
| `jobs/gzip-source-only.json` | Cicada 1.10.1 的 Linux 包 | 压缩包是源代码 |
| `jobs/elf-pricing-unconfirmed.json` | jq 1.7.1 的 ELF | 无法确认价格，没有开始 |

`apk-level-m4.json` 不是导出的：`docs/reports/m4-level-job.json` 是旧形状，用下面的命令补上后来才有的字段（文件的哈希与大小取自 `samples.lock` 里同一个样本）：

```
jq --sort-keys '. + {mine: true, taken_down: false, key_source: "platform", wait_seconds: 0, upload: {sha256: "<samples.lock 里 apk 一行的 sha256>", filename: "org.woheller69.level_35.apk", kind: "apk", size: 1342270}}' docs/reports/m4-level-job.json
```

## 合成夹具

`jobs/synth-*.json` 不是真实运行，是 `fixtures/synthesize.ts` 由上面的真实夹具算出来的，用来压布局和状态卡。重新生成：`pnpm --dir web fixtures`。生成是确定的（任务号取名字的哈希，时间由起始时间按固定间隔推），测试会核对仓库里的文件与生成结果逐字节相同，所以改了真实夹具或生成脚本之后要重新生成。

- 发现数：`synth-findings-5`、`-20`、`-40`、`-60`。以 `apk-level` 为底，发现取自 `apk-level`、`apk-level-m4`、`apk-cicada-timeout`、`ipa-ish`、`macho-jq` 按标签去重后的前 N 条，重新编号。40 与 60 条里混了别的应用的发现，内容上说不通，只用来看排不排得开。
- 进行中的状态：`synth-queued`（第 3 位）、`synth-queued-next`（第 1 位）、`synth-running`（6 条）、`synth-running-empty`（还没有发现）。
- 提前收尾：`synth-budget-run`、`synth-budget-daily`、`synth-step-limit`、`synth-token-limit`；超时用真实的 `apk-cicada-timeout`。
- 内存不够：`synth-oom`（7 条后停下）、`synth-oom-empty`（没有发现）。
- 模型那一侧：`synth-key-rejected`、`synth-key-no-credit`（自带密钥）、`synth-platform-key-rejected`（平台密钥）、`synth-model-down`（4 条后连不上）。
- 没有结果：`synth-failed-internal`、`-key`、`-expired`、`-too-large`、`-unsafe`、`-inner-kind`。`error` 的文字逐字取自 `server/internal/worker` 与 `server/internal/dshrun`，后端改了文案这里要跟着改。
- 其他：`synth-taken-down`（已下架）、`synth-public`（别人看到的公开视图，没有文件名与密钥来源）、`synth-public-sources`（「只公开出处」的公开视图：`public_evidence` 为 `sources`，证据没有 `detail`）、`synth-limited`（四种「结果有限」各一条，说明文字是占位）。

上传时就被拒的情况（不认识的类型、认得但不分析、磁盘将满、按链接取文件失败）不产生任务，不在这里，由夹具服务按接口回放。

## 夹具服务

`fixtures/serve.ts` 是一个只读的假 api，只用 Node 自带的模块：`pnpm --dir web fixture-api --port 8080`，再让 web 的 `API_ORIGIN` 指向它（构建时就要带上）。

| 接口 | 行为 |
| --- | --- |
| `GET /api/jobs/{名字或任务号}` | 带属主令牌（`rea_owner` cookie 或 `Authorization: Bearer`，64 位十六进制，任意值）时原样返回夹具；不带时，完成且未下架的返回公开视图（没有文件名与密钥来源），其余 404 |
| `GET /api/jobs/{…}/events` | SSE，事件与真实 api 相同：`status`、`finding`（带 `id`，认 `Last-Event-ID`）、结束时 `done` |
| `GET /api/public` | 所有完成且未下架的夹具，按完成时间倒序；认 `limit`、`q`、`kind`；不分页 |
| `GET /api/mine` | 带令牌时列出全部属主视角的夹具，不带时为空 |
| `GET /api/queue`、`GET /api/formats` | `fixtures/api/` 里的两份响应，是用 `compose.yaml` 里 api 的参数起一个真实 api 抓下来的；`queued` 固定为 3 |
| 其他方法 | 405，服务是只读的 |

**会动的那个任务**叫 `live`：第一次连上它的事件流时开始计时，按 `--step-ms`（默认 400 毫秒）一格一格走——排队第 3、2、1 位 → 运行，`apk-level` 的 19 条发现逐条出现 → 完成。`GET /api/jobs/live` 返回当前这一格的状态。`POST /fixture/reset` 让它回到起点。

`--empty` 让公开列表、我的列表为空，排队数为 0，用来截空状态。运行中用 `POST /fixture/empty?on=1`（或 `on=0`）切换。

与真实 api 不一样的地方：同一个完成的夹具，属主看到的是它本来的可见性（多数是私有），匿名看到的却是公开视图——为了让广场和公开报告页有足够多的数据；没有上传、删除、重试、切换可见性；公开列表不分页；`q` 只匹配应用名与类型。

`src/lib/fixtures.test.ts` 核对每个文件的形状、类别与可信度的取值，以及不含属主信息。
