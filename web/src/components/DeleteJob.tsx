"use client";

import { useState } from "react";
import { ApiError, deleteJob } from "@/lib/api";
import styles from "./site.module.css";

export function deleteErrorText(error: unknown): string {
  if (error instanceof ApiError && error.status === 409) return "分析进行中，完成后方可删除。";
  if (error instanceof ApiError && error.status === 404) return "该地图已不存在，请刷新查看。";
  return "删除失败，请稍后重试。";
}

export function DeleteJob({ jobId, name, onDeleted }: { jobId: string; name: string; onDeleted: () => void }) {
  const [state, setState] = useState<"idle" | "confirm" | "deleting">("idle");
  const [error, setError] = useState("");

  async function remove() {
    setState("deleting");
    setError("");
    try {
      await deleteJob(jobId);
      onDeleted();
    } catch (failure) {
      setError(deleteErrorText(failure));
      setState("idle");
    }
  }

  if (state === "idle") {
    return (
      <span className={styles.deleteGroup}>
        {error ? <span role="alert" className={styles.deleteNote}>{error}</span> : null}
        <button type="button" className={styles.buttonQuiet} aria-label={`删除「${name}」`} onClick={() => setState("confirm")}>
          删除
        </button>
      </span>
    );
  }
  return (
    <span className={styles.deleteGroup} role="group" aria-label={`确认删除「${name}」`}>
      <span className={styles.deleteNote}>结果与原始文件将永久删除，无法恢复。</span>
      <button type="button" className={styles.buttonDanger} disabled={state === "deleting"} onClick={() => void remove()}>
        {state === "deleting" ? "正在删除" : "确认删除"}
      </button>
      <button type="button" className={styles.buttonQuiet} disabled={state === "deleting"} onClick={() => setState("idle")}>
        取消
      </button>
    </span>
  );
}
