import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Footer, Header, SiteNav, siteStyles } from "@/components/Site";
import styles from "@/components/pages.module.css";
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

function Items({ title, items }: { title: string; items: readonly Finding[] }) {
  if (items.length === 0) return null;
  return (
    <>
      <h3>{title}</h3>
      <ul>
        {items.map((item) => (
          <li key={item.seq}>
            <strong>{item.label}</strong>：{item.summary}
          </li>
        ))}
      </ul>
    </>
  );
}

function Change({ change }: { change: CategoryChange }) {
  return (
    <section>
      <h2>{categoryName(change.category)}</h2>
      {change.added.length + change.removed.length === 0 ? <p>无变化，共 {change.kept.length} 条一致。</p> : null}
      <Items title="新增" items={change.added} />
      <Items title="移除" items={change.removed} />
      {change.added.length + change.removed.length > 0 && change.kept.length > 0 ? <p>另有 {change.kept.length} 条无变化。</p> : null}
    </section>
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
      <main className={styles.prose}>
        <h1>分析对比</h1>
        <p>
          较早：<Link href={`/jobs/${result.older.id}/report`}>{nameOf(result.older)}</Link>（{formatDate(result.older.created_at)}，{result.older.findings.length} 条发现）
          <br />
          较新：<Link href={`/jobs/${result.newer.id}/report`}>{nameOf(result.newer)}</Link>（{formatDate(result.newer.created_at)}，{result.newer.findings.length} 条发现）
        </p>
        <p>
          新增 {result.added} 条，移除 {result.removed} 条，未变化 {result.kept} 条。
          {sameFile(result) ? "两次分析为同一文件，差异来自模型分析本身，而非应用变更。" : ""}
        </p>
        <p>
          对比基于类别与标题匹配。由于标题由模型实时生成，同一项的表述差异可能导致误判为增删，请以原报告为准。
        </p>
        {result.changes.length === 0 ? <p>两次分析均无发现。</p> : null}
        {result.changes.map((change) => (
          <Change key={change.category} change={change} />
        ))}
      </main>
      <Footer width={760}>
        <span className={siteStyles.footerText}>rea anything · 仅供学习与安全研究参考</span>
      </Footer>
    </div>
  );
}
