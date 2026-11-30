"use client";

import { useRouter } from "next/navigation";
import { useId, useState } from "react";
import { retryErrorText, retryJob } from "@/lib/api";
import { KeySignup } from "./KeySignup";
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
        使用自己的 ZenMux 密钥重试，不消耗平台额度，无需重新上传。密钥仅用于本次分析，用完即焚。
      </label>
      <input id={fieldId} type="password" autoComplete="off" spellCheck={false} value={modelKey} onChange={(event) => setModelKey(event.target.value)} />
      <KeySignup />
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
