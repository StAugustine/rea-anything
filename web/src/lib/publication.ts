import type { Job, JobStatus } from "./types";

export const termsVersion = "2026-12-01";

export const removalEmail = "hello@wqu.guru";

export const removalNotice = `公开后如需删除，发邮件到 ${removalEmail}，附上报告链接。`;

export function removalMailto(jobId: string): string {
  return `mailto:${removalEmail}?subject=${encodeURIComponent(`删除报告 ${jobId}`)}`;
}

export function isPublished(job: { status: JobStatus; taken_down?: boolean | undefined }): boolean {
  return job.status === "completed" && job.taken_down !== true;
}

export function publicationNote(job: Pick<Job, "status" | "taken_down">): string {
  if (job.taken_down) return "已下架";
  return isPublished(job) ? "已公开，展示在公开地图" : "未公开";
}
