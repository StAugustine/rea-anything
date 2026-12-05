import { nextSamples, prepOf, type PrepEvent, type PrepSample } from "./prep";
import { laterStage } from "./stage";
import { platformStateOf, type ActivityEvent, type AheadTask, type ExpectedRange, type Finding, type Job, type JobStatus, type PlatformState, type StatusEvent } from "./types";

export interface LiveState {
  status: JobStatus;
  queuePosition: number;
  waitSeconds: number;
  platformState: PlatformState | undefined;
  expected: ExpectedRange | undefined;
  ahead: AheadTask[];
  stage: number;
  startedAt: string | undefined;
  steps: number;
  spentUsd: number;
  activity: ActivityEvent | undefined;
  prep: PrepEvent | undefined;
  sawUnpack: boolean;
  prepSamples: PrepSample[];
  findings: Finding[];
}

export type LiveEvent =
  | { kind: "status"; data: StatusEvent }
  | { kind: "finding"; data: Finding }
  | { kind: "activity"; data: ActivityEvent }
  | { kind: "prep"; data: PrepEvent };

export function initialLive(job: Job): LiveState {
  return {
    status: job.status,
    queuePosition: job.queue_position,
    waitSeconds: job.wait_seconds ?? 0,
    platformState: platformStateOf(job.platform_state),
    expected: expectedOf(job.expected),
    ahead: aheadOf(job.ahead),
    stage: 0,
    startedAt: job.started_at,
    steps: job.steps,
    spentUsd: job.spent_usd,
    activity: undefined,
    prep: undefined,
    sawUnpack: false,
    prepSamples: [],
    findings: job.findings,
  };
}

const kindName = /^[a-z0-9]{1,16}$/;
const mostAhead = 8;

function seconds(value: unknown): number | undefined {
  return typeof value === "number" && Number.isFinite(value) && value >= 0 ? value : undefined;
}

export function expectedOf(value: unknown): ExpectedRange | undefined {
  if (value === null || typeof value !== "object") return undefined;
  const candidate = value as Partial<ExpectedRange>;
  const low = seconds(candidate.low);
  const high = seconds(candidate.high);
  if (low === undefined || high === undefined || high <= 0 || low > high) return undefined;
  return { low, high, measured: candidate.measured === true };
}

export function aheadOf(value: unknown): AheadTask[] {
  if (!Array.isArray(value)) return [];
  const tasks: AheadTask[] = [];
  for (const item of value.slice(0, mostAhead)) {
    const range = expectedOf(item);
    const kind = (item as Partial<AheadTask> | null)?.kind;
    if (range === undefined || typeof kind !== "string" || !kindName.test(kind)) continue;
    tasks.push({ kind, low: range.low, high: range.high, running: (item as Partial<AheadTask>).running === true, overdue: (item as Partial<AheadTask>).overdue === true });
  }
  return tasks;
}

export function applyLive(state: LiveState, event: LiveEvent, now: number = Date.now()): LiveState {
  if (event.kind === "status") {
    const running = event.data.status === "running";
    return {
      ...state,
      startedAt: state.startedAt ?? (running ? new Date(now).toISOString() : undefined),
      status: event.data.status,
      queuePosition: event.data.queue_position,
      waitSeconds: event.data.wait_seconds ?? 0,
      platformState: event.data.platform_state,
      expected: event.data.expected,
      ahead: event.data.ahead ?? [],
      steps: event.data.steps,
      spentUsd: event.data.spent_usd,
      activity: running ? state.activity : undefined,
      prep: running ? state.prep : undefined,
      prepSamples: running ? state.prepSamples : [],
    };
  }
  if (event.kind === "prep") {
    if (state.status !== "running") return state;
    return { ...state, prep: event.data, sawUnpack: state.sawUnpack || event.data.phase === "unpack", prepSamples: nextSamples(state.prepSamples, event.data, now) };
  }
  if (event.kind === "activity") return state.status === "running" ? { ...state, activity: event.data, stage: laterStage(state.stage, event.data) } : state;
  if (state.findings.some((item) => item.seq === event.data.seq)) return state;
  const findings = [...state.findings, event.data].sort((a, b) => a.seq - b.seq);
  return { ...state, findings };
}

const toolName = /^[a-z][a-z0-9_]{0,63}$/;
const symbolName = /^[A-Za-z0-9_$.:]{1,120}$/;

export type LiveKind = "status" | "finding" | "activity" | "prep";

export function parseEvent(kind: LiveKind, raw: string): LiveEvent | undefined {
  try {
    const data: unknown = JSON.parse(raw);
    if (typeof data !== "object" || data === null) return undefined;
    if (kind === "prep") {
      const prep = prepOf(data);
      return prep ? { kind, data: prep } : undefined;
    }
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
      const status: StatusEvent = { status: candidate.status, queue_position: candidate.queue_position, wait_seconds: wait, ahead: aheadOf(candidate.ahead), steps: candidate.steps ?? 0, spent_usd: candidate.spent_usd ?? 0 };
      const expected = expectedOf(candidate.expected);
      if (expected !== undefined) status.expected = expected;
      const platform = platformStateOf(candidate.platform_state);
      if (platform !== undefined) status.platform_state = platform;
      return { kind, data: status };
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
