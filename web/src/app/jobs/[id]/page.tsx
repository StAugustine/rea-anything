import type { Metadata } from "next";
import { headers } from "next/headers";
import { notFound } from "next/navigation";
import { LiveJob } from "@/components/LiveJob";
import { viewHeader } from "@/lib/cache";
import { reportMailto } from "@/lib/report-link";
import { loadJob } from "@/lib/server-api";
import { storyOf } from "@/lib/story";

export const dynamic = "force-dynamic";

interface Props {
  params: Promise<{ id: string }>;
  searchParams?: Promise<Record<string, string | string[] | undefined>>;
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { id } = await params;
  const job = await loadJob(id, false);
  if (!job) return { title: "分析", robots: { index: false } };
  const name = job.overview?.app_name ?? "应用地图";
  const description = storyOf(job)?.headline ?? job.overview?.headline ?? "一张公开的应用地图。";
  return {
    title: name,
    description,
    openGraph: { title: `${name} · 一张公开的应用地图`, description, type: "article" },
    twitter: { card: "summary_large_image", title: name, description },
  };
}

export default async function JobPage({ params, searchParams }: Props) {
  const { id } = await params;
  const view = (await searchParams)?.["view"];
  const asOwner = (await headers()).get(viewHeader) !== "public";
  const job = await loadJob(id, asOwner);
  if (!job) notFound();
  const reportHref = reportMailto(process.env.SITE_URL ?? "http://localhost:3000", id);
  return <LiveJob key={job.id} initial={job} reportHref={reportHref} view={typeof view === "string" ? view : undefined} />;
}
