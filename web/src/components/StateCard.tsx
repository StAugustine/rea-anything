"use client";

import Link from "next/link";
import { useState } from "react";
import type { CardAction, StateCard as Card } from "@/lib/state-card";
import { RetryJob } from "./RetryJob";
import { RetryWithKey } from "./RetryWithKey";
import styles from "./workbench.module.css";

function CopyLink() {
  const [copied, setCopied] = useState<"" | "done" | "failed">("");
  async function copy() {
    try {
      await navigator.clipboard.writeText(window.location.href);
      setCopied("done");
    } catch {
      setCopied("failed");
    }
  }
  return (
    <>
      <button type="button" className={styles.outline} onClick={() => void copy()}>
        复制链接
      </button>
      <span className={styles.note} role="status">
        {copied === "done" ? "已复制" : copied === "failed" ? "复制失败，请手动复制地址栏链接" : ""}
      </span>
    </>
  );
}

function Action({ action, card, jobId, mine }: { action: CardAction; card: Card; jobId: string; mine: boolean }) {
  switch (action) {
    case "report":
      return (
        <Link href={`/jobs/${jobId}#summary`} className={styles.primary}>
          {card.tone !== "done" ? "查看已有结果" : "查看结论"}
        </Link>
      );
    case "retry":
      return mine ? <RetryJob jobId={jobId} /> : null;
    case "retry_key":
      return mine ? <RetryWithKey jobId={jobId} /> : null;
    case "upload":
      return (
        <Link href="/#upload" className={styles.outlineLink}>
          返回首页重新上传
        </Link>
      );
    case "formats":
      return (
        <Link href="/formats" className={styles.outlineLink}>
          查看支持格式
        </Link>
      );
    case "takedown":
      return (
        <Link href="/terms#report" className={styles.outlineLink}>
          了解下架与申诉
        </Link>
      );
    case "copy":
      return <CopyLink />;
  }
}

export function StateCard({ card, jobId, mine, inPlace = false }: { card: Card; jobId: string; mine: boolean; inPlace?: boolean }) {
  const actions = card.actions.filter((action) => (mine || (action !== "retry" && action !== "retry_key")) && !(inPlace && action === "report"));
  return (
    <section className={`${styles.stateCard} ${styles[`state_${card.tone}`]}`} aria-label="状态">
      <div aria-live="polite" className={styles.stateWords}>
        <span className={styles.stateLabel}>
          <span className={`${styles.stateDot} ${styles[`dot_${card.tone}`]}`} aria-hidden="true" />
          {card.label}
        </span>
        <h2 className={styles.stateTitle}>{card.title}</h2>
        <p className={styles.stateBody}>{card.body}</p>
      </div>
      {actions.length > 0 ? (
        <div className={styles.stateActions}>
          {actions.map((action) => (
            <Action key={action} action={action} card={card} jobId={jobId} mine={mine} />
          ))}
        </div>
      ) : null}
    </section>
  );
}
