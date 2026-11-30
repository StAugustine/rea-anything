import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Footer, Header, SiteNav, siteStyles } from "@/components/Site";
import styles from "./compare.module.css";
import { compareJobs, sameFile, type CategoryChange } from "@/lib/compare";
import { categoryName, formatDate } from "@/lib/format";
import { loadJob } from "@/lib/server-api";
import { isTerminal, type Finding, type Job } from "@/lib/types";

export const metadata: Metadata = { title: "分析对比", robots: { index: false } };
export const dynamic = "force-dynamic";

const idPattern = /^[0-9a-f]{32}$/;

function nameOf(job: Job): string {
  return job.overview?.app_name ?? job.upload.filename ?? "未命名应用";
}

function Items({ sign, items }: { sign: "added" | "removed"; items: readonly Finding[] }) {
  if (items.length === 0) return null;
  return (
    <ul className={styles.items}>
      {items.map((item) => (
        <li key={`${sign}-${item.seq}`} className={`${styles.item} ${sign === "added" ? styles.itemAdded : styles.itemRemoved}`}>
          <span className={styles.itemSign} aria-label={sign === "added" ? "新增" : "移除"}>
            {sign === "added" ? "+" : "−"}
          </span>
          <span className={styles.itemText}>
            <span className={styles.itemLabel}>{item.label}</span>
            <span className={styles.itemSummary}>{item.summary}</span>
          </span>
        </li>
      ))}
    </ul>
  );
}

function Change({ change }: { change: CategoryChange }) {
  const changed = change.added.length + change.removed.length;
  return (
    <section className={`${styles.change} ${changed === 0 ? styles.changeQuiet : ""}`}>
      <div className={styles.changeHead}>
        <h2 className={styles.changeTitle}>{categoryName(change.category)}</h2>
        <span className={styles.changeCounts}>
          {change.added.length > 0 ? <span className={styles.countAdded}>+{change.added.length}</span> : null}
          {change.removed.length > 0 ? <span className={styles.countRemoved}>−{change.removed.length}</span> : null}
          {change.kept.length > 0 ? <span className={styles.countKept}>={change.kept.length}</span> : null}
        </span>
      </div>
      {changed === 0 ? <p className={styles.changeNote}>无变化，共 {change.kept.length} 条一致。</p> : null}
      <Items sign="added" items={change.added} />
      <Items sign="removed" items={change.removed} />
      {changed > 0 && change.kept.length > 0 ? <p className={styles.changeNote}>另有 {change.kept.length} 条无变化。</p> : null}
    </section>
  );
}

function Side({ tag, job }: { tag: string; job: Job }) {
  return (
    <Link className={styles.side} href={`/jobs/${job.id}/report`}>
      <span className={styles.sideTag}>{tag}</span>
      <span className={styles.sideName}>{nameOf(job)}</span>
      <span className={styles.sideMeta}>
        {formatDate(job.created_at)} · {job.findings.length} 条发现
      </span>
    </Link>
  );
}

export default async function ComparePage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const params = await searchParams;
  const a = typeof params.a === "string" ? params.a : "";
  const b = typeof params.b === "string" ? params.b : "";
  if (!idPattern.test(a) || !idPattern.test(b) || a === b) notFound();
  const [first, second] = await Promise.all([loadJob(a, true), loadJob(b, true)]);
  if (!first || !second || !first.mine || !second.mine || !isTerminal(first.status) || !isTerminal(second.status)) notFound();
  const result = compareJobs(first, second);
  return (
    <div>
      <Header>
        <SiteNav />
      </Header>
      <main className={styles.main}>
        <section className={styles.intro}>
          <span className={styles.eyebrow}>分析对比</span>
          <h1 className={styles.title}>
            新增 {result.added} · 移除 {result.removed} · 不变 {result.kept}
          </h1>
          <div className={styles.sides}>
            <Side tag="较早" job={result.older} />
            <span className={styles.arrow} aria-hidden="true">
              →
            </span>
            <Side tag="较新" job={result.newer} />
          </div>
          <p className={styles.caveat}>
            {sameFile(result) ? "两次分析为同一文件，差异来自模型分析本身，而非应用变更。" : ""}
            对比按类别与标题匹配；标题由模型实时生成，同一项换了说法也可能显示为一增一删，请以原报告为准。
          </p>
        </section>
        {result.changes.length === 0 ? <p className={styles.changeNote}>两次分析均无发现。</p> : null}
        <div className={styles.changes}>
          {result.changes.map((change) => (
            <Change key={change.category} change={change} />
          ))}
        </div>
      </main>
      <Footer width={1040}>
        <span className={siteStyles.footerText}>rea anything · 仅供学习与安全研究参考</span>
      </Footer>
    </div>
  );
}
