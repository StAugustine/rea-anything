"use client";

import { useRouter } from "next/navigation";
import { useId, useState } from "react";
import { retryErrorText, retryJob } from "@/lib/api";
import styles from "./workbench.module.css";

export function RetryJob({ jobId }: { jobId: string }) {
  const router = useRouter();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const noteId = useId();

  async function retry() {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      const next = await retryJob(jobId);
      router.push(`/jobs/${next}`);
    } catch (failure) {
      setError(retryErrorText(failure));
      setBusy(false);
    }
  }

  return (
    <>
      <button type="button" className={styles.outline} disabled={busy} aria-describedby={noteId} onClick={() => void retry()}>
        {busy ? "正在重新排队…" : "再试一次"}
      </button>
      <span className={styles.note} id={noteId}>
        重试将重新排队，并计入今日额度。
      </span>
      {error ? (
        <span className={styles.note} role="alert">
          {error}
        </span>
      ) : null}
    </>
  );
}
