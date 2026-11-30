import type { Job, JobStatus } from "./types";

export const removalEmail = "hello@wqu.guru";

export const publishNotice = "分析完成后结果会直接公开，任何人都能看到，并展示在公开地图里。原始文件不公开，入库前自动隐去密钥、令牌、证书与个人信息。";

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
