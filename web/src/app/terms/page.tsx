import type { Metadata } from "next";
import { Header, SiteNav } from "@/components/Site";
import { SiteFooter } from "@/components/SiteFooter";
import styles from "@/components/pages.module.css";
import { retentionText } from "@/lib/format";
import { loadFormats } from "@/lib/server-api";

export const metadata: Metadata = { title: "使用条款" };

export default async function TermsPage() {
  const retention = retentionText((await loadFormats()).uploadTtlSeconds);
  return (
    <div>
      <Header>
        <SiteNav />
      </Header>
      <main className={styles.prose}>
        <h1>使用条款（草案）</h1>
        <p>这是上线前的草案，正式文本以后续公布的版本为准。</p>
        <h2>这个服务做什么</h2>
        <p>你上传一个应用（安装包或可执行文件），我们在隔离的沙箱里对它做静态分析，生成一张说明它结构、连接和权限的地图。我们不运行、不调试你上传的文件。</p>
        <h2>你可以上传什么</h2>
        <p>只上传你有权分析的应用：你自己开发的、开源的，或者你已获得授权的。请不要上传包含他人隐私数据的文件。</p>
        <h2>我们不做什么</h2>
        <p>不提供授权或付费校验的绕过方法，不去除版权保护，不生成注册机或补丁，不帮助恶意软件躲避检测。</p>
        <h2>文件和结果怎么保存</h2>
        <p>原始文件只有你和分析沙箱能访问，{retention}自动删除，永不公开分发。分析结果默认只有你能看；入库之前会自动抹掉识别出的密钥、令牌、私钥、证书、邮箱和手机号；程序里写的网络地址（包括内网地址）照原样保留，方便研究它连向哪里。只有你主动选择公开，别人才能看到。</p>
        <h2>结果的可靠性</h2>
        <p>地图和报告由程序与语言模型自动生成，可能有遗漏或错误，仅供学习与安全研究参考，不构成任何安全结论或法律意见。</p>
        <h2 id="report">举报与下架</h2>
        <p>如果一份公开的报告包含不该公开的信息或侵犯了你的权益，可以从报告页底部的链接到 GitHub 举报（那里是公开的，不要粘贴敏感内容本身）。我们核实后会下架，被下架的报告不能再次公开。</p>
      </main>
      <SiteFooter />
    </div>
  );
}
