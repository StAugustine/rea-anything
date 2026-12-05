"use client";

import { useId, useState } from "react";
import { attachErrorText, attachKey } from "@/lib/api";
import { ownKeyOffer } from "@/lib/queue-view";
import { KeySignup } from "./KeySignup";
import styles from "./queue.module.css";

export function AttachKey({ jobId, waitSeconds, ownKeyWaitSeconds, lead }: { jobId: string; waitSeconds: number; ownKeyWaitSeconds: number | undefined; lead?: string }) {
  const fieldId = useId();
  const [modelKey, setModelKey] = useState("");
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);
  const [error, setError] = useState("");

  async function submit() {
    setBusy(true);
    setError("");
    try {
      await attachKey(jobId, modelKey.trim());
      setModelKey("");
      setDone(true);
    } catch (failure) {
      setError(attachErrorText(failure));
    } finally {
      setBusy(false);
    }
  }

  if (done) {
    return (
      <section className={styles.card}>
        <h2 className={styles.cardTitle}>已切换至你的密钥</h2>
        <p className={styles.cardText} role="status">
          本次分析不再消耗平台免费额度，排队顺序与预估时间将按新通道更新。密钥仅用于本次分析，用完即焚。
        </p>
      </section>
    );
  }

  return (
    <section className={styles.card}>
      <h2 className={styles.cardTitle}>{lead ?? "使用我的密钥"}</h2>
      <p className={styles.cardText}>切换为你的 ZenMux 密钥后，不消耗平台免费额度，额度耗尽亦可正常启动。{lead ? "走自带密钥通道，不受平台状态影响。" : ownKeyOffer(waitSeconds, ownKeyWaitSeconds)}</p>
      <div className={styles.keyField}>
        <label htmlFor={fieldId}>ZenMux 密钥</label>
        <input id={fieldId} type="password" autoComplete="off" spellCheck={false} value={modelKey} onChange={(event) => setModelKey(event.target.value)} />
        <KeySignup />
      </div>
      <div className={styles.actions}>
        <button type="button" className={styles.outline} disabled={busy || modelKey.trim() === ""} onClick={() => void submit()}>
          {busy ? "正在提交…" : "换成我的密钥"}
        </button>
      </div>
      {error ? (
        <p className={styles.error} role="alert">
          {error}
        </p>
      ) : null}
    </section>
  );
}
