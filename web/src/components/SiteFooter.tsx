import Link from "next/link";
import { retentionText } from "@/lib/format";
import { repositoryOf } from "@/lib/report-link";
import { loadFormats } from "@/lib/server-api";
import styles from "./footer.module.css";

const engines = [
  { label: "rea", href: "https://github.com/morluto/rea" },
  { label: "Ghidra", href: "https://github.com/NationalSecurityAgency/ghidra" },
  { label: "JADX", href: "https://github.com/skylot/jadx" },
] as const;

const reportMailto = `mailto:hello@wqu.guru?subject=${encodeURIComponent("举报内容")}`;

export async function SiteFooter() {
  const { uploadTtlSeconds } = await loadFormats();
  const retention = retentionText(uploadTtlSeconds);
  const repository = repositoryOf(process.env.REPORT_URL);
  return (
    <footer className={styles.footer}>
      <div className={styles.inner}>
        <ul className={styles.facts}>
          <li className={styles.fact}>
            <svg aria-hidden="true" className={styles.factIcon} width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round">
              <path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z" />
              <circle cx="12" cy="12" r="3" />
            </svg>
            <span className={styles.factText}>
              <span className={styles.factTitle}>读懂代码</span>
              <span className={styles.factBody}>静态读取代码与清单，每个结论都标明出处。</span>
            </span>
          </li>
          <li className={styles.fact}>
            <svg aria-hidden="true" className={styles.factIcon} width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round">
              <circle cx="12" cy="12" r="9" />
              <path d="M12 7v5l3 2" />
            </svg>
            <span className={styles.factText}>
              <span className={styles.factTitle}>{retention}删除</span>
              <span className={styles.factBody}>原始文件仅本人与沙箱可见，到期自动销毁。</span>
            </span>
          </li>
          <li className={styles.fact}>
            <svg aria-hidden="true" className={styles.factIcon} width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round">
              <circle cx="12" cy="12" r="9" />
              <path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18" />
            </svg>
            <span className={styles.factText}>
              <span className={styles.factTitle}>结果公开</span>
              <span className={styles.factBody}>分析完成即公开；需要删除可发邮件联系。</span>
            </span>
          </li>
          <li className={styles.fact}>
            <svg aria-hidden="true" className={styles.factIcon} width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round">
              <path d="M4 7h16M4 12h10M4 17h6" />
              <path d="M17 15l4 4M21 15l-4 4" />
            </svg>
            <span className={styles.factText}>
              <span className={styles.factTitle}>入库前脱敏</span>
              <span className={styles.factBody}>服务端自动隐去密钥、令牌、邮箱与手机号。</span>
            </span>
          </li>
        </ul>

        <div className={styles.columns}>
          <div className={styles.brand}>
            <Link href="/" className={styles.brandLogo} aria-label="rea anything 首页">
              rea
              <span className={styles.brandDot} aria-hidden="true" />
            </Link>
            <span className={styles.brandLine}>每个应用，都是一张地图。看清架构、外联与权限，每条结论都有据可查。</span>
            <Link href="/#upload" className={styles.brandButton}>
              分析一个应用
            </Link>
          </div>
          <nav aria-label="产品" className={styles.group}>
            <span className={styles.groupTitle}>产品</span>
            <Link href="/maps">公开地图</Link>
            <Link href="/mine">我的地图</Link>
            <Link href="/#how">怎么运作</Link>
          </nav>
          <nav aria-label="规则" className={styles.group}>
            <span className={styles.groupTitle}>规则</span>
            <Link href="/terms">使用条款</Link>
            <Link href="/privacy">隐私说明</Link>
            <Link href="/formats">支持的格式</Link>
            <a href={reportMailto}>举报与下架</a>
          </nav>
          <nav aria-label="引擎" className={styles.group}>
            <span className={styles.groupTitle}>引擎</span>
            {engines.map((engine) => (
              <a key={engine.label} href={engine.href} target="_blank" rel="noopener noreferrer">
                {engine.label}
              </a>
            ))}
            {repository ? (
              <a href={repository.toString()} target="_blank" rel="noopener noreferrer">
                本站源代码
              </a>
            ) : null}
            <span className={styles.groupNote}>模型：DeepSeek V4.1 Flash</span>
          </nav>
        </div>

        <div className={styles.legal}>
          <span>© {new Date().getUTCFullYear()} rea anything</span>
          <span className={styles.legalLinks}>
            <Link href="/terms">使用条款</Link>
            <Link href="/privacy">隐私说明</Link>
            <a href={reportMailto}>举报内容</a>
          </span>
        </div>
      </div>
      <div aria-hidden="true" className={styles.mark}>
        rea<span className={styles.markDot}>.</span>
      </div>
    </footer>
  );
}
