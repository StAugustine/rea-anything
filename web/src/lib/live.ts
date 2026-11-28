import { groupOfCategory, type Group } from "./map";
import type { Finding, Job, JobStatus, StatusEvent } from "./types";

export interface LiveState {
  status: JobStatus;
  queuePosition: number;
  waitSeconds: number;
  steps: number;
  findings: Finding[];
}

export type LiveEvent =
  | { kind: "status"; data: StatusEvent }
  | { kind: "finding"; data: Finding };

export function initialLive(job: Job): LiveState {
  return { status: job.status, queuePosition: job.queue_position, waitSeconds: job.wait_seconds ?? 0, steps: job.steps, findings: job.findings };
}

export function applyLive(state: LiveState, event: LiveEvent): LiveState {
  if (event.kind === "status") {
    return { ...state, status: event.data.status, queuePosition: event.data.queue_position, waitSeconds: event.data.wait_seconds ?? 0, steps: event.data.steps };
  }
  if (state.findings.some((item) => item.seq === event.data.seq)) return state;
  const findings = [...state.findings, event.data].sort((a, b) => a.seq - b.seq);
  return { ...state, findings };
}

export function parseEvent(kind: "status" | "finding", raw: string): LiveEvent | undefined {
  try {
    const data: unknown = JSON.parse(raw);
    if (typeof data !== "object" || data === null) return undefined;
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
