import { platformOf, waitText } from "./format";
import type { AheadTask, ExpectedRange, PlatformState } from "./types";

export const flowSteps = ["上传", "校验", "排队", "沙箱", "分析", "脱敏", "完成"] as const;
export const queueStep = 2;

export interface QueueWords {
  headline: string;
  sub: string;
  ahead: number;
  eta: string;
  typical: string;
}

function minutes(seconds: number): string {
  return String(Math.round(seconds / 30) / 2);
}

export function rangeText(low: number, high: number): string {
  if (!Number.isFinite(low) || !Number.isFinite(high) || high <= 0) return "";
  if (high <= 60) return "不到 1 分钟";
  if (low >= high) return `约 ${minutes(high)} 分钟`;
  return `${minutes(Math.max(low, 30))}–${minutes(high)} 分钟`;
}

export function typicalText(expected: ExpectedRange | undefined, waitSeconds: number): string {
  if (expected === undefined) return "";
  const range = rangeText(expected.low, expected.high);
  if (range === "") return "";
  const basis = expected.measured ? "同类文件近期通常耗时" : "同类文件一般耗时";
  const whole = Math.max(1, Math.round((Math.max(waitSeconds, 0) + (expected.low + expected.high) / 2) / 60));
  return `${basis} ${range}，预计约 ${whole} 分钟后可查看完整报告。`;
}

function joined(prefix: string, range: string): string {
  if (range === "") return "";
  return /^\d/.test(range) ? `${prefix} ${range}` : `${prefix}${range}`;
}

export interface AheadRow {
  key: string;
  name: string;
  time: string;
  running: boolean;
  size: number;
}

const smallestDot = 8;
const largestDot = 16;
const longestShown = 1200;

export function dotSize(high: number): number {
  const share = Math.min(Math.max(high, 0), longestShown) / longestShown;
  return Math.round(smallestDot + (largestDot - smallestDot) * Math.sqrt(share));
}

export function aheadRows(ahead: readonly AheadTask[]): AheadRow[] {
  return ahead.map((task, index) => {
    const range = rangeText(task.low, task.high);
    return {
      key: `${index}-${task.kind}`,
      name: platformOf(task.kind),
      time: task.overdue ? "正在分析，比同类慢一些，还在跑" : joined(task.running ? "正在分析，还剩" : "预计", range),
      running: task.running,
      size: dotSize(task.high),
    };
  });
}

export function queueWords(position: number, waitSeconds: number, expected?: ExpectedRange, running = 0): QueueWords {
  const busy = running > 0 ? `，${running} 个分析中` : "";
  const typical = typicalText(expected, waitSeconds);
  const place = Math.max(1, Math.floor(position));
  const ahead = place - 1;
  const wait = waitText(waitSeconds).replace("预计约 ", "");
  if (ahead === 0) {
    return { headline: "即将开始。", sub: running > 0 ? "你排在队列首位，当前任务完成后即刻开始。" : "沙箱空闲后将立即开始。", ahead, eta: wait ? `约 ${wait}后开始` : "即将开始", typical };
  }
  return {
    headline: `当前排第 ${place} 位。`,
    sub: wait ? `前方还有 ${ahead} 个任务排队${busy}，预计约 ${wait}后开始。` : `前方还有 ${ahead} 个任务排队${busy}。`,
    ahead,
    eta: wait ? `约 ${wait}后开始` : "",
    typical,
  };
}

const minute = 60_000;
const hour = 60 * minute;
const day = 24 * hour;

export function waitedText(createdAt: string, now: number): string {
  const started = Date.parse(createdAt);
  if (!Number.isFinite(started) || now < started) return "";
  const elapsed = now - started;
  if (elapsed < minute) return "已等不到 1 分钟";
  if (elapsed < hour) return `已等 ${Math.floor(elapsed / minute)} 分钟`;
  if (elapsed < day) return `已等 ${Math.floor(elapsed / hour)} 小时`;
  return `已等 ${Math.floor(elapsed / day)} 天`;
}

