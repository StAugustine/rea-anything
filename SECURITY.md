# 安全策略

## 报告平台的安全漏洞

请用 GitHub 的私密漏洞报告：仓库页面 **Security → Report a vulnerability**，或直接打开
<https://github.com/wquguru/rea-anything/security/advisories/new>。只有维护者能看到内容。

**不要**为安全漏洞开公开 issue。

我们关心的问题举例：

- 沙箱逃逸，或让被分析的样本得以执行、联网到白名单之外；
- 读到别人的私有任务、原始文件或自带密钥；
- 绕过脱敏，让密钥或个人信息进入入库的结果；
- 绕过限流或费用上限，把平台密钥当免费代理用；
- 上传解析、解包中的路径穿越、资源耗尽。

请写清复现步骤和影响。能用开源样本或自己构造的最小样本复现最好；不要对在线站点上别人的数据做测试。

## 举报公开报告里的敏感内容

公开报告里出现了没被抹掉的密钥、令牌或个人信息时：

- 能只靠「报告链接 + 位置」说清楚的，用[举报模板](https://github.com/wquguru/rea-anything/issues/new?template=report.yml)开 issue。issue 是公开的，**不要把泄露的内容本身贴进去**。
- 必须贴出敏感内容才能说清楚的，走上面的私密报告。

处理流程见 [`docs/legal/report-process.md`](docs/legal/report-process.md)。

## 范围之外

本项目只做静态分析，不提供也不接受任何绕过授权、去除保护、生成补丁或规避检测的功能与请求。
