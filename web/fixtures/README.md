# 界面夹具

界面任务（M16 起）不调模型，全部用这里的数据。每个文件是 `GET /api/jobs/{id}` 的属主视角响应，来自真实运行，入库前已经过后端脱敏；这里没有未脱敏的副本。

## 怎么来的

两条路，出来的都是真实 api 的响应：

- `REA_E2E_SAVE_DIR=<目录> tools/e2e-formats.sh --only <kind>`：验收脚本在删掉任务之前把任务详情存一份（M16 补齐 ELF、PE、.NET、jar、IPA、deb 用的是这条），再用 `jq --sort-keys .` 排好键放进来。
- `tools/export-fixture.sh <app.db> <任务号>=<名字> …`：给数据库做一份在线快照，在快照上把属主换成一枚当场生成的令牌，起一个真实的 api 读出任务详情，按键排序后写到 `web/fixtures/jobs/`。原库不动；令牌与快照用完即删。形状出自 api 本身，不是手写的。

提交前对本目录跑 gitleaks，并核对 `tools/derive planted-asar -values` 列出的假密钥一个都不在里面。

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

`src/lib/fixtures.test.ts` 核对每个文件的形状、类别与可信度的取值，以及不含属主信息。
