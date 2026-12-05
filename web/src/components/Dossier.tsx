"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import { exportFilename, toExport, toMarkdown } from "@/lib/export";
import { formatBytes, initialOf, limitedResultTitle, platformOf, reportLimitations, stoppedReason } from "@/lib/format";
import type { FilterOption, ViewFilter } from "@/lib/progress";
import { spendText } from "@/lib/progress";
import { isPublished, publicationNote, removalEmail, removalMailto } from "@/lib/publication";
import { isoDay, reportGaps, reportSections, saysStaticOnly } from "@/lib/report-gaps";
import { type Flow, storyLede } from "@/lib/story";
import type { Job, Story } from "@/lib/types";
import styles from "./dossier.module.css";
import footerStyles from "./footer.module.css";
import { siteStyles } from "./Site";
import { StarCard } from "./Stars";

const filterHints: Record<ViewFilter, string> = {
  all: "全部发现",
  own: "自有代码与数据",
  out: "网络与第三方",
  perm: "权限与签名",
  notable: "值得注意",
};

function reachLabel(outside: readonly Flow[]): string {
  const companies = outside.filter((flow) => flow.named).length;
  if (outside.length === 0) return "个写着要连的外部地址";
  if (companies === 0) return "个写在代码里的外部地址";
  return companies === outside.length ? "家公司的地址写在代码里" : `个写在代码里的外部地址，${companies} 家是认得的公司`;
}

function PlainTiles({ story, flows }: { story: Story; flows: readonly Flow[] }) {
  const secrets = story.secrets?.length ?? 0;
  const features = story.features?.length ?? 0;
  const outside = flows.filter((flow) => !flow.internal);
  return (
    <div className={styles.lenses} role="group" aria-label="要点">
      {secrets > 0 ? (
        <a className={`${styles.lens} ${styles.lensHot}`} href="#secrets">
          <span className={styles.lensCount}>{secrets}</span>
          <span className={styles.lensName}>件它没告诉你的事</span>
          <span className={styles.lensMore}>掀开看 ↓</span>
        </a>
      ) : null}
      {features > 0 ? (
        <span className={styles.lens}>
          <span className={styles.lensCount}>{features}</span>
          <span className={styles.lensName}>件能帮你的正事</span>
        </span>
      ) : null}
      <span className={styles.lens}>
        <span className={styles.lensCount}>{outside.length}</span>
        <span className={styles.lensName}>{reachLabel(outside)}</span>
      </span>
    </div>
  );
}

