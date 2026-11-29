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

function issuesOf(repository: URL | undefined): string | undefined {
  return repository ? `${repository.toString().replace(/\/+$/, "")}/issues/new/choose` : undefined;
}

export async function SiteFooter() {
  const { uploadTtlSeconds } = await loadFormats();
  const retention = retentionText(uploadTtlSeconds);
  const repository = repositoryOf(process.env.REPORT_URL);
  const issues = issuesOf(repository);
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
              <span className={styles.factTitle}>只读，不运行</span>
              <span className={styles.factBody}>只做静态分析，安装包从不被执行。</span>
            </span>
          </li>
          <li className={styles.fact}>
            <svg aria-hidden="true" className={styles.factIcon} width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round">
              <circle cx="12" cy="12" r="9" />
              <path d="M12 7v5l3 2" />
            </svg>
            <span className={styles.factText}>
              <span className={styles.factTitle}>{retention}删除</span>
              <span className={styles.factBody}>原始文件只有你和沙箱能访问，到期自动删除。</span>
            </span>
          </li>
          <li className={styles.fact}>
            <svg aria-hidden="true" className={styles.factIcon} width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round">
              <rect x="5" y="11" width="14" height="9" rx="2" />
              <path d="M8 11V8a4 4 0 0 1 8 0v3" />
            </svg>
            <span className={styles.factText}>
              <span className={styles.factTitle}>默认私有</span>
              <span className={styles.factBody}>公开需要你主动选择，随时可以撤回。</span>
            </span>
          </li>
          <li className={styles.fact}>
            <svg aria-hidden="true" className={styles.factIcon} width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round">
              <path d="M4 7h16M4 12h10M4 17h6" />
              <path d="M17 15l4 4M21 15l-4 4" />
            </svg>
            <span className={styles.factText}>
              <span className={styles.factTitle}>入库前脱敏</span>
              <span className={styles.factBody}>密钥、令牌、内网地址、邮箱和手机号按规则在服务端隐去。</span>
            </span>
          </li>
        </ul>

        <div className={styles.columns}>
          <div className={styles.brand}>
            <Link href="/" className={styles.brandLogo} aria-label="rea anything 首页">
              rea
              <span className={styles.brandDot} aria-hidden="true" />
            </Link>
            <span className={styles.brandLine}>每个应用，都是一张地图。看它怎么搭的、连了谁，每条结论都带着出处。</span>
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
            <Link href="/formats">支持的格式</Link>
            {issues ? (
              <a href={issues} target="_blank" rel="noopener noreferrer">
                举报与下架（GitHub）
              </a>
            ) : (
              <Link href="/terms#report">举报与下架</Link>
            )}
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

        <p className={styles.caution}>
          <svg aria-hidden="true" className={styles.cautionIcon} width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
            <path d="M12 3l10 18H2z" />
            <path d="M12 10v5M12 18v.5" />
          </svg>
          <span>仅供学习与安全研究参考。rea anything 不提供破解、绕过授权或付费校验、去除 DRM、生成注册机或补丁等功能，也不分发任何安装包。结果由模型自动生成，可能有误，请以证据为准。</span>
        </p>

        <div className={styles.legal}>
          <span>© {new Date().getUTCFullYear()} [运营主体] · 联系 [联系邮箱]</span>
          <span className={styles.legalLinks}>
            <Link href="/terms">使用条款</Link>
            {issues ? (
              <a href={issues} target="_blank" rel="noopener noreferrer">
                举报内容
              </a>
            ) : (
              <Link href="/terms#report">举报内容</Link>
            )}
          </span>
        </div>
      </div>
      <div aria-hidden="true" className={styles.mark}>
        rea<span className={styles.markDot}>.</span>
      </div>
    </footer>
  );
}
