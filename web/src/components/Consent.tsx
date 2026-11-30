"use client";

import Link from "next/link";
import { useEffect, useId, useRef, type ReactNode } from "react";
import { removalEmail, termsVersion } from "@/lib/publication";
import styles from "./consent.module.css";

type Clause = { key: string; title: string; body: ReactNode; icon: ReactNode };

const clauses: Clause[] = [
  {
    key: "rights",
    title: "有权分析",
    body: "只上传自研、开源或已获授权的应用，不含他人隐私数据。",
    icon: (
      <>
        <path d="M12 3l8 3v6c0 4.5-3.4 8.2-8 9-4.6-.8-8-4.5-8-9V6z" />
        <path d="M9 12l2 2 4-4" />
      </>
    ),
  },
  {
    key: "public",
    title: "完成即公开",
    body: (
      <>
        结果脱敏后公开在地图里，原始文件不公开、到期销毁；公开后删除请发邮件到{" "}
        <a className={styles.mail} href={`mailto:${removalEmail}`}>
          {removalEmail}
        </a>
        。
      </>
    ),
    icon: (
      <>
        <circle cx="12" cy="12" r="9" />
        <path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18" />
      </>
    ),
  },
  {
    key: "research",
    title: "仅供研究",
    body: "只做静态分析，不提供破解、去 DRM 或分发安装包；AI 结论可能有误，以代码证据为准。",
    icon: (
      <>
        <circle cx="11" cy="11" r="6" />
        <path d="M20 20l-4.5-4.5" />
      </>
    ),
  },
];

const nudgeFrames: Keyframe[] = [
  { transform: "translateX(0)" },
  { transform: "translateX(-6px)" },
  { transform: "translateX(5px)" },
  { transform: "translateX(-3px)" },
  { transform: "translateX(0)" },
];

export function Consent({ agreed, disabled, nudge, onChange }: { agreed: boolean; disabled: boolean; nudge: number; onChange: (agreed: boolean) => void }) {
  const id = useId();
  const card = useRef<HTMLDivElement>(null);
  const box = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (nudge === 0) return;
    box.current?.focus({ preventScroll: true });
    card.current?.scrollIntoView({ block: "nearest", behavior: "smooth" });
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    card.current?.animate(nudgeFrames, { duration: 420, easing: "cubic-bezier(0.3, 0.7, 0.4, 1)" });
  }, [nudge]);

  return (
    <div ref={card} className={styles.card} data-agreed={agreed} data-nudged={nudge > 0 && !agreed}>
      <label className={styles.head} htmlFor={id}>
        <input ref={box} id={id} className={styles.input} type="checkbox" checked={agreed} disabled={disabled} onChange={(event) => onChange(event.currentTarget.checked)} aria-describedby={`${id}-clauses`} />
        <span aria-hidden="true" className={styles.box}>
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3.2" strokeLinecap="round" strokeLinejoin="round">
            <path className={styles.tick} d="M5 12.5l4.5 4.5L19 7.5" />
          </svg>
        </span>
        <span className={styles.statement}>
          我已阅读并同意{" "}
          <Link className={styles.doc} href="/terms" target="_blank" rel="noopener">
            使用条款
          </Link>{" "}
          与{" "}
          <Link className={styles.doc} href="/privacy" target="_blank" rel="noopener">
            隐私说明
          </Link>
          ，并确认以下三点
        </span>
        <span aria-hidden="true" className={styles.stamp}>
          已签署
        </span>
      </label>

      <ol id={`${id}-clauses`} className={styles.clauses}>
        {clauses.map((clause, index) => (
          <li key={clause.key} className={styles.clause} style={{ transitionDelay: agreed ? `${80 + index * 90}ms` : "0ms" }}>
            <svg aria-hidden="true" className={styles.clauseIcon} width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
              {clause.icon}
            </svg>
            <span className={styles.clauseText}>
              <span className={styles.clauseTitle}>{clause.title}</span>
              <span className={styles.clauseBody}>{clause.body}</span>
            </span>
          </li>
        ))}
      </ol>

      <div className={styles.foot}>
        <span>条款版本 {termsVersion}</span>
        <span className={styles.footState} aria-live="polite">
          {agreed ? "已确认，可以上传" : "勾选后解锁上传"}
        </span>
      </div>
    </div>
  );
}
