import { unsupportedText } from "./format";
import type { Job, Listing, Visibility } from "./types";

export const defaultMaxUploadBytes = 100 * 1024 * 1024;

export class ApiError extends Error {
  readonly status: number;
  readonly retryAfter: number | undefined;
  readonly kind: string | undefined;
  readonly supported: readonly string[];

  constructor(status: number, message: string, retryAfter?: number, kind?: string, supported: readonly string[] = []) {
    super(message);
    this.status = status;
    this.retryAfter = retryAfter;
    this.kind = kind;
    this.supported = supported;
  }
}

interface Created {
  job_id: string;
}

async function parse<T>(response: Response): Promise<T> {
  if (response.ok) {
    return (await response.json()) as T;
  }
  let message = "请求失败";
  let kind: string | undefined;
  let supported: string[] = [];
  try {
    const body = (await response.json()) as { error?: unknown; kind?: unknown; supported?: unknown };
    if (typeof body.error === "string") message = body.error;
    if (typeof body.kind === "string" && body.kind !== "") kind = body.kind;
    if (Array.isArray(body.supported)) supported = body.supported.filter((item): item is string => typeof item === "string");
  } catch {
    message = "请求失败";
  }
  const retry = Number(response.headers.get("Retry-After"));
  throw new ApiError(response.status, message, Number.isFinite(retry) && retry > 0 ? retry : undefined, kind, supported);
}

export async function uploadFile(file: File, modelKey: string): Promise<string> {
  const form = new FormData();
  form.append("file", file);
  const headers: Record<string, string> = {};
  if (modelKey !== "") headers["X-Model-Key"] = modelKey;
  const created = await parse<Created>(await fetch("/api/uploads", { method: "POST", body: form, headers }));
  return created.job_id;
}

export async function fetchJob(id: string): Promise<Job> {
  return parse<Job>(await fetch(`/api/jobs/${encodeURIComponent(id)}`, { cache: "no-store" }));
}

export async function setVisibility(id: string, visibility: Visibility): Promise<Job> {
  return parse<Job>(
    await fetch(`/api/jobs/${encodeURIComponent(id)}/visibility`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ visibility }),
    }),
  );
}

export async function deleteJob(id: string): Promise<void> {
  const response = await fetch(`/api/jobs/${encodeURIComponent(id)}`, { method: "DELETE" });
  if (!response.ok) await parse<never>(response);
}

export async function fetchMine(): Promise<Listing[]> {
  const body = await parse<{ jobs: Listing[] }>(await fetch("/api/mine", { cache: "no-store" }));
  return body.jobs;
}

export interface Intake {
  queued: number;
  accepted: string[];
  maxUploadBytes: number;
}

export async function fetchIntake(): Promise<Intake> {
  const body = await parse<{ queued?: unknown; accepted?: unknown; max_upload_bytes?: unknown }>(await fetch("/api/queue", { cache: "no-store" }));
  return {
    queued: typeof body.queued === "number" ? body.queued : 0,
    accepted: Array.isArray(body.accepted) ? body.accepted.filter((item): item is string => typeof item === "string") : [],
    maxUploadBytes: typeof body.max_upload_bytes === "number" && body.max_upload_bytes > 0 ? body.max_upload_bytes : defaultMaxUploadBytes,
  };
}

export function uploadErrorText(error: unknown): string {
  if (!(error instanceof ApiError)) return "上传没有成功，请检查网络后再试。";
  switch (error.status) {
    case 413:
      return "文件太大了，超过了这里的大小上限。";
    case 415:
      return unsupportedText(error.kind, error.supported);
    case 429:
      if (error.message.includes("already")) return "你已经有一个分析在排队或进行中，等它结束再传下一个。";
      if (error.message.includes("network")) return "这个网络上传得太频繁了，过一小时再试。";
      return "今天的免费额度用完了，可以换成自己的密钥，或者明天再来。";
    case 503:
      return "排队的人太多了，过一会儿再试。";
    case 507:
      return "服务器的存储空间快满了，暂时收不了新文件，过一会儿再试。";
    case 400:
      return error.message.includes("key") ? "这把密钥的格式不对，或者服务器没有开启自带密钥。" : "这个文件读不了，换一个试试。";
    default:
      return "上传没有成功，过一会儿再试。";
  }
}
