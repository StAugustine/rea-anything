"use client";

import { useId, useState } from "react";
import { attachErrorText, attachKey } from "@/lib/api";
import { ownKeyOffer } from "@/lib/queue-view";
import styles from "./queue.module.css";

export function AttachKey({ jobId, waitSeconds, ownKeyWaitSeconds }: { jobId: string; waitSeconds: number; ownKeyWaitSeconds: number | undefined }) {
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
        <h2 className={styles.cardTitle}>已换成你的密钥</h2>
        <p className={styles.cardText} role="status">
          这次分析不再占平台的免费额度，额度用完也会照常开始。排队位置与等待时间会按新的通道更新。密钥只在这次分析里用，用完即删。
        </p>
      </section>
    );
  }

  return (
    <section className={styles.card}>
      <h2 className={styles.cardTitle}>用我的密钥</h2>
      <p className={styles.cardText}>换成你自己的 ZenMux 密钥后，这次分析不占平台的免费额度，额度用完也会照常开始。{ownKeyOffer(waitSeconds, ownKeyWaitSeconds)}</p>
      <div className={styles.keyField}>
        <label htmlFor={fieldId}>ZenMux 密钥</label>
        <input id={fieldId} type="password" autoComplete="off" spellCheck={false} value={modelKey} onChange={(event) => setModelKey(event.target.value)} />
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
