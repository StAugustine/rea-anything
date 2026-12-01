import type { Metadata } from "next";
import Link from "next/link";
import { Header, SiteNav } from "@/components/Site";
import { SiteFooter } from "@/components/SiteFooter";
import styles from "@/components/pages.module.css";
import { retentionText } from "@/lib/format";
import { termsVersion } from "@/lib/publication";
import { loadFormats } from "@/lib/server-api";

export const metadata: Metadata = { title: "隐私说明" };

export default async function PrivacyPage() {
  const retention = retentionText((await loadFormats()).uploadTtlSeconds);
  return (
    <div>
      <Header>
        <SiteNav />
      </Header>
      <main className={styles.prose}>
        <h1>隐私说明</h1>
        <p className={styles.revision}>版本 {termsVersion} · 上传前需勾选同意本页与使用条款</p>
        <p>本站没有账号，不要求你提供姓名、邮箱或手机号。下面是我们实际会处理的数据。</p>
        <h2>你上传的文件</h2>
        <p>只用于在隔离沙箱里做静态分析，只有你和沙箱能访问；分析完成即删除，没有完成的{retention}自动删除（在此之前可以重试），不会公开、不提供下载。按链接取文件时，链接本身不保存，也不写进日志。部分分析在我们自己的另一台隔离机器上进行，那里的副本同样分析顺利结束即删除，没有顺利结束的暂留供重试，最晚与服务器上的文件同时删除。</p>
        <h2>分析结果</h2>
        <p>分析完成后直接公开，任何人都能看到，也会出现在公开地图里；开始分析前会请你确认。入库前服务端会隐去密钥、令牌、私钥、证书、邮箱、手机号与链接里的账号密码；程序里写的网络地址照原样保留。排队中、失败或提前结束的任务不公开，你可以在页面上自己取消或删除；已公开的结果想删除，发邮件到 <a href="mailto:hello@wqu.guru">hello@wqu.guru</a> 并附上报告链接。结果不会自动过期。公开页面可能被搜索引擎收录或被他人转发，删除后我们无法撤回这些副本。</p>
        <h2>属主令牌</h2>
        <p>浏览器里的一个 Cookie（rea_owner），用来认出哪些分析是你的，不用于跟踪，也没有任何第三方统计或广告脚本。清掉它就再也无法以属主身份访问之前的分析。</p>
        <h2>自带密钥</h2>
        <p>如果你填了自己的模型密钥，它只在本次分析期间加密保存，任务开始后即删除，不会写进日志、结果或错误信息。</p>
        <h2>IP 地址</h2>
        <p>只用于限流，防止免费额度被刷，限流记录最多保留 24 小时。网站入口不记录访问日志。</p>
        <h2>第三方</h2>
        <p>服务器由 Contabo（德国）托管；分析时，样本里的代码片段会发给模型服务（经 ZenMux 调用 DeepSeek）；网站证书由 Let&apos;s Encrypt 签发，它不接触访客数据。本站没有使用 CDN。</p>
        <h2>举报与下架</h2>
        <p>举报、申诉与删除请求都通过邮件提交，不公开，只用于处理这件事。被下架的文件我们只保留它的 sha256，用来拒绝同一文件再次被分析，被拒的文件当场删除。</p>
        <h2>备份</h2>
        <p>数据库每小时在本机做一次加密备份，保留约两天；你删除或被下架的内容会随备份周期一起过期。</p>
        <h2>你的权利与联系</h2>
        <p>
          想查看、删除你的数据，或对处理方式有疑问，发邮件到 <a href="mailto:hello@wqu.guru">hello@wqu.guru</a>。由于没有账号，我们只能通过分析链接和浏览器令牌确认你是属主。另见<Link href="/terms">使用条款</Link>。
        </p>
      </main>
      <SiteFooter />
    </div>
  );
}
