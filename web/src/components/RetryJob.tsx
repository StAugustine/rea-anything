"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";
import { retryErrorText, retryJob } from "@/lib/api";
import styles from "./job.module.css";
import { siteStyles } from "./Site";

export function RetryJob({ jobId }: { jobId: string }) {
  const router = useRouter();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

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
      <button type="button" className={siteStyles.buttonAccent} style={{ alignSelf: "flex-start" }} disabled={busy} onClick={() => void retry()}>
        {busy ? "正在重新排队…" : "再试一次"}
      </button>
      <span className={styles.darkText}>重试会重新排队，并计入今天的次数。</span>
      {error ? (
        <span className={styles.darkText} role="alert">
          {error}
        </span>
      ) : null}
    </>
  );
}
