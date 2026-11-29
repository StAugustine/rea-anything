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
  reused?: boolean;
  public?: boolean;
}

export interface Submitted {
  jobId: string;
  reused: boolean;
  shared: boolean;
}

export interface SubmitOptions {
  onProgress?: ProgressListener;
  store?: ResumeStore | undefined;
  rerun?: boolean;
}

function submitted(created: Created): Submitted {
  return { jobId: created.job_id, reused: created.reused === true, shared: created.public === true };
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

export const singleRequestBytes = 32 * 1024 * 1024;
const partAttempts = 5;
const resumePrefix = "rea-upload:";

interface Session {
  upload_id: string;
  size: number;
  received: number;
  part_bytes: number;
}

export interface ResumeStore {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
  removeItem(key: string): void;
}

export type ProgressListener = (sentBytes: number, totalBytes: number) => void;

function keyHeaders(modelKey: string): Record<string, string> {
  return modelKey === "" ? {} : { "X-Model-Key": modelKey };
}

function resumeKey(file: File): string {
  return `${resumePrefix}${file.name}:${file.size}:${file.lastModified}`;
}

function validSession(value: unknown, size: number): value is Session {
  if (typeof value !== "object" || value === null) return false;
  const session = value as Partial<Session>;
  return (
    typeof session.upload_id === "string" &&
    session.size === size &&
    typeof session.received === "number" &&
    session.received >= 0 &&
    session.received <= size &&
    typeof session.part_bytes === "number" &&
    session.part_bytes > 0
  );
}

async function sessionState(id: string, size: number): Promise<Session | undefined> {
  const response = await fetch(`/api/uploads/sessions/${encodeURIComponent(id)}`, { cache: "no-store" });
  if (!response.ok) return undefined;
  const body: unknown = await response.json();
  return validSession(body, size) ? body : undefined;
}

async function openSession(file: File, modelKey: string, store: ResumeStore | undefined): Promise<Session> {
  const remembered = store?.getItem(resumeKey(file));
  if (remembered) {
    const resumed = await sessionState(remembered, file.size).catch(() => undefined);
    if (resumed) return resumed;
    store?.removeItem(resumeKey(file));
  }
  const created = await parse<Session>(
    await fetch("/api/uploads/sessions", {
      method: "POST",
      headers: { "Content-Type": "application/json", ...keyHeaders(modelKey) },
      body: JSON.stringify({ filename: file.name, size: file.size }),
    }),
  );
  if (!validSession(created, file.size)) throw new ApiError(502, "the server answered with an unusable upload session");
  store?.setItem(resumeKey(file), created.upload_id);
  return created;
}

async function sendPart(session: Session, file: File): Promise<number> {
  const end = Math.min(session.received + session.part_bytes, file.size);
  const response = await fetch(`/api/uploads/sessions/${encodeURIComponent(session.upload_id)}`, {
    method: "PUT",
    headers: { "Content-Type": "application/octet-stream", "Upload-Offset": String(session.received) },
    body: file.slice(session.received, end),
  });
  if (response.ok || response.status === 409) {
    const body: unknown = await response.json();
    if (validSession(body, file.size)) return body.received;
    throw new ApiError(502, "the server answered with an unusable upload session");
  }
  return parse<never>(response);
}

function retryable(error: unknown): boolean {
  return !(error instanceof ApiError) || error.status >= 500 || error.status === 400;
}

async function uploadInParts(file: File, modelKey: string, onProgress: ProgressListener | undefined, store: ResumeStore | undefined, rerun: boolean): Promise<Submitted> {
  const session = await openSession(file, modelKey, store);
  onProgress?.(session.received, file.size);
  let failures = 0;
  while (session.received < file.size) {
    try {
      session.received = await sendPart(session, file);
      failures = 0;
    } catch (error) {
      failures += 1;
      if (!retryable(error) || failures >= partAttempts) {
        if (!retryable(error)) store?.removeItem(resumeKey(file));
        throw error;
      }
      const current = await sessionState(session.upload_id, file.size).catch(() => undefined);
      if (current) session.received = current.received;
    }
    onProgress?.(session.received, file.size);
  }
  const created = await parse<Created>(
    await fetch(`/api/uploads/sessions/${encodeURIComponent(session.upload_id)}/complete${rerun ? "?rerun=1" : ""}`, { method: "POST", headers: keyHeaders(modelKey) }),
  ).finally(() => store?.removeItem(resumeKey(file)));
  return submitted(created);
}

function browserStore(): ResumeStore | undefined {
  try {
    return typeof window === "undefined" ? undefined : window.localStorage;
  } catch {
    return undefined;
  }
}

export async function submitFile(file: File, modelKey: string, options: SubmitOptions = {}): Promise<Submitted> {
  const store = "store" in options ? options.store : browserStore();
  const rerun = options.rerun === true;
  if (file.size > singleRequestBytes) return uploadInParts(file, modelKey, options.onProgress, store, rerun);
  const form = new FormData();
  form.append("file", file);
  return submitted(await parse<Created>(await fetch(rerun ? "/api/uploads?rerun=1" : "/api/uploads", { method: "POST", body: form, headers: keyHeaders(modelKey) })));
}

export async function uploadFile(file: File, modelKey: string, onProgress?: ProgressListener, store: ResumeStore | undefined = browserStore()): Promise<string> {
  const options: SubmitOptions = { store };
  if (onProgress) options.onProgress = onProgress;
  return (await submitFile(file, modelKey, options)).jobId;
}

const releaseLink = /^https:\/\/github\.com\/[A-Za-z0-9][A-Za-z0-9._-]*\/[A-Za-z0-9][A-Za-z0-9._-]*\/releases\/download\/[^/?#\s]+\/[^/?#\s]+$/;

export function isReleaseLink(value: string): boolean {
  return value.length <= 2048 && releaseLink.test(value.trim());
}

export async function submitLink(link: string, modelKey: string, rerun = false): Promise<Submitted> {
  const headers: Record<string, string> = { "Content-Type": "application/json" };
  if (modelKey !== "") headers["X-Model-Key"] = modelKey;
  const response = await fetch(rerun ? "/api/uploads/links?rerun=1" : "/api/uploads/links", { method: "POST", headers, body: JSON.stringify({ url: link.trim() }) });
  return submitted(await parse<Created>(response));
}

export function linkErrorText(error: unknown): string {
  if (!(error instanceof ApiError)) return "没有取到文件，请检查网络后再试。";
  switch (error.status) {
    case 400:
      return error.message.includes("key") ? "这把密钥的格式不对，或者服务器没有开启自带密钥。" : "只认 GitHub 发布页里的文件下载链接，形如 https://github.com/作者/仓库/releases/download/版本/文件名。";
    case 404:
      return "这台服务器没有开启按链接取文件，请直接上传。";
    case 502:
      return "没能从 GitHub 取到这个文件。请确认这个发布和文件存在，并且仓库是公开的。";
    case 504:
      return "下载花的时间太长了，过一会儿再试，或者直接上传文件。";
    case 503:
      return error.message.includes("download") ? "现在有别的下载在进行，半分钟后再试。" : "排队的人太多了，过一会儿再试。";
    default:
      return uploadErrorText(error);
  }
}

export async function retryJob(id: string, modelKey = ""): Promise<string> {
  const headers: Record<string, string> = modelKey === "" ? {} : { "X-Model-Key": modelKey };
  const created = await parse<Created>(await fetch(`/api/jobs/${encodeURIComponent(id)}/retry`, { method: "POST", headers }));
  return created.job_id;
}

export async function attachKey(id: string, modelKey: string): Promise<void> {
  await parse<Created>(await fetch(`/api/jobs/${encodeURIComponent(id)}/key`, { method: "POST", headers: { "X-Model-Key": modelKey } }));
}

export function attachErrorText(error: unknown): string {
  if (!(error instanceof ApiError)) return "没有提交成功，请检查网络后再试。";
  switch (error.status) {
    case 400:
      return "这个密钥的格式不对，或者这里没有开启自带密钥。";
    case 409:
      return "这个分析已经开始，或者已经在用自己的密钥了。";
    case 404:
      return "找不到这个分析，或者它不是你的。";
    default:
      return "没有提交成功，稍后再试。";
  }
}

export function retryErrorText(error: unknown): string {
  if (!(error instanceof ApiError)) return "没有重试成功，请检查网络后再试。";
  switch (error.status) {
    case 410:
      return "原始文件已经按期删除了，需要重新上传。";
    case 409:
      return "这个分析现在不能重试。";
    case 404:
      return "找不到这个分析，或者它不是你的。";
    case 429:
    case 503:
      return uploadErrorText(error);
    default:
      return "没有重试成功，过一会儿再试。";
  }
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
  links: boolean;
}

export async function fetchIntake(): Promise<Intake> {
  const body = await parse<{ queued?: unknown; accepted?: unknown; max_upload_bytes?: unknown; links?: unknown }>(await fetch("/api/queue", { cache: "no-store" }));
  return {
    queued: typeof body.queued === "number" ? body.queued : 0,
    accepted: Array.isArray(body.accepted) ? body.accepted.filter((item): item is string => typeof item === "string") : [],
    maxUploadBytes: typeof body.max_upload_bytes === "number" && body.max_upload_bytes > 0 ? body.max_upload_bytes : defaultMaxUploadBytes,
    links: body.links === true,
  };
}

export function earlierText(shared: boolean): { notice: string; open: string; again: string } {
  if (shared) return { notice: "这个文件已经有一张公开的地图了。", open: "直接打开", again: "仍然重新分析" };
  return { notice: "这个文件你之前分析过，已经有一份结果了。", open: "看那一份", again: "重新分析一遍" };
}

export function isFormatRefusal(error: unknown): boolean {
  return error instanceof ApiError && error.status === 415;
}

export function uploadErrorText(error: unknown): string {
  if (!(error instanceof ApiError)) return "上传没有成功，请检查网络后再试。";
  switch (error.status) {
    case 413:
      return "文件太大了，超过了这里的大小上限。";
    case 415:
      return unsupportedText(error.kind);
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
