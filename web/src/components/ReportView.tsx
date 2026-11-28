"use client";

import { useRouter } from "next/navigation";
import { useEffect, useId, useMemo, useState, type FormEvent } from "react";
import { ApiError, fetchJob, reportJob, setVisibility } from "@/lib/api";
import { formatBytes, formatDate, initialOf, platformOf, stoppedReason } from "@/lib/format";
import { buildLenses, inLens, type LensId } from "@/lib/lenses";
import { toMapNodes } from "@/lib/nodes";
import type { Job, Visibility } from "@/lib/types";
import { AppMap } from "./AppMap";
import { DeleteJob } from "./DeleteJob";
import { FindingDetail } from "./FindingDetail";
import jobStyles from "./job.module.css";
import styles from "./report.module.css";
import { Footer, Header, siteStyles } from "./Site";

function visibilityNote(job: Job): string {
  if (job.taken_down) return "已被下架，不能再公开";
  return job.visibility === "public" ? "已公开，拿到链接的人都能看" : "仅你可见";
}

function ReportForm({ jobId }: { jobId: string }) {
  const fieldId = useId();
  const [reason, setReason] = useState("");
  const [state, setState] = useState<"idle" | "sending" | "sent" | "failed">("idle");

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setState("sending");
    try {
      await reportJob(jobId, reason);
      setState("sent");
    } catch {
      setState("failed");
    }
  }

  if (state === "sent") {
    return <p className={styles.formNote} style={{ padding: "0 22px 22px" }}>收到了。我们会尽快查看，必要时下架这份报告。</p>;
  }
  return (
    <form className={styles.form} onSubmit={(event) => void submit(event)}>
      <label htmlFor={fieldId}>哪里有问题？比如包含了不该公开的信息、侵犯了你的权益。</label>
      <textarea id={fieldId} value={reason} onChange={(event) => setReason(event.target.value)} minLength={5} maxLength={1000} required />
      <button type="submit" className={siteStyles.buttonDark} style={{ alignSelf: "flex-start" }} disabled={state === "sending"}>
        提交举报
      </button>
      {state === "failed" ? <p className={styles.formNote}>没有提交成功，过一会儿再试。</p> : null}
    </form>
  );
}

