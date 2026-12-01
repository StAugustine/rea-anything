import { clusterOf, countTrios, isCategory, isNotable, trioNames, trioOf, trios, type Trio } from "./clusters";
import { checkName } from "./origin-names";
import { prepReading, type PrepEvent } from "./prep";
import type { ActivityEvent, Finding, JobStatus } from "./types";

export type ViewFilter = "all" | Trio | "notable";

export interface FilterOption {
  id: ViewFilter;
  name: string;
  count: number;
}

export function filterOptions(findings: readonly Finding[]): FilterOption[] {
  const counts = countTrios(findings);
  const options: FilterOption[] = [
    { id: "all", name: "全部", count: counts.own + counts.out + counts.perm },
    ...trios.map((trio) => ({ id: trio, name: trioNames[trio], count: counts[trio] })),
  ];
  if (counts.notable > 0) options.push({ id: "notable", name: "值得注意", count: counts.notable });
  return options;
}

export function matchesView(finding: Finding, filter: ViewFilter): boolean {
  if (filter === "all") return true;
  if (!isCategory(finding.category)) return false;
  return filter === "notable" ? isNotable(finding.category) : trioOf(finding.category) === filter;
}

function pad(value: number): string {
  return String(value).padStart(2, "0");
}

export function clockText(startedAt: string | undefined, until: number): string {
  const started = startedAt === undefined ? Number.NaN : Date.parse(startedAt);
  if (!Number.isFinite(started) || until < started) return "";
  const seconds = Math.floor((until - started) / 1000);
  const hours = Math.floor(seconds / 3600);
  const rest = `${pad(Math.floor((seconds % 3600) / 60))}:${pad(seconds % 60)}`;
  return hours > 0 ? `${hours}:${rest}` : rest;
}

export function spendText(usd: number): string {
  if (!Number.isFinite(usd) || usd <= 0) return "$0.00";
  return usd < 0.01 ? `$${usd.toFixed(4)}` : `$${usd.toFixed(2)}`;
}

const quietTools: ReadonlySet<string> = new Set(["emit_finding", "other"]);

export function readingText(status: JobStatus, activity: ActivityEvent | undefined, latest: Finding | undefined, prep?: PrepEvent): string {
  if (status !== "running") return "已结束，沙箱已销毁";
  if (activity && !quietTools.has(activity.tool)) {
    const what = checkName(activity.tool);
    const verb = activity.in_flight ? "正在执行" : "已完成";
    return activity.symbol ? `${verb}：${what} · ${activity.symbol}` : `${verb}：${what}`;
  }
  if (latest) return `最新发现：${latest.label}`;
  return prep ? prepReading(prep) : "正在初始化沙箱";
}

const statusNames: Record<JobStatus, string> = {
  queued: "排队中",
  running: "分析中",
  completed: "完成",
  failed: "未完成",
  budget_exceeded: "提前结束",
  step_limit: "提前结束",
  token_limit: "提前结束",
  timeout: "提前结束",
};

export type Tone = "wait" | "run" | "done" | "early" | "none";

export function statusName(status: JobStatus): string {
  return statusNames[status];
}

export function toneOf(status: JobStatus, findings: number): Tone {
  if (status === "queued") return "wait";
  if (status === "running") return "run";
  if (status === "completed") return "done";
  return findings > 0 ? "early" : "none";
}

export function eyebrowText(status: JobStatus, findings: number, latest: Finding | undefined): string {
  if (status === "running" && latest) {
    const cluster = isCategory(latest.category) ? clusterOf(latest.category).name : latest.category;
    return `刚读到 · #${latest.seq} · ${cluster}`;
  }
  return `${statusName(status)} · ${findings} 个发现`;
}

const clauseEnd = /[。；;！？!?]/;
const mostHeadlineRunes = 60;

export function headlineOf(finding: Finding): string {
  const clause = finding.summary.split(clauseEnd)[0]?.trim() ?? "";
  if (clause === "" || clause === finding.label) return finding.label;
  const runes = [...clause];
  const short = runes.length > mostHeadlineRunes ? `${runes.slice(0, mostHeadlineRunes).join("")}…` : clause;
  return `${finding.label}：${short}`;
}

export function confidenceName(confidence: string): string {
  if (confidence === "observed") return "实证";
  if (confidence === "inferred") return "推断";
  return "猜测";
}
