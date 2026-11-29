import { groupOfCategory, type Group } from "./map";
import type { ActivityEvent, Finding, Job, JobStatus, StatusEvent } from "./types";

export interface LiveState {
  status: JobStatus;
  queuePosition: number;
  waitSeconds: number;
  steps: number;
  spentUsd: number;
  activity: ActivityEvent | undefined;
  findings: Finding[];
}

export type LiveEvent =
  | { kind: "status"; data: StatusEvent }
  | { kind: "finding"; data: Finding }
  | { kind: "activity"; data: ActivityEvent };

export function initialLive(job: Job): LiveState {
  return {
    status: job.status,
    queuePosition: job.queue_position,
    waitSeconds: job.wait_seconds ?? 0,
    steps: job.steps,
    spentUsd: job.spent_usd,
    activity: undefined,
    findings: job.findings,
  };
}

export function applyLive(state: LiveState, event: LiveEvent): LiveState {
  if (event.kind === "status") {
    const running = event.data.status === "running";
    return {
      ...state,
      status: event.data.status,
      queuePosition: event.data.queue_position,
      waitSeconds: event.data.wait_seconds ?? 0,
      steps: event.data.steps,
      spentUsd: event.data.spent_usd,
      activity: running ? state.activity : undefined,
    };
  }
  if (event.kind === "activity") return state.status === "running" ? { ...state, activity: event.data } : state;
  if (state.findings.some((item) => item.seq === event.data.seq)) return state;
  const findings = [...state.findings, event.data].sort((a, b) => a.seq - b.seq);
  return { ...state, findings };
}

const toolName = /^[a-z][a-z0-9_]{0,63}$/;
const symbolName = /^[A-Za-z0-9_$.:]{1,120}$/;

export function parseEvent(kind: "status" | "finding" | "activity", raw: string): LiveEvent | undefined {
  try {
    const data: unknown = JSON.parse(raw);
    if (typeof data !== "object" || data === null) return undefined;
    if (kind === "activity") {
      const candidate = data as Partial<ActivityEvent>;
      if (typeof candidate.tool !== "string" || !toolName.test(candidate.tool)) return undefined;
      const activity: ActivityEvent = { tool: candidate.tool, in_flight: candidate.in_flight === true, calls: typeof candidate.calls === "number" && candidate.calls >= 0 ? candidate.calls : 0 };
      if (typeof candidate.symbol === "string" && symbolName.test(candidate.symbol)) activity.symbol = candidate.symbol;
      return { kind, data: activity };
    }
    if (kind === "status") {
      const candidate = data as Partial<StatusEvent>;
      if (typeof candidate.status !== "string" || typeof candidate.queue_position !== "number") return undefined;
      const wait = typeof candidate.wait_seconds === "number" && candidate.wait_seconds > 0 ? candidate.wait_seconds : 0;
      return { kind, data: { status: candidate.status, queue_position: candidate.queue_position, wait_seconds: wait, steps: candidate.steps ?? 0, spent_usd: candidate.spent_usd ?? 0 } };
    }
    const candidate = data as Partial<Finding>;
    if (typeof candidate.seq !== "number" || typeof candidate.label !== "string" || typeof candidate.category !== "string" || !Array.isArray(candidate.evidence)) {
      return undefined;
    }
    return { kind, data: candidate as Finding };
  } catch {
    return undefined;
  }
}

export interface GroupCounts {
  own: number;
  third: number;
  perm: number;
  risk: number;
}

export function countGroups(findings: readonly Finding[]): GroupCounts {
  const counts: GroupCounts = { own: 0, third: 0, perm: 0, risk: 0 };
  for (const item of findings) {
    counts[groupOfCategory(item.category)] += 1;
  }
  return counts;
}

export type Filter = "all" | Group;

export function matchesFilter(finding: Finding, filter: Filter): boolean {
  return filter === "all" || groupOfCategory(finding.category) === filter;
}
