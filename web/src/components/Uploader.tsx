"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useId, useRef, useState, type ChangeEvent, type DragEvent } from "react";
import { defaultMaxUploadBytes, fetchIntake, submitFile, uploadErrorText, type Intake } from "@/lib/api";
import { acceptedText, formatBytes } from "@/lib/format";
import styles from "@/app/home.module.css";
import { siteStyles } from "./Site";

type Mode = "platform" | "own";


function queueText(depth: number | undefined): string {
  if (depth === undefined) return "免费，按顺序排队。";
  if (depth === 0) return "现在不用排队。";
  return `现在前面有 ${depth} 个任务。`;
}

export function Uploader() {
  const router = useRouter();
  const input = useRef<HTMLInputElement>(null);
  const keyId = useId();
  const [mode, setMode] = useState<Mode>("platform");
  const [modelKey, setModelKey] = useState("");
  const [over, setOver] = useState(false);
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState<number | undefined>(undefined);
  const [error, setError] = useState("");
  const [earlier, setEarlier] = useState<{ jobId: string; file: File } | undefined>(undefined);
  const [intake, setIntake] = useState<Intake>();
  const depth = intake?.queued;
  const maxBytes = intake?.maxUploadBytes ?? defaultMaxUploadBytes;

  useEffect(() => {
    let cancelled = false;
    fetchIntake()
      .then((value) => {
        if (!cancelled) setIntake(value);
      })
      .catch(() => {
        if (!cancelled) setIntake(undefined);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  async function start(file: File, rerun = false) {
    if (busy) return;
    setEarlier(undefined);
    if (file.size > maxBytes) {
      setError(`文件太大了，目前最大 ${formatBytes(maxBytes)}。`);
      return;
    }
    if (mode === "own" && modelKey.trim().length < 16) {
      setError("先填上你的 ZenMux 密钥，再选文件。");
      return;
    }
    setBusy(true);
    setError("");
    try {
      const result = await submitFile(file, mode === "own" ? modelKey.trim() : "", {
        rerun,
        onProgress: (done, total) => setSent(total > 0 ? Math.floor((done / total) * 100) : undefined),
      });
      if (result.reused) {
        setEarlier({ jobId: result.jobId, file });
        setBusy(false);
        setSent(undefined);
        return;
      }
      router.push(`/jobs/${result.jobId}`);
    } catch (failure) {
      setError(uploadErrorText(failure));
      setBusy(false);
      setSent(undefined);
    }
  }

  function onDrop(event: DragEvent<HTMLDivElement>) {
    event.preventDefault();
    setOver(false);
    const file = event.dataTransfer.files[0];
    if (file) void start(file);
  }

  function onPick(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (file) void start(file);
  }

  return (
    <>
      <div
        className={`${styles.drop} ${over ? styles.dropOver : ""}`}
        onDragOver={(event) => {
          event.preventDefault();
          setOver(true);
        }}
        onDragLeave={() => setOver(false)}
        onDrop={onDrop}
      >
        <svg aria-hidden="true" width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="#FF5B1F" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round">
          <path d="M12 16V4" />
          <path d="M7 9l5-5 5 5" />
          <path d="M4 16v3a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-3" />
        </svg>
        <span className={styles.dropText}>
          <span className={styles.dropTitle}>{busy ? (sent === undefined ? "正在上传…" : `正在上传… ${sent}%`) : "把应用拖到这里"}</span>
          <span className={styles.dropHint}>
            {intake ? acceptedText(intake.accepted, intake.maxUploadBytes) : "正在确认支持的格式…"} · <Link href="/formats">每种格式看什么</Link>
          </span>
        </span>
        <input ref={input} className={styles.hiddenInput} type="file" onChange={onPick} tabIndex={-1} aria-hidden="true" />
        <button type="button" className={siteStyles.buttonDark} disabled={busy} onClick={() => input.current?.click()}>
          选择文件
        </button>
      </div>

      <div className={styles.keyRow}>
        <div role="group" aria-label="用哪把密钥" className={siteStyles.segmented}>
          <button type="button" className={siteStyles.segment} aria-pressed={mode === "platform"} onClick={() => setMode("platform")}>
            平台额度 · 免费排队
          </button>
          <button type="button" className={siteStyles.segment} aria-pressed={mode === "own"} onClick={() => setMode("own")}>
            我的密钥 · 不占额度
          </button>
        </div>
        <span className={styles.keyNote}>{mode === "own" ? "密钥只在这次分析里用，用完即删。" : queueText(depth)}</span>
      </div>

      {mode === "own" ? (
        <div className={styles.keyField}>
          <label htmlFor={keyId}>ZenMux 密钥</label>
          <input id={keyId} type="password" autoComplete="off" spellCheck={false} value={modelKey} onChange={(event) => setModelKey(event.target.value)} placeholder="sk-…" />
        </div>
      ) : null}

      {error ? (
        <p className={styles.error} role="alert">
          {error}
        </p>
      ) : null}
      {earlier ? (
        <div className={styles.earlier} role="status">
          <span>这个文件你之前传过，已经有一份分析了。</span>
          <span className={styles.earlierActions}>
            <Link className={siteStyles.buttonDark} href={`/jobs/${earlier.jobId}`}>
              看那一份
            </Link>
            <button type="button" className={styles.earlierAgain} onClick={() => void start(earlier.file, true)}>
              重新分析一遍
            </button>
          </span>
        </div>
      ) : null}
    </>
  );
}
