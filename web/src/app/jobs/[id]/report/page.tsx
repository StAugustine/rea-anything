import type { Metadata } from "next";
import { headers } from "next/headers";
import { notFound, redirect } from "next/navigation";
import { ReportView } from "@/components/ReportView";
import { viewHeader } from "@/lib/cache";
import { reportIssueUrl } from "@/lib/report-link";
import { loadJob } from "@/lib/server-api";
import { isTerminal } from "@/lib/types";

export const dynamic = "force-dynamic";

interface Props {
  params: Promise<{ id: string }>;
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { id } = await params;
  const job = await loadJob(id, false);
  if (!job) return { title: "应用地图", robots: { index: false } };
  const name = job.overview?.app_name ?? "应用地图";
  const description = job.overview?.headline ?? "一张公开的应用地图。";
  return {
    title: name,
    description,
    openGraph: { title: `${name} · 一张公开的应用地图`, description, type: "article" },
    twitter: { card: "summary_large_image", title: name, description },
  };
}

export default async function ReportPage({ params }: Props) {
  const { id } = await params;
  const asOwner = (await headers()).get(viewHeader) !== "public";
  const job = await loadJob(id, asOwner);
  if (!job) notFound();
  if (!isTerminal(job.status)) redirect(`/jobs/${id}`);
  const reportHref = reportIssueUrl(process.env.REPORT_URL, process.env.SITE_URL ?? "http://localhost:3000", id);
  return <ReportView initial={job} reportHref={reportHref} />;
}
