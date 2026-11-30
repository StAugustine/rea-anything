"use client";

import { useRouter } from "next/navigation";
import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { ApiError, fetchJob, setVisibility } from "@/lib/api";
import { exportFilename, toExport, toMarkdown } from "@/lib/export";
import { countTrios } from "@/lib/clusters";
import { formatBytes, initialOf, limitedResultTitle, platformOf, reportLimitations, stoppedReason } from "@/lib/format";
import { spendText } from "@/lib/progress";
import { evidenceChoice, evidenceWithheld, reportWithheldNote, sourcesOnlyHint, sourcesOnlyLabel, withheldNote } from "@/lib/publication";
import { isoDay, reportGaps, reportSections, saysStaticOnly } from "@/lib/report-gaps";
import { buildLenses, lensCount, mutedInLens, type LensId } from "@/lib/lenses";
import type { Job, Visibility } from "@/lib/types";
import type { MapSelection } from "./EvidenceMap";
import { DeleteJob } from "./DeleteJob";
import { EndpointList } from "./EndpointList";
import { FindingDetail } from "./FindingDetail";
import { FindingsView } from "./FindingsView";
import { OriginDetail } from "./OriginDetail";
import jobStyles from "./job.module.css";
import styles from "./report.module.css";
import Link from "next/link";
import footerStyles from "./footer.module.css";
import { WorkspaceMenu, siteStyles } from "./Site";

