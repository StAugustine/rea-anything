import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Footer, Header, SiteNav, siteStyles } from "@/components/Site";
import styles from "@/components/report.module.css";
import { compareJobs, sameFile, type CategoryChange } from "@/lib/compare";
import { categoryName, formatDate } from "@/lib/format";
import { loadJob } from "@/lib/server-api";
import { isTerminal, type Finding, type Job } from "@/lib/types";

export const metadata: Metadata = { title: "两次分析的对比", robots: { index: false } };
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
      {change.added.length + change.removed.length === 0 ? <p>没有变化，{change.kept.length} 条发现两次都有。</p> : null}
      <Items title="后一次新出现" items={change.added} />
      <Items title="后一次不再出现" items={change.removed} />
      {change.added.length + change.removed.length > 0 && change.kept.length > 0 ? <p>另有 {change.kept.length} 条两次都有。</p> : null}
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
        <h1>两次分析的对比</h1>
        <p>
          前一次：<Link href={`/jobs/${result.older.id}/report`}>{nameOf(result.older)}</Link>（{formatDate(result.older.created_at)}，{result.older.findings.length} 条发现）
          <br />
          后一次：<Link href={`/jobs/${result.newer.id}/report`}>{nameOf(result.newer)}</Link>（{formatDate(result.newer.created_at)}，{result.newer.findings.length} 条发现）
        </p>
        <p>
          后一次新出现 {result.added} 条，不再出现 {result.removed} 条，两次都有 {result.kept} 条。
          {sameFile(result) ? "这两次分析的是同一个文件，差别来自分析本身而不是应用的变化。" : ""}
        </p>
        <p>
          对比按类别和发现的标题来配对。标题是每次分析时现写的，同一件事两次的写法可能不同，那样会被算成一条消失、一条新增；请把这页当成线索，回到两份报告里核对。
        </p>
        {result.changes.length === 0 ? <p>两次分析都没有发现。</p> : null}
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
