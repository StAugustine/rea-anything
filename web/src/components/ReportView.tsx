"use client";

import { useRouter } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import { ApiError, fetchJob, setVisibility } from "@/lib/api";
import { exportFilename, toExport, toMarkdown } from "@/lib/export";
import { formatBytes, formatDate, initialOf, limitedResultTitle, platformOf, reportLimitations, stoppedReason } from "@/lib/format";
import { buildLenses, inLens, type LensId } from "@/lib/lenses";
import type { Job, Visibility } from "@/lib/types";
import type { MapSelection } from "./EvidenceMap";
import { DeleteJob } from "./DeleteJob";
import { FindingDetail } from "./FindingDetail";
import { FindingsView } from "./FindingsView";
import { OriginDetail } from "./OriginDetail";
import jobStyles from "./job.module.css";
import styles from "./report.module.css";
import Link from "next/link";
import footerStyles from "./footer.module.css";
import { Header, WorkspaceMenu, siteStyles } from "./Site";

function visibilityNote(job: Job): string {
  if (job.taken_down) return "已被下架，不能再公开";
  return job.visibility === "public" ? "已公开，拿到链接的人都能看" : "仅你可见";
}

export function ReportView({ initial, reportHref }: { initial: Job; reportHref?: string | undefined }) {
  const router = useRouter();
  const [job, setJob] = useState(initial);
  const [lensId, setLensId] = useState<LensId>("all");
  const [selected, setSelected] = useState<number>();
  const [origin, setOrigin] = useState<Extract<MapSelection, { kind: "origin" }>>();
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
  const muted = useMemo(() => new Set(job.findings.filter((item) => (lens ? !inLens(item, lens, job.findings) : false)).map((item) => item.seq)), [job.findings, lens]);
  const selection: MapSelection | undefined = selected !== undefined ? { kind: "finding", seq: selected } : origin;

  function selectFinding(seq: number | undefined) {
    setOrigin(undefined);
    setSelected(seq);
  }

  function selectOnMap(next: MapSelection | undefined) {
    setSelected(next?.kind === "finding" ? next.seq : undefined);
    setOrigin(next?.kind === "origin" ? next : undefined);
  }

  const limitations = reportLimitations(job.status, job.overview?.limitations);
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

  function save(kind: "md" | "json") {
    const body = kind === "md" ? toMarkdown(job) : `${JSON.stringify(toExport(job), null, 2)}\n`;
    const url = URL.createObjectURL(new Blob([body], { type: kind === "md" ? "text/markdown;charset=utf-8" : "application/json;charset=utf-8" }));
    const link = document.createElement("a");
    link.href = url;
    link.download = exportFilename(job, kind);
    link.click();
    URL.revokeObjectURL(url);
  }

  async function copyLink() {
    try {
      await navigator.clipboard.writeText(window.location.href);
      setMessage(job.visibility === "public" ? "链接已复制。" : "链接已复制。现在还是仅你可见，公开后别人才能打开。");
    } catch {
      setMessage("复制没有成功，请手动复制地址栏里的链接。");
    }
  }

  const reportable = job.visibility === "public" && reportHref !== undefined;

  return (
    <div className={jobStyles.page}>
      <Header>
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
          <button type="button" className={siteStyles.buttonQuiet} onClick={() => save("md")}>
            下载 Markdown
          </button>
          <button type="button" className={siteStyles.buttonQuiet} onClick={() => save("json")}>
            下载 JSON
          </button>
          <WorkspaceMenu reportHref={job.visibility === "public" ? reportHref : undefined} />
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
              <svg aria-hidden="true" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                <rect x="5" y="11" width="14" height="10" rx="2" />
                <path d="M8 11V8a4 4 0 0 1 8 0v3" />
              </svg>
              已隐去 {job.redactions} 处敏感信息
            </span>
          ) : null}
        </div>
        <h1 className={styles.headline}>{headline}</h1>
        {limitations.length > 0 ? (
          <aside className={styles.limited} aria-label="结果有限">
            <strong className={styles.limitedTitle}>{limitedResultTitle(limitations)}</strong>
            <ul className={styles.limitedList}>
              {limitations.map((item, index) => (
                <li key={`${item.kind}-${index}`}>{item.detail}</li>
              ))}
            </ul>
            <span className={styles.limitedNote}>下面的发现只反映静态分析实际看到的部分，没看到不等于没有。</span>
          </aside>
        ) : null}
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
                  selectFinding(undefined);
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
          <FindingsView
            findings={job.findings}
            initial={initialOf(name)}
            name={name}
            phase="idle"
            ahead={0}
            settled
            label={`${name} 的证据图，共 ${job.findings.length} 条发现`}
            muted={muted}
            selection={selection}
            onSelect={selectOnMap}
          />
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
            <FindingDetail key={selectedFinding.seq} finding={selectedFinding} dark onClose={() => selectFinding(undefined)} />
          ) : origin ? (
            <OriginDetail key={origin.id} origin={origin} findings={job.findings} onPick={selectFinding} onClose={() => selectFinding(undefined)} />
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

      <footer className={footerStyles.reportFooter}>
        <div className={footerStyles.reportInner}>
          <div className={footerStyles.reportText}>
            <span>由 rea 与 DeepSeek V4.1 Flash 自动生成，可能有误，请以证据为准。原始安装包不公开。</span>
            <span className={footerStyles.reportMeta}>
              报告 {job.id.slice(0, 8)} · {(job.finished_at ?? job.created_at).slice(0, 10)} · 静态分析 · 隐去 {job.redactions} 处敏感信息
            </span>
            {reportable ? <span className={footerStyles.reportMeta}>举报页是公开的：只写位置，不要粘贴密钥或个人信息本身。</span> : null}
          </div>
          <div className={footerStyles.reportActions}>
            <Link className={footerStyles.reportTerms} href="/terms">
              使用条款
            </Link>
            {reportable ? (
              <a className={footerStyles.reportFlag} href={reportHref} target="_blank" rel="noopener noreferrer" id="report">
                <svg aria-hidden="true" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
                  <path d="M5 21V4h11l-2 4 2 4H5" />
                </svg>
                举报这份报告
              </a>
            ) : null}
          </div>
        </div>
      </footer>
    </div>
  );
}
