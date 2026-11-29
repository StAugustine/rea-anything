import { rangeText } from "./queue-view";
import { statusName } from "./progress";
import type { ActivityEvent, ExpectedRange, JobStatus } from "./types";

export const stages = ["准备", "载入代码", "阅读", "整理"] as const;

const quietTools: ReadonlySet<string> = new Set(["emit_finding", "write_overview", "other"]);
const step = 30;

export function isFirstLoad(activity: ActivityEvent | undefined): boolean {
  return activity !== undefined && activity.in_flight && activity.calls === 0 && !quietTools.has(activity.tool);
}

export function stageOf(activity: ActivityEvent | undefined): number {
  if (activity === undefined) return 0;
  if (activity.tool === "write_overview") return 3;
  if (isFirstLoad(activity)) return 1;
  if (activity.calls === 0 && !activity.in_flight) return 0;
  return 2;
}

export function laterStage(previous: number, activity: ActivityEvent | undefined): number {
  return Math.max(previous, stageOf(activity));
}

export const indexingAfterSeconds = 45;

export function isIndexing(activity: ActivityEvent | undefined, quietSeconds: number): boolean {
  if (activity === undefined || quietTools.has(activity.tool)) return false;
  return isFirstLoad(activity) || (activity.in_flight && quietSeconds >= indexingAfterSeconds);
}

export interface Remaining {
  text: string;
  overdue: boolean;
  share: number;
}

export function remaining(expected: ExpectedRange | undefined, elapsedSeconds: number): Remaining {
  if (expected === undefined || expected.high <= 0 || !Number.isFinite(elapsedSeconds) || elapsedSeconds < 0) return { text: "", overdue: false, share: 0 };
  if (elapsedSeconds >= expected.high) return { text: "比同类慢一些，还在跑", overdue: true, share: 1 };
  const up = (seconds: number) => Math.ceil(Math.max(seconds, 0) / step) * step;
  const highLeft = up(expected.high - elapsedSeconds);
  const range = elapsedSeconds >= expected.low && highLeft > 60 ? `不到 ${highLeft / 60} 分钟` : rangeText(up(expected.low - elapsedSeconds), highLeft);
  const text = /^\d/.test(range) ? `预计还要 ${range}` : `预计还要${range}`;
  return { text, overdue: false, share: (Math.floor(elapsedSeconds / step) * step) / expected.high };
}

export function quietText(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 60) return "已经有一阵";
  const minutes = Math.floor(seconds / 60);
  return minutes < 60 ? `已经 ${minutes} 分钟` : "已经一个多小时";
}

export function elapsedSeconds(startedAt: string | undefined, now: number | undefined): number {
  const started = startedAt === undefined ? Number.NaN : Date.parse(startedAt);
  if (now === undefined || !Number.isFinite(started) || now < started) return Number.NaN;
  return Math.floor((now - started) / 1000);
}

export function tabTitle(status: JobStatus, queuePosition: number, findings: number, name: string): string {
  if (status === "queued") return `(第 ${Math.max(1, Math.floor(queuePosition))} 位) ${name}`;
  if (status === "running") return `(${findings}) 正在读 · ${name}`;
  if (status === "completed") return `✓ 完成 · ${name}`;
  return `${statusName(status)} · ${name}`;
}

export interface Notice {
  title: string;
  body: string;
}

export function noticeFor(previous: JobStatus, next: JobStatus, name: string): Notice | undefined {
  if (previous === next) return undefined;
  if (previous === "queued" && next === "running") return { title: `开始分析了 · ${name}`, body: "轮到你了，地图正在生长。" };
  if (previous !== "queued" && previous !== "running") return undefined;
  if (next === "completed") return { title: `✓ 完成 · ${name}`, body: "地图画完了，回来看看。" };
  if (next === "queued" || next === "running") return undefined;
  return { title: `${statusName(next)} · ${name}`, body: "分析停下了，已经找到的发现都保留着，回来看看。" };
}
