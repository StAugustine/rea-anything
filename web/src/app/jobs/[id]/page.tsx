import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { LiveJob } from "@/components/LiveJob";
import { reportIssueUrl } from "@/lib/report-link";
import { loadJob } from "@/lib/server-api";

export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "分析中",
  robots: { index: false },
};

export default async function JobPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const job = await loadJob(id, true);
  if (!job) notFound();
  const reportHref = reportIssueUrl(process.env.REPORT_URL, process.env.SITE_URL ?? "http://localhost:3000", id);
  return <LiveJob key={job.id} initial={job} reportHref={reportHref} />;
}