export function deletionText(expiresAt: string | undefined, now: number): string {
  const at = expiresAt === undefined ? Number.NaN : Date.parse(expiresAt);
  if (!Number.isFinite(at)) return "到期自动删除";
  if (at <= now) return "分析结束后删除";
  const left = at - now;
  if (left < hour) return `约 ${Math.max(1, Math.round(left / minute))} 分钟后`;
  if (left < 2 * day) return `约 ${Math.round(left / hour)} 小时后`;
  return `约 ${Math.round(left / day)} 天后`;
}

export function orbitTurns(ahead: number): { ahead: number[]; self: number } {
  const shown = Math.max(0, Math.floor(ahead));
  const step = 1 / Math.max(shown + 1, 4);
  return { ahead: Array.from({ length: shown }, (_, index) => index * step), self: shown * step };
}

export function keySourceText(source: string | undefined): string {
  if (source === "user") return "你的密钥";
  if (source === "platform") return "平台额度";
  return "";
}

export function shortHash(sha256: string): string {
  return sha256.length > 16 ? `${sha256.slice(0, 8)}…${sha256.slice(-5)}` : sha256;
}

export function ownKeyOffer(waitSeconds: number, ownKeyWaitSeconds: number | undefined): string {
  if (ownKeyWaitSeconds === undefined || !Number.isFinite(ownKeyWaitSeconds)) return "";
  const switched = Math.max(ownKeyWaitSeconds, 0);
  const current = Math.max(waitSeconds, 0);
  if (switched < current) return switched === 0 ? "改走自带密钥通道，可立即开始。" : `改走自带密钥通道，${waitText(switched)}。`;
  if (switched > current) return `需排在平台额度任务之后，${waitText(switched)}。`;
  return "预计等待时间不变。";
}

export interface PublicQueue {
  queued: number;
  running: number | undefined;
  waitSeconds: number | undefined;
  ownKeyWaitSeconds: number | undefined;
  platform?: PlatformState | undefined;
}

export interface PlatformHold {
  pill: string;
  headline: string;
  sub: string;
  eta: string;
  offer: string;
}

export function platformHold(state: PlatformState | undefined): PlatformHold | undefined {
  if (state === "paused") {
    return {
      pill: "平台额度暂停",
      headline: "平台模型额度暂时不可用，任务已保留。",
      sub: "与你的文件无关。额度恢复后自动开始，无需重新上传；排队位置不变，期间不会产生任何费用。",
      eta: "等待平台额度恢复",
      offer: "不想等？换成你自己的 ZenMux 密钥，立即开始。",
    };
  }
  if (state === "offline") {
    return {
      pill: "分析机离线",
      headline: "平台分析机暂时离线，任务已保留。",
      sub: "与你的文件无关。分析机恢复后自动开始，无需重新上传；排队位置不变。",
      eta: "等待分析机恢复",
      offer: "不想等？换成你自己的 ZenMux 密钥，立即开始。",
    };
  }
  return undefined;
}

function startText(seconds: number): string {
  return seconds > 0 ? `${waitText(seconds)}后开始` : "马上就能开始";
}

export function publicQueueText(queue: PublicQueue | undefined, ownKey: boolean): string {
  if (queue === undefined) return "";
  if (!ownKey && queue.platform === "paused") return "平台模型额度暂时不可用：现在上传会先排队，恢复后自动开始；急用请改用自己的密钥。";
  if (!ownKey && queue.platform === "offline") return "平台分析机暂时离线：现在上传会先排队，恢复后自动开始；急用请改用自己的密钥。";
  if (queue.running === undefined || queue.waitSeconds === undefined) {
    return queue.queued === 0 ? "当前无需排队。" : `前方还有 ${queue.queued} 个任务。`;
  }
  if (queue.running === 0 && queue.queued === 0) return "当前空闲，上传后马上开始。";
  const wait = ownKey ? queue.ownKeyWaitSeconds ?? queue.waitSeconds : queue.waitSeconds;
  return `正在分析 ${queue.running} 个、排队 ${queue.queued} 个，现在上传${startText(wait)}。`;
}

