"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useId, useRef, useState, type ChangeEvent, type DragEvent, type FormEvent } from "react";
import { defaultMaxUploadBytes, earlierText, fetchIntake, isFormatRefusal, isReleaseLink, linkErrorText, submitFile, submitLink, uploadErrorText, type Intake } from "@/lib/api";
import { acceptedText, formatBytes } from "@/lib/format";
import { publishNotice, removalEmail } from "@/lib/publication";
import { publicQueueText } from "@/lib/queue-view";
import { addSample, progressDetail, uploadView, type RateSample, type UploadView } from "@/lib/upload-rate";
import styles from "@/app/home.module.css";
import consent from "./consent.module.css";
import { KeySignup } from "./KeySignup";
import { siteStyles } from "./Site";

type Mode = "platform" | "own";

const needsAgreement = "请先勾选上方说明，确认分析结果会公开。";

const intakeRefreshMs = 30_000;
const progressPaintMs = 250;

export function Uploader() {
  const router = useRouter();
  const input = useRef<HTMLInputElement>(null);
  const keyId = useId();
  const linkId = useId();
  const consentId = useId();
  const [agreed, setAgreed] = useState(false);
  const [link, setLink] = useState("");
  const [fetching, setFetching] = useState(false);
  const [mode, setMode] = useState<Mode>("platform");
  const [modelKey, setModelKey] = useState("");
  const [over, setOver] = useState(false);
  const [busy, setBusy] = useState(false);
  const [progress, setProgress] = useState<UploadView | undefined>(undefined);
  const samples = useRef<RateSample[]>([]);
  const paintedAt = useRef(0);
  const [error, setError] = useState("");
  const [refused, setRefused] = useState(false);
  const [earlier, setEarlier] = useState<{ jobId: string; shared: boolean; again: () => void } | undefined>(undefined);
  const [intake, setIntake] = useState<Intake>();
  const maxBytes = intake?.maxUploadBytes ?? defaultMaxUploadBytes;

  useEffect(() => {
    let cancelled = false;
    const refresh = () => {
      fetchIntake()
        .then((value) => {
          if (!cancelled) setIntake(value);
        })
        .catch(() => {
          if (!cancelled) setIntake(undefined);
        });
    };
    refresh();
    const timer = window.setInterval(refresh, intakeRefreshMs);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, []);

  function track(sentBytes: number, totalBytes: number) {
    const now = performance.now();
    samples.current = addSample(samples.current, { at: now, bytes: sentBytes });
    if (sentBytes < totalBytes && now - paintedAt.current < progressPaintMs) return;
    paintedAt.current = now;
    setProgress(uploadView(samples.current, totalBytes));
  }

  function resetProgress() {
    samples.current = [];
    paintedAt.current = 0;
    setProgress(undefined);
  }

  async function start(file: File, rerun = false) {
    if (busy) return;
    setEarlier(undefined);
    if (file.size > maxBytes) {
      setError(`文件过大，上限为 ${formatBytes(maxBytes)}。`);
      return;
    }
    if (!agreed) {
      setError(needsAgreement);
      return;
    }
    if (mode === "own" && modelKey.trim().length < 16) {
      setError("请先填写 ZenMux 密钥，再选择文件。");
      return;
    }
    resetProgress();
    setBusy(true);
    setError("");
    setRefused(false);
    try {
      const result = await submitFile(file, mode === "own" ? modelKey.trim() : "", {
        rerun,
        onProgress: track,
      });
      if (result.reused) {
        setEarlier({ jobId: result.jobId, shared: result.shared, again: () => void start(file, true) });
        setBusy(false);
        resetProgress();
        return;
      }
      router.push(`/jobs/${result.jobId}`);
    } catch (failure) {
      setError(uploadErrorText(failure));
      setRefused(isFormatRefusal(failure));
      setBusy(false);
      resetProgress();
    }
  }

  async function startLink(rerun = false) {
    if (busy) return;
    setEarlier(undefined);
    if (!isReleaseLink(link)) {
      setError("仅支持 GitHub Release 文件下载链接，格式如 https://github.com/owner/repo/releases/download/tag/file。");
      return;
    }
    if (!agreed) {
      setError(needsAgreement);
      return;
    }
    if (mode === "own" && modelKey.trim().length < 16) {
      setError("请先填写 ZenMux 密钥，再拉取文件。");
      return;
    }
    setBusy(true);
    setFetching(true);
    setError("");
    setRefused(false);
    try {
      const result = await submitLink(link, mode === "own" ? modelKey.trim() : "", rerun);
      if (result.reused) {
        setEarlier({ jobId: result.jobId, shared: result.shared, again: () => void startLink(true) });
        setBusy(false);
        setFetching(false);
        return;
      }
      router.push(`/jobs/${result.jobId}`);
    } catch (failure) {
      setError(linkErrorText(failure));
      setRefused(isFormatRefusal(failure));
      setBusy(false);
      setFetching(false);
    }
  }

  function onLink(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void startLink();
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
      <div className={styles.keyRow}>
        <div role="group" aria-label="用谁的额度" className={styles.modes}>
          <button type="button" className={styles.mode} aria-pressed={mode === "platform"} onClick={() => setMode("platform")}>
            平台额度
          </button>
          <button type="button" className={styles.mode} aria-pressed={mode === "own"} onClick={() => setMode("own")}>
            我的密钥
          </button>
        </div>
      </div>

      {mode === "own" ? (
        <div className={styles.keyField}>
          <label htmlFor={keyId}>ZenMux 密钥</label>
          <input id={keyId} type="password" autoComplete="off" spellCheck={false} value={modelKey} onChange={(event) => setModelKey(event.target.value)} placeholder="sk-…" />
          <KeySignup />
        </div>
      ) : null}

      <label className={consent.consent} htmlFor={consentId}>
        <input
          id={consentId}
          className={consent.box}
          type="checkbox"
          checked={agreed}
          disabled={busy}
          onChange={(event) => {
            setAgreed(event.currentTarget.checked);
            if (event.currentTarget.checked && error === needsAgreement) setError("");
          }}
        />
        <span className={consent.text}>
          <span className={consent.title}>我已了解：分析结果会直接公开</span>
          <span>
            {publishNotice}如需删除，发邮件到{" "}
            <a className={consent.mail} href={`mailto:${removalEmail}`}>
              {removalEmail}
            </a>
            。
          </span>
        </span>
      </label>

      <div
        className={`${styles.drop} ${over ? styles.dropOver : ""} ${busy ? styles.dropBusy : ""}`}
        aria-busy={busy}
        onDragOver={(event) => {
          event.preventDefault();
          setOver(true);
        }}
        onDragLeave={() => setOver(false)}
        onDrop={onDrop}
      >
        <svg aria-hidden="true" className={styles.dropIcon} width="26" height="26" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round">
          <path d="M12 16V4" />
          <path d="M7 9l5-5 5 5" />
          <path d="M4 16v3a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-3" />
        </svg>
        <span className={styles.dropText}>
          <span className={styles.dropTitle}>
            {busy ? busyTitle(fetching, progress) : "拖放应用安装包到此处"}
          </span>
          {busy ? (
            <span className={styles.dropHint}>{fetching ? "服务端下载中，完成后自动开始分析" : progress ? progressDetail(progress) : "正在连接…"}</span>
          ) : (
            <span className={styles.dropHint}>
              {intake ? acceptedText(intake.accepted, intake.maxUploadBytes) : "正在加载支持格式…"} ·{" "}
              <Link className={styles.tapLink} href="/formats">
                支持的格式
              </Link>
            </span>
          )}
        </span>
        {busy ? (
          <span
            className={`${styles.uploadBar} ${fetching || !progress ? styles.uploadBarWaiting : ""}`}
            role="progressbar"
            aria-label={fetching ? "拉取进度" : "上传进度"}
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={!fetching && progress ? progress.percent : undefined}
          >
            <span className={styles.uploadFill} style={!fetching && progress ? { width: `${progress.percent}%` } : undefined} />
          </span>
        ) : null}
        <input ref={input} className={styles.hiddenInput} type="file" onChange={onPick} tabIndex={-1} aria-hidden="true" />
        <button type="button" className={styles.pick} disabled={busy} onClick={() => input.current?.click()}>
          选择文件
        </button>
      </div>

      {intake?.links ? (
        <form className={styles.linkRow} onSubmit={onLink}>
          <label htmlFor={linkId}>或粘贴 GitHub Release 下载链接，由服务端拉取</label>
          <span className={styles.linkField}>
            <input
              id={linkId}
              type="url"
              inputMode="url"
              autoComplete="off"
              spellCheck={false}
              value={link}
              onChange={(event) => setLink(event.target.value)}
              placeholder="https://github.com/owner/repo/releases/download/tag/file"
            />
            <button type="submit" className={siteStyles.buttonDark} disabled={busy || link.trim() === ""}>
              拉取并分析
            </button>
          </span>
        </form>
      ) : null}

      <span className={styles.keyNote}>{mode === "own" ? `不消耗平台额度；密钥仅用于本次分析，用完即焚。${publicQueueText(intake, true)}` : `免费使用，按序排队。${publicQueueText(intake, false)}`}</span>

      {error ? (
        <p className={styles.error} role="alert">
          {error}
          {refused ? (
            <>
              {" "}
              <Link className={styles.tapLink} href="/formats">
                查看支持的格式
              </Link>
            </>
          ) : null}
        </p>
      ) : null}
      {earlier ? (
        <div className={styles.earlier} role="status">
          <span>{earlierText(earlier.shared).notice}</span>
          <span className={styles.earlierActions}>
            <Link className={siteStyles.buttonDark} href={`/jobs/${earlier.jobId}`}>
              {earlierText(earlier.shared).open}
            </Link>
            <button type="button" className={styles.earlierAgain} onClick={earlier.again}>
              {earlierText(earlier.shared).again}
            </button>
          </span>
        </div>
      ) : null}
    </>
  );
}

function busyTitle(fetching: boolean, progress: UploadView | undefined): string {
  if (fetching) return "正在从 GitHub 拉取文件…";
  if (!progress) return "正在上传…";
  if (progress.sentBytes >= progress.totalBytes) return "上传完成，正在校验文件…";
  return `正在上传 ${progress.percent}%`;
}
