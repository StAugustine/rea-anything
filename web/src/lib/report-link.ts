import { removalEmail } from "./publication";

export function reportMailto(siteUrl: string, jobId: string): string {
  const report = new URL(`/jobs/${encodeURIComponent(jobId)}`, siteUrl).toString();
  const subject = `举报报告 ${jobId.slice(0, 8)}`;
  const body = [`报告链接：${report}`, "", "理由：", "", "你与这个应用的关系：", "", "问题在报告的哪个位置：", ""].join("\n");
  return `mailto:${removalEmail}?subject=${encodeURIComponent(subject)}&body=${encodeURIComponent(body)}`;
}

export const siteReportMailto = `mailto:${removalEmail}?subject=${encodeURIComponent("举报内容")}`;

export function repositoryOf(configured: string | undefined): URL | undefined {
  if (!configured) return undefined;
  let repository: URL;
  try {
    repository = new URL(configured);
  } catch {
    return undefined;
  }
  if (repository.protocol !== "https:" || repository.username !== "" || repository.search !== "" || repository.hash !== "") return undefined;
  if (repository.pathname.replace(/\/+$/, "").split("/").length !== 3) return undefined;
  return repository;
}
