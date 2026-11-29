"use client";

import { useRouter } from "next/navigation";
import { useId, useState } from "react";
import { retryErrorText, retryJob } from "@/lib/api";
import styles from "./workbench.module.css";

export function RetryWithKey({ jobId }: { jobId: string }) {
  const router = useRouter();
  const fieldId = useId();
  const [modelKey, setModelKey] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function retry() {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      const next = await retryJob(jobId, modelKey.trim());
      router.push(`/jobs/${next}`);
    } catch (failure) {
      setError(retryErrorText(failure));
      setBusy(false);
    }
  }

  return (
    <span className={styles.keyRetry}>
      <label htmlFor={fieldId} className={styles.note}>
        用自己的 ZenMux 密钥再试一次，不占平台额度，不用重新上传。密钥只在这次分析里用，用完即删。
      </label>
      <input id={fieldId} type="password" autoComplete="off" spellCheck={false} value={modelKey} onChange={(event) => setModelKey(event.target.value)} />
      <button type="button" className={styles.outline} disabled={busy || modelKey.trim() === ""} onClick={() => void retry()}>
        {busy ? "正在重新排队…" : "用我的密钥重试"}
      </button>
      {error ? (
        <span className={styles.note} role="alert">
          {error}
        </span>
      ) : null}
    </span>
  );
}
