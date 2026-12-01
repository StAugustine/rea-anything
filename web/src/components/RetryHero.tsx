"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useId, useState, type FormEvent } from "react";
import { retryErrorText, retryJob } from "@/lib/api";
import { keptForText, urgent, type RetryOffer } from "@/lib/retry-offer";
import type { StateCard } from "@/lib/state-card";
import { KeySignup } from "./KeySignup";
import styles from "./retry-hero.module.css";

const tickMs = 30_000;
const ring = 2 * Math.PI * 46;
const reached = 0.74;

function useNow(): number | undefined {
  const [now, setNow] = useState<number>();
  useEffect(() => {
    const tick = () => setNow(Date.now());
    tick();
    const timer = window.setInterval(tick, tickMs);
    return () => window.clearInterval(timer);
  }, []);
  return now;
}

function Orbit({ kept }: { kept: number }) {
  return (
    <div className={styles.orbit} aria-hidden="true">
      <svg viewBox="0 0 120 120" className={styles.orbitArt}>
        <defs>
          <radialGradient id="retry-spark" cx="50%" cy="50%" r="50%">
            <stop offset="0%" stopColor="var(--accent-hover)" stopOpacity="0.9" />
            <stop offset="100%" stopColor="var(--accent)" stopOpacity="0" />
          </radialGradient>
        </defs>
        <circle cx="60" cy="60" r="46" className={styles.track} />
        <g className={styles.turn}>
          <circle cx="60" cy="60" r="46" className={styles.arc} style={{ strokeDasharray: `${ring * reached} ${ring}` }} />
          <circle cx="60" cy="60" r="46" className={styles.mend} style={{ strokeDasharray: `0 ${ring * reached} ${ring * (1 - reached)} ${ring}` }} />
          <g className={styles.spark} style={{ transform: `rotate(${reached * 360}deg)` }}>
            <circle cx="106" cy="60" r="11" fill="url(#retry-spark)" className={styles.glow} />
            <circle cx="106" cy="60" r="3.2" className={styles.sparkDot} />
          </g>
        </g>
      </svg>
      {kept > 0 ? (
        <span className={styles.orbitWords}>
          <span className={styles.orbitCount}>{kept}</span>
          <span className={styles.orbitUnit}>条已保留</span>
        </span>
      ) : (
        <span className={styles.orbitWords}>
          <svg className={styles.orbitGlyph} width="30" height="30" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
            <path d="M20 12a8 8 0 1 1-2.34-5.66" />
            <path d="M20 4v5h-5" />
          </svg>
        </span>
      )}
    </div>
  );
}

export function RetryHero({ jobId, card, offer, gapsHref }: { jobId: string; card: StateCard; offer: RetryOffer; gapsHref?: string | undefined }) {
  const router = useRouter();
  const now = useNow();
  const titleId = useId();
  const keyId = useId();
  const [keyOpen, setKeyOpen] = useState(!offer.platform);
  const [modelKey, setModelKey] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const left = offer.expiresAt === undefined || now === undefined ? undefined : offer.expiresAt - now;
  const expired = left !== undefined && left <= 0;
  const hurry = left !== undefined && urgent(left);

  async function retry(withKey: string) {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      const next = await retryJob(jobId, withKey);
      router.push(`/jobs/${next}`);
    } catch (failure) {
      setError(retryErrorText(failure));
      setBusy(false);
    }
  }

  function submitKey(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (modelKey.trim() !== "") void retry(modelKey.trim());
  }

  const state = busy ? "busy" : expired ? "expired" : "ready";
  return (
    <section className={styles.hero} data-state={state} aria-labelledby={titleId}>
      <span className={styles.edge} aria-hidden="true" />
      <Orbit kept={offer.kept} />
      <div className={styles.words}>
        <span className={styles.eyebrow}>
          <span className={styles.dot} aria-hidden="true" />
          {card.label} · {expired ? "原文件已删除" : "可直接重跑"}
        </span>
        <h2 className={styles.title} id={titleId}>
          {expired ? "原文件已到期删除，需要重新上传。" : offer.platform ? "原文件还在，无需重新上传，一键重新分析。" : "原文件还在，换用自己的密钥即可重跑。"}
        </h2>
      </div>
      <div className={styles.detail}>
        <p className={styles.body}>{card.title}{card.body}</p>
        <ul className={styles.facts}>
          {left !== undefined && !expired ? (
            <li className={hurry ? styles.factHurry : styles.fact}>
              <svg aria-hidden="true" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                <circle cx="12" cy="12" r="9" />
                <path d="M12 7v5l3 2" />
              </svg>
              <span>
                原文件还保留 <strong className={styles.factStrong}>{keptForText(left)}</strong>，到期自动删除
              </span>
            </li>
          ) : null}
          {offer.kept > 0 ? <li className={styles.fact}>重跑会另起一次分析，本页 {offer.kept} 条发现保持不变</li> : null}
          {gapsHref && offer.kept > 0 ? (
            <li className={styles.fact}>
              <a className={styles.factLink} href={gapsHref}>
                查看未覆盖范围 ↓
              </a>
            </li>
          ) : null}
        </ul>
      </div>
      <div className={styles.actions}>
        {expired ? (
          <Link href="/#upload" className={styles.go}>
            重新上传
          </Link>
        ) : (
          <>
            {offer.platform ? (
              <button type="button" className={styles.go} disabled={busy} onClick={() => void retry("")}>
                <svg aria-hidden="true" className={styles.goIcon} width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">
                  <path d="M20 12a8 8 0 1 1-2.34-5.66" />
                  <path d="M20 4v5h-5" />
                </svg>
                {busy && !keyOpen ? "正在重新排队…" : "重新分析"}
              </button>
            ) : null}
            {offer.platform ? <span className={styles.quota}>使用平台额度，计入今日次数</span> : null}
            {keyOpen ? (
              <form className={styles.keyForm} onSubmit={submitKey}>
                <label htmlFor={keyId} className={styles.keyLabel}>
                  {offer.platform ? "或用自己的 ZenMux 密钥，不占平台额度：" : "用自己的 ZenMux 密钥重跑，不占平台额度："}
                </label>
                <span className={styles.keyRow}>
                  <input id={keyId} className={styles.keyInput} type="password" autoComplete="off" spellCheck={false} placeholder="sk-…" value={modelKey} onChange={(event) => setModelKey(event.target.value)} />
                  <button type="submit" className={offer.platform ? styles.keyGo : styles.go} disabled={busy || modelKey.trim() === ""}>
                    {busy && keyOpen ? "排队中…" : "用我的密钥重跑"}
                  </button>
                </span>
                <span className={styles.keyNote}>
                  密钥只用于这一次分析，用完即焚。 <KeySignup />
                </span>
              </form>
            ) : (
              <button type="button" className={styles.alt} onClick={() => setKeyOpen(true)}>
                改用我的密钥 →
              </button>
            )}
          </>
        )}
        {error ? (
          <span className={styles.error} role="alert">
            {error}
          </span>
        ) : null}
      </div>
    </section>
  );
}