export function DossierHead({ job, options, filter, onFilter, tools, retry, plain }: { job: Job; options: readonly FilterOption[]; filter: ViewFilter; onFilter: (next: ViewFilter) => void; tools: ReactNode; retry?: ReactNode; plain?: { story: Story; flows: readonly Flow[] } | undefined }) {
  const name = job.overview?.app_name ?? job.upload.filename ?? "未命名应用";
  const published = isPublished(job);
  const limitations = reportLimitations(job.status, job.overview?.limitations);
  const stopped = stoppedReason(job.status);
  const headline = plain?.story.headline ?? job.overview?.headline ?? (stopped ? `${stopped}，以下为已检出的发现。` : "本次分析未生成概览，以下为已检出的发现。");
  const observed = job.findings.filter((finding) => finding.confidence === "observed").length;
  const day = isoDay(job.finished_at ?? job.created_at);
  const meta = [platformOf(job.upload.kind), formatBytes(job.upload.size), day, job.mine ? publicationNote(job) : ""].filter((part) => part !== "");
  return (
    <section className={styles.head} id="summary" aria-label="结论">
      <div className={styles.headMain}>
        <div className={styles.appRow}>
        <div className={styles.app}>
          <span className={styles.appIcon} aria-hidden="true">
            {initialOf(name)}
          </span>
          <span className={styles.appText}>
            <span className={styles.appName}>{name}</span>
            <span className={styles.appMeta}>
              {meta.join(" · ")}
              {job.app && published ? (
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
        <div className={styles.tools}>{tools}</div>
        </div>
        <h1 className={styles.headline}>{headline}</h1>
        {plain ? <p className={styles.lede}>{storyLede(plain.story)}</p> : null}
        {plain ? (
          <div className={styles.pills}>
            <span className={styles.pill}>只看代码，没有运行它</span>
            <span className={styles.pill}>
              <span className={styles.pillDot} aria-hidden="true" />
              {observed} 条亲眼看到
            </span>
            <span className={styles.pill}>
              <span className={`${styles.pillDot} ${styles.pillDotInferred}`} aria-hidden="true" />
              {job.findings.length - observed} 条推断，可能有误
            </span>
          </div>
        ) : (
          <div className={styles.pills}>
            <span className={styles.pill}>入库前自动脱敏 · 隐去 {job.redactions} 处</span>
            <span className={styles.pill}>
              {observed} 条实证 · {job.findings.length - observed} 条推断
            </span>
            <span className={styles.pill}>静态分析</span>
          </div>
        )}
        {retry ?? null}
        {limitations.length > 0 && !retry ? (
          <aside className={styles.limited} aria-label="结果有限">
            <strong className={styles.limitedTitle}>{limitedResultTitle(limitations)}</strong>
            <span className={styles.limitedText}>结论与发现只基于已读到的代码，未检出不代表不存在。</span>
            <a className={styles.limitedLink} href="#gaps">
              查看未覆盖范围 ↓
            </a>
          </aside>
        ) : null}
      </div>
      {plain ? (
        <PlainTiles story={plain.story} flows={plain.flows} />
      ) : job.findings.length > 0 ? (
        <div className={styles.lenses} role="group" aria-label="按类别查看">
          {options.map((option) => (
            <button key={option.id} type="button" className={`${styles.lens} ${styles[`lens_${option.id}`]}`} aria-pressed={filter === option.id} onClick={() => onFilter(option.id)}>
              <span className={styles.lensCount}>{option.count}</span>
              <span className={styles.lensName}>
                <span className={styles.lensDot} aria-hidden="true" />
                {filterHints[option.id]}
              </span>
            </button>
          ))}
        </div>
      ) : null}
    </section>
  );
}

export function DossierTail({ job, reportHref }: { job: Job; reportHref?: string | undefined }) {
  const limitations = reportLimitations(job.status, job.overview?.limitations);
  const gaps = reportGaps(job.report);
  const sections = reportSections(job.report);
  const day = isoDay(job.finished_at ?? job.created_at);
  const published = isPublished(job);
  const reportable = published && reportHref !== undefined;

  function save(kind: "md" | "json") {
    const body = kind === "md" ? toMarkdown(job) : `${JSON.stringify(toExport(job), null, 2)}\n`;
    const url = URL.createObjectURL(new Blob([body], { type: kind === "md" ? "text/markdown;charset=utf-8" : "application/json;charset=utf-8" }));
    const link = document.createElement("a");
    link.href = url;
    link.download = exportFilename(job, kind);
    link.click();
    URL.revokeObjectURL(url);
  }

  return (
    <>
      <section className={styles.tail}>
        <div className={`${styles.card} ${styles.gapsCard}`} id="gaps">
          <h2 className={styles.eyebrow}>未覆盖范围</h2>
          <ul className={styles.gaps}>
            {saysStaticOnly(gaps) ? null : <li>只做静态分析，运行时行为没有验证。</li>}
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
          <details className={styles.card}>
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
        ) : null}
      </section>

      <StarCard variant="report" />

      <footer className={footerStyles.reportFooter}>
        <div className={footerStyles.reportInner}>
          <div className={footerStyles.reportText}>
            <span>由 rea 与 DeepSeek V4.1 Flash 自动生成，可能有误，请以代码证据为准。原始文件永不公开。</span>
            <span className={footerStyles.reportMeta}>
              报告 {job.id.slice(0, 8)} · {day} · 静态分析 · 已隐去 {job.redactions} 处敏感信息
            </span>
            {reportable ? <span className={footerStyles.reportMeta}>举报发邮件到 {removalEmail}，内容不公开。</span> : null}
            {job.mine && published ? (
              <span className={footerStyles.reportMeta}>
                需要删除这份报告？发邮件到 <a href={removalMailto(job.id)}>{removalEmail}</a>，我们核实后下架。
              </span>
            ) : null}
          </div>
          <div className={footerStyles.reportActions}>
            <Link className={footerStyles.reportTerms} href="/terms">
              使用条款
            </Link>
            {reportable ? (
              <a className={footerStyles.reportFlag} href={reportHref} id="report">
                <svg aria-hidden="true" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
                  <path d="M5 21V4h11l-2 4 2 4H5" />
                </svg>
                举报这份报告
              </a>
            ) : null}
          </div>
        </div>
      </footer>
    </>
  );
}
