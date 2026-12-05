"use client";

import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, type CSSProperties } from "react";
import { deleteJob } from "@/lib/api";
import { formatBytes, initialOf, kindName } from "@/lib/format";
import type { LiveState } from "@/lib/live";
import { aheadRows, deletionText, dotSize, flowSteps, keySourceText, orbitTurns, platformHold, queueStep, queueWords, shortHash, waitedText } from "@/lib/queue-view";
import type { Job } from "@/lib/types";
import { AttachKey } from "./AttachKey";
import { deleteErrorText } from "./DeleteJob";
import styles from "./queue.module.css";
import { NotifyToggle } from "./NotifyToggle";
import { Header, SiteNav, WorkspaceMenu } from "./Site";
import { StarCard } from "./Stars";

const tickMs = 20_000;
const mostDots = 8;

export function QueuedJob({ job, live, armed, onArm }: { job: Job; live: LiveState; armed: boolean; onArm: (next: boolean) => void }) {
  const router = useRouter();
  const [now, setNow] = useState<number>();
  const [copied, setCopied] = useState<"" | "done" | "failed">("");
  const confirmButton = useRef<HTMLButtonElement>(null);
  const cancelButton = useRef<HTMLButtonElement>(null);
  const toggled = useRef(false);
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    const update = () => setNow(Date.now());
    update();
    const timer = window.setInterval(update, tickMs);
    return () => window.clearInterval(timer);
  }, []);

  useEffect(() => {
    if (!toggled.current) return;
    (confirming ? confirmButton : cancelButton).current?.focus();
  }, [confirming]);

  function ask(next: boolean) {
    toggled.current = true;
    setConfirming(next);
  }

  const fileName = job.upload.filename ?? "应用";
  const rows = aheadRows(live.ahead);
  const hold = platformHold(live.platformState);
  const counted = queueWords(live.queuePosition, live.waitSeconds, live.expected, rows.filter((row) => row.running).length);
  const words = hold ? { ...counted, headline: hold.headline, sub: hold.sub, eta: hold.eta, typical: "" } : counted;
  const offerKey = job.mine && job.key_source === "platform";
  const dots = rows.length > 0 ? rows.slice(0, mostDots) : Array.from({ length: Math.min(words.ahead, mostDots) }, () => undefined);
  const turns = orbitTurns(dots.length);
  const selfSize = live.expected ? dotSize(live.expected.high) : undefined;
  const source = keySourceText(job.key_source);
  const waited = now === undefined ? "" : waitedText(job.created_at, now);

  async function copyLink() {
    try {
      await navigator.clipboard.writeText(window.location.href);
      setCopied("done");
    } catch {
      setCopied("failed");
    }
  }

  async function cancel() {
    setBusy(true);
    setError("");
    try {
      await deleteJob(job.id);
      router.push("/");
    } catch (failure) {
      setError(deleteErrorText(failure));
      setBusy(false);
    }
  }

  return (
    <div className={styles.page}>
      <Header>
        <SiteNav />
      </Header>
      <div className={styles.top}>
        <div className={styles.identity}>
          <span className={styles.fileName}>{fileName}</span>
          <span className={styles.fileMeta}>
            {formatBytes(job.upload.size)} · {shortHash(job.upload.sha256)}
          </span>
        </div>
        <div className={styles.topRight}>
          <span className={styles.pill}>
            <span className={styles.pillDot} aria-hidden="true" />
            {hold ? `${hold.pill} · 第 ${Math.max(live.queuePosition, 1)} 位` : `排队中 · 第 ${Math.max(live.queuePosition, 1)} 位`}
          </span>
          <WorkspaceMenu />
        </div>
      </div>

      <nav aria-label="进度" className={styles.flow}>
        <ol className={styles.flowList}>
          {flowSteps.map((step, index) => (
            <li key={step} className={styles.flowItem} aria-current={index === queueStep ? "step" : undefined}>
              <span className={`${styles.flowStep} ${index < queueStep ? styles.flowDone : ""} ${index === queueStep ? styles.flowNow : ""}`}>
                <span className={styles.flowMark} aria-hidden="true">
                  {index < queueStep ? "✓" : index + 1}
                </span>
                {step}
              </span>
              {index < flowSteps.length - 1 ? <span className={`${styles.flowBar} ${index < queueStep ? styles.flowBarDone : ""}`} aria-hidden="true" /> : null}
            </li>
          ))}
        </ol>
      </nav>

      <div className={styles.body}>
        <main className={styles.main}>
          <div className={styles.orbit} aria-hidden="true">
            <span className={styles.ringOuter} />
            <span className={styles.ringInner} />
            <span className={styles.spin}>
              {turns.ahead.map((turn, index) => {
                const row = dots[index];
                return (
                  <span
                    key={turn}
                    className={`${styles.ahead} ${row?.running ? styles.aheadRunning : ""}`}
                    style={{ "--turn": `${turn}turn`, ...(row ? { "--dot": `${row.size}px` } : {}) } as CSSProperties}
                  />
                );
              })}
              <span className={styles.self} style={{ "--turn": `${turns.self}turn`, ...(selfSize ? { "--dot": `${selfSize}px` } : {}) } as CSSProperties} />
            </span>
            <span className={styles.block}>
              <span className={styles.blockInitial}>{initialOf(fileName)}</span>
              <span className={styles.blockName}>{fileName}</span>
            </span>
          </div>
          <div className={styles.words}>
            <h1 className={styles.headline} aria-live="polite">
              {words.headline}
            </h1>
            <p className={styles.sub}>{words.sub}</p>
            {words.typical ? <p className={styles.typical}>{words.typical}</p> : null}
          </div>
          {hold && offerKey ? (
            <div className={styles.holdKey}>
              <AttachKey jobId={job.id} waitSeconds={live.waitSeconds} ownKeyWaitSeconds={job.own_key_wait_seconds} lead={hold.offer} />
            </div>
          ) : null}
          {rows.length > 0 ? (
            <section className={styles.aheadList} aria-label="排在前面的任务">
              <h2 className={styles.aheadTitle}>轮到你之前</h2>
              <ol className={styles.aheadRows}>
                {rows.map((row) => (
                  <li key={row.key} className={styles.aheadRow}>
                    <span className={`${styles.aheadMark} ${row.running ? styles.aheadRunning : ""}`} aria-hidden="true" />
                    <span className={styles.aheadName}>{row.name}</span>
                    <span className={styles.aheadTime}>{row.time}</span>
                  </li>
                ))}
              </ol>
              {words.ahead > rows.filter((row) => !row.running).length ? <p className={styles.aheadMore}>仅显示最前方的任务。</p> : null}
              <p className={styles.aheadMore}>圆点越大耗时越长，空心表示分析中；时间为同类预估，非精确倒计时。</p>
            </section>
          ) : null}
          <ul className={styles.legend} aria-hidden="true">
            {rows.some((row) => row.running) ? (
              <li>
                <span className={styles.legendRunning} />
                正在分析
              </li>
            ) : null}
            {words.ahead > 0 ? (
              <li>
                <span className={styles.legendAhead} />
                排在前面
              </li>
            ) : null}
            <li>
              <span className={styles.legendSelf} />
              你
            </li>
          </ul>
        </main>

        <aside className={styles.aside}>
          <span className={styles.eyebrow}>等待期间</span>

          <section className={styles.card}>
            <h2 className={styles.cardTitle}>可随时关闭页面</h2>
            <p className={styles.cardText}>轮到后将自动开始，稍后可通过当前链接或「我的地图」查看。</p>
            <div className={styles.actions}>
              <button type="button" className={styles.outline} onClick={() => void copyLink()}>
                复制链接
              </button>
              <span className={styles.note} role="status">
                {copied === "done" ? "已复制" : copied === "failed" ? "复制失败，请手动复制地址栏链接" : ""}
              </span>
            </div>
            <NotifyToggle armed={armed} onChange={onArm} label="开始和完成时通知我" />
          </section>

          <section className={`${styles.card} ${styles.cardPlain}`}>
            <h2 className={styles.cardTitle}>文件信息</h2>
            <dl className={styles.receipt}>
              <dt>类型</dt>
              <dd>{kindName(job.upload.kind)}</dd>
              <dt>大小</dt>
              <dd>{formatBytes(job.upload.size)}</dd>
              <dt>sha256</dt>
              <dd className={styles.hash}>{job.upload.sha256}</dd>
              <dt>删除于</dt>
              <dd>{now === undefined ? "到期自动删除" : deletionText(job.upload.expires_at, now)}</dd>
            </dl>
          </section>

          <StarCard variant="queue" />

          {offerKey && !hold ? <AttachKey jobId={job.id} waitSeconds={live.waitSeconds} ownKeyWaitSeconds={job.own_key_wait_seconds} /> : null}

          {job.mine ? (
            confirming ? (
              <div className={styles.confirm} role="group" aria-label="确认取消">
                <p className={styles.cardText}>取消后将立即移除任务；若无其它任务引用，原始文件也将一并永久删除。</p>
                <div className={styles.actions}>
                  <button type="button" className={styles.danger} disabled={busy} ref={confirmButton} onClick={() => void cancel()}>
                    {busy ? "正在删除…" : "确认取消并删除"}
                  </button>
                  <button type="button" className={styles.outline} disabled={busy} onClick={() => ask(false)}>
                    继续排队
                  </button>
                </div>
                {error ? (
                  <p className={styles.error} role="alert">
                    {error}
                  </p>
                ) : null}
              </div>
            ) : (
              <button type="button" className={styles.cancel} ref={cancelButton} onClick={() => ask(true)}>
                取消并删除文件
              </button>
            )
          ) : null}
        </aside>
      </div>

      <footer className={styles.bar}>
        <span className={styles.barState}>
          <span className={styles.pillDot} aria-hidden="true" />
          排队中
        </span>
        <span className={styles.barRule} aria-hidden="true" />
        <span className={styles.barText}>
          {words.ahead > 0 ? `前方 ${words.ahead} 个排队中` : "队列首位"}
          {source ? <span className={styles.wideOnly}> · {source}</span> : null}
        </span>
        <span className={styles.barTime}>
          {waited && words.eta ? <span className={styles.wideOnly}>{waited} · </span> : null}
          {words.eta || waited}
        </span>
      </footer>
    </div>
  );
}