export function ReportView({ initial }: { initial: Job }) {
  const router = useRouter();
  const [job, setJob] = useState(initial);
  const [lensId, setLensId] = useState<LensId>("all");
  const [selected, setSelected] = useState<number>();
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");

  useEffect(() => {
    if (initial.mine) return;
    let cancelled = false;
    fetchJob(initial.id)
      .then((mine) => {
        if (!cancelled && mine.mine) setJob(mine);
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [initial.id, initial.mine]);

  const name = job.overview?.app_name ?? job.upload.filename ?? "未命名应用";
  const lenses = useMemo(() => buildLenses(job.findings, job.overview), [job.findings, job.overview]);
  const lens = lenses.find((item) => item.id === lensId) ?? lenses[0];
  const selectedFinding = job.findings.find((item) => item.seq === selected);
  const nodes = toMapNodes(job.findings, {
    shownCount: job.findings.length,
    selected,
    compactExcept: selected,
    isDimmed: (item) => (lens ? !inLens(item, lens, job.findings) : false),
    isEmphasized: (item) => (lens ? lens.id !== "all" && inLens(item, lens, job.findings) : false),
  });
  const stopped = stoppedReason(job.status);
  const headline = job.overview?.headline ?? (stopped ? `${stopped}，下面是已经找到的发现。` : "这次分析没有生成概览，下面是找到的发现。");

  async function changeVisibility(next: Visibility) {
    if (busy || next === job.visibility) return;
    setBusy(true);
    setMessage("");
    try {
      setJob(await setVisibility(job.id, next));
    } catch (failure) {
      setMessage(failure instanceof ApiError && failure.status === 409 ? "分析完成后才能公开。" : "没有改成功，过一会儿再试。");
    }
    setBusy(false);
  }

  async function copyLink() {
    try {
      await navigator.clipboard.writeText(window.location.href);
      setMessage(job.visibility === "public" ? "链接已复制。" : "链接已复制。现在还是仅你可见，公开后别人才能打开。");
    } catch {
      setMessage("复制没有成功，请手动复制地址栏里的链接。");
    }
  }

  return (
    <div className={jobStyles.page}>
      <Header width={1320}>
        <div className={styles.tools}>
          {job.mine ? (
            <div role="group" aria-label="谁能看到" className={siteStyles.segmented}>
              <button type="button" className={siteStyles.segment} aria-pressed={job.visibility === "private"} disabled={busy} onClick={() => void changeVisibility("private")}>
                仅自己
              </button>
              <button type="button" className={siteStyles.segment} aria-pressed={job.visibility === "public"} disabled={busy || job.taken_down || job.status !== "completed"} onClick={() => void changeVisibility("public")}>
                公开
              </button>
            </div>
          ) : null}
          <button type="button" className={siteStyles.buttonDark} onClick={() => void copyLink()}>
            复制分享链接
          </button>
          {job.mine ? <DeleteJob jobId={job.id} name={name} onDeleted={() => router.replace("/mine")} /> : null}
        </div>
      </Header>

      <section className={styles.head}>
        <div className={styles.app}>
          <span className={styles.appIcon} aria-hidden="true">{initialOf(name)}</span>
          <span className={styles.appText}>
            <span className={styles.appName}>{name}</span>
            <span className={styles.appMeta}>
              {platformOf(job.upload.kind)} · {formatBytes(job.upload.size)} · {formatDate(job.finished_at ?? job.created_at)}分析
              {job.mine ? ` · ${visibilityNote(job)}` : ""}
            </span>
          </span>
          {job.redactions > 0 ? (
            <span className={styles.notice}>
              <svg aria-hidden="true" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="#8A2A08" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                <rect x="5" y="11" width="14" height="10" rx="2" />
                <path d="M8 11V8a4 4 0 0 1 8 0v3" />
              </svg>
              已隐去 {job.redactions} 处敏感信息
            </span>
          ) : null}
        </div>
        <h1 className={styles.headline}>{headline}</h1>
        {message ? <span className={styles.toast} role="status">{message}</span> : null}
      </section>

      {lenses.length > 1 ? (
        <nav aria-label="镜头" className={styles.lensNav}>
          <div role="tablist" className={styles.lensTabs}>
            {lenses.map((item) => (
              <button
                key={item.id}
                type="button"
                role="tab"
                aria-selected={item.id === lens?.id}
                className={`${siteStyles.segment} ${siteStyles.segmentDark}`}
                onClick={() => {
                  setLensId(item.id);
                  setSelected(undefined);
                }}
              >
                {item.label}
              </button>
            ))}
          </div>
        </nav>
      ) : null}

      <main className={jobStyles.main}>
        <div className={jobStyles.mapColumn}>
          <AppMap nodes={nodes} initial={initialOf(name)} name={name} phase="idle" ahead={0} height={600} label={`${name} 的应用地图，共 ${job.findings.length} 个节点`} onSelect={setSelected} />
        </div>
        <aside className={jobStyles.aside}>
          {lens ? (
            <div className={jobStyles.card} key={lens.id}>
              <span className={styles.eyebrow}>{lens.eyebrow}</span>
              <span className={styles.lensTitle}>{lens.title}</span>
              <p className={styles.lensBody}>{lens.body}</p>
            </div>
          ) : null}
          {selectedFinding ? (
            <FindingDetail key={selectedFinding.seq} finding={selectedFinding} dark onClose={() => setSelected(undefined)} />
          ) : (
            <p className={jobStyles.hint} style={{ margin: 0, padding: "0 8px", fontSize: 14 }}>点地图上的节点，看它的证据。</p>
          )}
        </aside>
      </main>

      {job.report ? (
        <section className={styles.expert}>
          <details className={styles.details}>
            <summary>给专家：完整的分析报告</summary>
            <pre className={styles.reportText}>{job.report}</pre>
          </details>
        </section>
      ) : null}

      {job.visibility === "public" && !job.mine ? (
        <section className={styles.expert} id="report">
          <details className={styles.details}>
            <summary>举报这份报告</summary>
            <ReportForm jobId={job.id} />
          </details>
        </section>
      ) : null}

      <Footer width={1320}>
        <span className={siteStyles.footerText}>由 rea 与 DeepSeek V4.1 Flash 自动生成，可能有误，仅供学习与安全研究参考。原始安装包不公开。</span>
      </Footer>
    </div>
  );
}