function visibilityNote(job: Job): string {
  if (job.taken_down) return "已下架，无法再次公开";
  return job.visibility === "public" ? "已公开，将在公开地图展示" : "仅自己可见";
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
  const lenses = useMemo(() => buildLenses(job.findings, job.overview, name), [job.findings, job.overview, name]);
  const lens = lenses.find((item) => item.id === lensId) ?? lenses[0];
  const selectedFinding = job.findings.find((item) => item.seq === selected);
  const muted = useMemo(() => mutedInLens(job.findings, lens), [job.findings, lens]);
  const detail = useRef<HTMLDivElement>(null);
  const tabs = useRef<HTMLDivElement>(null);
  const picked = selected !== undefined ? `f${selected}` : origin ? `o${origin.id}` : "";
  useEffect(() => {
    if (picked !== "") detail.current?.scrollIntoView({ block: "nearest" });
  }, [picked]);

  function onTabKey(event: KeyboardEvent<HTMLDivElement>) {
    const step = event.key === "ArrowRight" ? 1 : event.key === "ArrowLeft" ? -1 : 0;
    if (step === 0) return;
    event.preventDefault();
    const at = lenses.findIndex((item) => item.id === lens?.id);
    const next = lenses[(at + step + lenses.length) % lenses.length];
    if (!next) return;
    setLensId(next.id);
    selectFinding(undefined);
    tabs.current?.querySelector<HTMLElement>(`[data-lens="${next.id}"]`)?.focus();
  }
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
  const headline = job.overview?.headline ?? (stopped ? `${stopped}，以下为已检出的发现。` : "本次分析未生成概览，以下为已检出的发现。");

  async function changeVisibility(next: Visibility) {
    if (busy || next === job.visibility) return;
    setBusy(true);
    setMessage("");
    try {
      setJob(await setVisibility(job.id, next));
    } catch (failure) {
      setMessage(failure instanceof ApiError && failure.status === 409 ? "分析完成后方可公开。" : "修改失败，请稍后重试。");
    }
    setBusy(false);
  }

  async function changeEvidence(sourcesOnly: boolean) {
    if (busy) return;
    setBusy(true);
    setMessage("");
    try {
      const changed = await setVisibility(job.id, job.visibility, evidenceChoice(sourcesOnly));
      setJob(changed);
      if (changed.visibility === "public") setMessage(sourcesOnly ? "已改为只公开出处，公开页最多 5 分钟后更新。" : "已改为公开证据原文，公开页最多 5 分钟后更新。");
    } catch {
      setMessage("修改失败，请稍后重试。");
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
      setMessage(job.visibility === "public" ? "链接已复制。" : publishable ? "链接已复制。当前仅自己可见，公开后他人方可访问。" : "链接已复制。该结果不可公开，仅限本人访问。");
    } catch {
      setMessage("复制失败，请手动复制地址栏链接。");
    }
  }

  const publishable = job.status === "completed" && !job.taken_down;
  const reportable = job.visibility === "public" && reportHref !== undefined;

  const counts = countTrios(job.findings);
  const observed = job.findings.filter((finding) => finding.confidence === "observed").length;
  const gaps = reportGaps(job.report);
  const sections = reportSections(job.report);
  const day = isoDay(job.finished_at ?? job.created_at);
  const meta = [platformOf(job.upload.kind), formatBytes(job.upload.size), day, job.mine ? visibilityNote(job) : ""].filter((part) => part !== "");

  return (
    <div className={jobStyles.page}>
      <header className={styles.top}>
        <Link className={styles.back} href={`/jobs/${job.id}`}>
          <span aria-hidden="true">←</span> 返回地图
        </Link>
        <div className={styles.tools}>
          {job.mine ? (
            <div role="group" aria-label="可见性" className={siteStyles.segmented}>
              <button type="button" className={siteStyles.segment} aria-pressed={job.visibility === "private"} disabled={busy} onClick={() => void changeVisibility("private")}>
                仅自己
              </button>
              <button type="button" className={siteStyles.segment} aria-pressed={job.visibility === "public"} disabled={busy || job.taken_down || job.status !== "completed"} onClick={() => void changeVisibility("public")}>
                公开
              </button>
            </div>
          ) : null}
          {job.mine && !publishable ? <span className={styles.topNote}>{job.taken_down ? "已下架，无法再次公开" : "分析完成后方可公开"}</span> : null}
          <button type="button" className={job.visibility === "public" ? siteStyles.buttonDark : siteStyles.buttonQuiet} onClick={() => void copyLink()}>
            {job.visibility === "public" ? "复制分享链接" : "复制链接"}
          </button>
          <WorkspaceMenu reportHref={job.visibility === "public" ? reportHref : undefined} />
          {job.mine ? <DeleteJob jobId={job.id} name={name} onDeleted={() => router.replace("/mine")} /> : null}
        </div>
      </header>

      <section className={styles.head}>
        <div className={styles.app}>
          <span className={styles.appIcon} aria-hidden="true">
            {initialOf(name)}
          </span>
          <span className={styles.appText}>
            <span className={styles.appName}>{name}</span>
            <span className={styles.appMeta}>
              {meta.join(" · ")}
              {job.app && job.visibility === "public" && !job.taken_down ? (
                <>
                  {" · "}
                  <Link className={styles.appLink} href={`/apps/${job.app.id}?v=${job.id}`}>
                    查看所有版本
                  </Link>
                </>
              ) : null}
            </span>
          </span>
        </div>
        <h1 className={styles.headline}>{headline}</h1>
        <div className={styles.pills}>
          <span className={styles.pill}>
            <svg aria-hidden="true" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
              <rect x="5" y="11" width="14" height="10" rx="2" />
              <path d="M8 11V8a4 4 0 0 1 8 0v3" />
            </svg>
            入库前自动脱敏 · 本次隐去 {job.redactions} 处
          </span>
          <span className={styles.pill}>
            {observed} 条实证 · {job.findings.length - observed} 条推断
          </span>
          <span className={styles.pill}>静态分析 · 未运行</span>
          {evidenceWithheld(job) ? <span className={styles.pill}>{withheldNote}</span> : null}
        </div>
        {job.mine && publishable ? (
          <label className={styles.evidenceChoice}>
            <input type="checkbox" className={styles.evidenceBox} checked={job.public_evidence === "sources"} disabled={busy} onChange={(event) => void changeEvidence(event.currentTarget.checked)} />
            <span className={styles.evidenceText}>
              <span className={styles.evidenceTitle}>{sourcesOnlyLabel}</span>
              <span className={styles.evidenceHint}>{sourcesOnlyHint}</span>
            </span>
          </label>
        ) : null}
        {limitations.length > 0 ? (
          <aside className={styles.limited} aria-label="结果有限">
            <strong className={styles.limitedTitle}>{limitedResultTitle(limitations)}</strong>
            <span className={styles.limitedText}>以上结论与下方发现仅基于已读取的代码，未检出不代表不存在。</span>
            <a className={styles.limitedLink} href="#gaps">
              查看未覆盖范围 ↓
            </a>
          </aside>
        ) : null}
        {message ? (
          <span className={styles.toast} role="status">
            {message}
          </span>
        ) : null}
      </section>

      <section className={styles.band} aria-label="计数">
        <dl className={styles.stats}>
          <div className={styles.stat}>
            <dt>自有代码与数据</dt>
            <dd>{counts.own}</dd>
          </div>
          <div className={styles.stat}>
            <dt>网络与第三方</dt>
            <dd>{counts.out}</dd>
          </div>
          <div className={styles.stat}>
            <dt>权限与签名</dt>
            <dd>{counts.perm}</dd>
          </div>
          <div className={styles.stat}>
            <dt>已隐去敏感信息（处）</dt>
            <dd>{job.redactions}</dd>
          </div>
        </dl>
      </section>

      <section className={styles.lensSection}>
        {lenses.length > 1 ? (
          <h2 className={styles.heading}>
            切换视角，
            <br />
            聚焦单一维度。
          </h2>
        ) : (
          <h2 className={styles.heading}>已检出的发现</h2>
        )}
        {lenses.length > 1 ? (
          <div role="tablist" aria-label="镜头" className={styles.lensTabs} ref={tabs} onKeyDown={onTabKey}>
            {lenses.map((item) => (
              <button
                key={item.id}
                type="button"
                role="tab"
                id={`lens-tab-${item.id}`}
                data-lens={item.id}
                aria-selected={item.id === lens?.id}
                aria-controls="lens-panel"
                tabIndex={item.id === lens?.id ? 0 : -1}
                className={styles.lensTab}
                onClick={() => {
                  setLensId(item.id);
                  selectFinding(undefined);
                }}
              >
                {item.label}
                <span className={styles.lensCount}>{lensCount(job.findings, item)}</span>
              </button>
            ))}
          </div>
        ) : null}
        <div className={styles.lens} id="lens-panel" role={lenses.length > 1 ? "tabpanel" : undefined} aria-labelledby={lenses.length > 1 && lens ? `lens-tab-${lens.id}` : undefined}>
          <div className={styles.lensSide}>
            {lens ? (
              <article className={styles.lensCard} key={lens.id}>
                <span className={styles.eyebrow}>{lens.eyebrow}</span>
                <h3 className={styles.lensTitle}>{lens.title}</h3>
                <p className={styles.lensBody}>{lens.body}</p>
              </article>
            ) : null}
            <div ref={detail} className={styles.lensDetail}>
              {selectedFinding ? (
                <FindingDetail key={selectedFinding.seq} finding={selectedFinding} dark onClose={() => selectFinding(undefined)} />
              ) : origin ? (
                <OriginDetail key={origin.id} origin={origin} findings={job.findings} onPick={selectFinding} onClose={() => selectFinding(undefined)} />
              ) : (
                <p className={styles.lensHint}>点击任意发现或出处查看证据。</p>
              )}
            </div>
          </div>
          <div className={styles.lensMap}>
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
            <span className={styles.lensCaption}>
              {lens && lens.shows !== undefined && lensCount(job.findings, lens) === 0
                ? "当前视角暂无对应节点，图谱保持原样。"
                : lens?.shows !== undefined
                  ? "高亮显示该类别发现及引用代码，其余淡化；「推断」标记项可能有误。"
                  : "「推断」标记项可能有误，请结合证据核实。"}
            </span>
          </div>
        </div>
      </section>

      {job.endpoints ? (
        <EndpointList
          endpoints={job.endpoints}
          findings={job.findings}
          onPick={(seq) => {
            setLensId("all");
            selectFinding(seq);
          }}
        />
      ) : null}

      <section className={styles.tail}>
        <div className={`${styles.tailCard} ${styles.gapsCard}`} id="gaps">
          <h2 className={styles.eyebrow}>未覆盖范围</h2>
          <ul className={styles.gaps}>
            {saysStaticOnly(gaps) ? null : <li>仅作静态分析，未运行应用，运行时行为未验证。</li>}
            {limitations.map((item, index) => (
              <li key={`limit-${index}`}>{item.detail}</li>
            ))}
            {gaps.map((item, index) => (
              <li key={`gap-${index}`}>{item}</li>
            ))}
          </ul>
          <span className={styles.gapsNote}>未检出不代表不存在。{gaps.length > 0 ? "部分条目摘自模型原始报告。" : ""}</span>
          <div className={styles.downloads}>
            <button type="button" className={siteStyles.buttonQuiet} onClick={() => save("md")}>
              下载 Markdown
            </button>
            <button type="button" className={siteStyles.buttonQuiet} onClick={() => save("json")}>
              下载 JSON
            </button>
          </div>
        </div>
        {job.report ? (
          <details className={styles.tailCard}>
            <summary className={styles.expertSummary}>
              <span className={styles.eyebrow}>给专家</span>
              <span className={styles.expertTitle}>完整的 rea 输出</span>
              <span className={styles.expertFacts}>
                {sections.length > 0 ? `${sections.join(" · ")}。` : ""}
                {job.steps} 步，模型花费 {spendText(job.spent_usd)}。
              </span>
            </summary>
            <pre className={styles.reportText}>{job.report}</pre>
          </details>
        ) : evidenceWithheld(job) ? (
          <p className={styles.expertFacts}>{reportWithheldNote}</p>
        ) : null}
      </section>

      <footer className={footerStyles.reportFooter}>
        <div className={footerStyles.reportInner}>
          <div className={footerStyles.reportText}>
            <span>由 rea 与 DeepSeek V4.1 Flash 自动生成，可能有误，请以代码证据为准。原始文件永不公开。</span>
            <span className={footerStyles.reportMeta}>
              报告 {job.id.slice(0, 8)} · {day} · 静态分析 · 已隐去 {job.redactions} 处敏感信息
            </span>
            {reportable ? <span className={footerStyles.reportMeta}>举报页面公开：请仅描述位置，勿粘贴密钥或个人隐私本身。</span> : null}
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
