import type { Metadata } from "next";
import Link from "next/link";
import { Header, SiteNav } from "@/components/Site";
import { SiteFooter } from "@/components/SiteFooter";
import styles from "@/components/pages.module.css";
import { retentionText } from "@/lib/format";
import { termsVersion } from "@/lib/publication";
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
        <h1>使用条款</h1>
        <p className={styles.revision}>版本 {termsVersion} · 上传前需勾选同意本页与隐私说明</p>
        <p>本站是个人维护的开源项目，仅供学习与安全研究参考。使用本站即表示你同意以下条款。</p>
        <h2>服务内容</h2>
        <p>你上传应用安装包或可执行文件后，我们在隔离沙箱中对其进行静态分析，生成涵盖架构、外联与权限的图谱。我们不运行、不调试任何上传文件。</p>
        <h2>上传限制</h2>
        <p>请仅上传你有权分析的应用（自研、开源或已获授权），勿上传包含他人隐私数据的文件。你也可以给一个 https 下载链接，由服务器代为取回，取回的文件与直接上传的一样处理；链接本身不保存、不写进日志。</p>
        <h2>禁止用途</h2>
        <p>不提供授权或付费校验绕过、DRM 去除、注册机或补丁生成，也不协助恶意软件免杀。</p>
        <h2>数据保留与脱敏</h2>
        <p>原始文件仅本人与沙箱可见，{retention}自动销毁，永不对外分发。分析可能在我们自己的另一台隔离机器上进行：分析顺利结束时那里的副本随即删除，没有顺利结束的暂留供重试，最晚与服务器上的文件同时删除。</p>
        <p>分析结果在分析完成后直接公开：任何人都能通过链接查看，并展示在公开地图里。开始分析前你需要确认知晓这一点，不确认就不会开始分析。入库前服务端自动隐去密钥、令牌、私钥、证书、邮箱、手机号与链接里的账号密码，程序内的网络地址（含内网地址）原样保留。自动脱敏可能有遗漏；不希望结果公开的文件请不要提交。</p>
        <h2>结果免责</h2>
        <p>图谱与报告由程序与语言模型自动生成，可能存在遗漏或误判，仅供学习与安全研究参考，不构成任何安全结论或法律意见。</p>
        <h2 id="report">删除、举报与下架</h2>
        <p>还没公开的任务（排队中、失败、提前结束）你可以自己取消或删除。已经公开的报告不能自己删除，请发邮件到 <a href="mailto:hello@wqu.guru">hello@wqu.guru</a> 并附上报告链接。</p>
        <p>若公开报告包含不当信息或侵犯你的权益，发邮件到 <a href="mailto:hello@wqu.guru">hello@wqu.guru</a> 举报（报告页底部的「举报这份报告」会帮你填好报告链接），写明理由、你与该应用的关系和问题所在的位置。举报不公开，权属证明等材料也可以一并附上。一般在 2 个工作日内处理。</p>
        <p>下架按文件生效：该文件的所有报告不再公开，排队中的分析直接结束，正在进行的分析结束后也不公开；此后任何人再提交同一文件都会被拒绝，被拒的文件当场删除。认为下架有误的，可发邮件申诉，复核通过后恢复公开并重新接受该文件。</p>
        <h2>服务按现状提供</h2>
        <p>本站免费提供，不保证可用性与结果的正确性，可能随时调整或停止。因使用本站产生的损失，在法律允许的范围内我们不承担责任。</p>
        <h2>联系</h2>
        <p>
          <a href="mailto:hello@wqu.guru">hello@wqu.guru</a>。数据如何处理见<Link href="/privacy">隐私说明</Link>。
        </p>
      </main>
      <SiteFooter />
    </div>
  );
}
