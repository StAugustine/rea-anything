import { formatBytes } from "./format";

export type PrepPhase = "unpack" | "transfer" | "sandbox";

export interface PrepEvent {
  phase: PrepPhase;
  done: number;
  total: number;
}

export interface PrepSample {
  at: number;
  done: number;
}

const phases: ReadonlySet<string> = new Set(["unpack", "transfer", "sandbox"]);
const mostSamples = 12;
const rateWindowMs = 6000;

function count(value: unknown): number | undefined {
  return typeof value === "number" && Number.isFinite(value) && value >= 0 ? Math.floor(value) : undefined;
}

export function prepOf(value: unknown): PrepEvent | undefined {
  if (value === null || typeof value !== "object") return undefined;
  const candidate = value as Partial<Record<keyof PrepEvent, unknown>>;
  const done = count(candidate.done);
  const total = count(candidate.total);
  if (typeof candidate.phase !== "string" || !phases.has(candidate.phase) || done === undefined || total === undefined) return undefined;
  return { phase: candidate.phase as PrepPhase, done: Math.min(done, total), total };
}

export function nextSamples(samples: readonly PrepSample[], prep: PrepEvent, at: number): PrepSample[] {
  if (prep.phase !== "transfer") return [];
  const last = samples.at(-1);
  const sample = { at, done: prep.done };
  if (last && prep.done < last.done) return [sample];
  const kept = [...samples, sample].filter((item) => at - item.at <= rateWindowMs);
  if (kept.length < 2 && last) return [last, sample];
  return kept.slice(-mostSamples);
}

export function rateOf(samples: readonly PrepSample[]): number {
  const first = samples[0];
  const last = samples.at(-1);
  if (!first || !last || last.at <= first.at) return 0;
  return Math.max(0, ((last.done - first.done) * 1000) / (last.at - first.at));
}

export function shareOf(prep: PrepEvent | undefined): number {
  if (!prep) return 0;
  if (prep.phase === "sandbox") return 1;
  if (prep.phase !== "transfer" || prep.total <= 0) return 0;
  return Math.min(1, prep.done / prep.total);
}

export type PrepStep = "unpack" | "transfer" | "verify" | "sandbox";

export function stepsOf(sawUnpack: boolean): PrepStep[] {
  return sawUnpack ? ["unpack", "transfer", "verify", "sandbox"] : ["transfer", "verify", "sandbox"];
}

export const stepNames: Record<PrepStep, string> = {
  unpack: "拆包识别",
  transfer: "送入沙箱",
  verify: "核对指纹",
  sandbox: "启动容器",
};

export function currentStep(prep: PrepEvent | undefined): PrepStep | undefined {
  if (!prep) return undefined;
  if (prep.phase === "unpack") return "unpack";
  if (prep.phase === "sandbox") return "sandbox";
  return prep.total > 0 && prep.done >= prep.total ? "verify" : "transfer";
}

function durationText(seconds: number): string {
  if (seconds < 1) return "即将完成";
  if (seconds < 60) return `约 ${Math.ceil(seconds)} 秒`;
  const minutes = Math.ceil(seconds / 60);
  return minutes < 60 ? `约 ${minutes} 分钟` : "超过一小时";
}

export function rateText(bytesPerSecond: number): string {
  return bytesPerSecond > 0 ? `${formatBytes(bytesPerSecond)}/s` : "";
}

export function etaText(prep: PrepEvent | undefined, bytesPerSecond: number): string {
  if (!prep || prep.phase !== "transfer" || bytesPerSecond <= 0) return "";
  return durationText(Math.max(0, prep.total - prep.done) / bytesPerSecond);
}

export function prepTitle(prep: PrepEvent | undefined): string {
  switch (currentStep(prep)) {
    case "unpack":
      return "正在拆开安装包，找出主程序";
    case "transfer":
      return "正在把样本送进隔离沙箱";
    case "verify":
      return "样本已送达，正在核对指纹";
    case "sandbox":
      return "沙箱就位，正在启动分析引擎";
    default:
      return "正在分配隔离沙箱";
  }
}

export function prepReading(prep: PrepEvent | undefined): string {
  if (prep?.phase === "transfer" && prep.total > 0 && prep.done < prep.total) {
    return `正在传输样本 · ${Math.floor(shareOf(prep) * 100)}%`;
  }
  return prepTitle(prep);
}

export function bytesText(prep: PrepEvent): string {
  return `${formatBytes(prep.done)} / ${formatBytes(prep.total)}`;
}

export function filledCells(prep: PrepEvent | undefined, cells: number): number {
  return Math.floor(shareOf(prep) * cells);
}
