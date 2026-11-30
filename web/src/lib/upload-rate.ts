import { formatBytes } from "./format";

export interface RateSample {
  at: number;
  bytes: number;
}

export interface UploadView {
  percent: number;
  sentBytes: number;
  totalBytes: number;
  bytesPerSecond: number | undefined;
  remainingSeconds: number | undefined;
}

const windowMs = 4000;
const minimumSpanMs = 600;

export function addSample(samples: readonly RateSample[], sample: RateSample): RateSample[] {
  const last = samples[samples.length - 1];
  if (last && last.bytes > sample.bytes) return [sample];
  return [...samples.filter((item) => sample.at - item.at <= windowMs), sample];
}

export function rateOf(samples: readonly RateSample[]): number | undefined {
  const first = samples[0];
  const last = samples[samples.length - 1];
  if (!first || !last) return undefined;
  const span = last.at - first.at;
  if (span < minimumSpanMs) return undefined;
  return ((last.bytes - first.bytes) * 1000) / span;
}

export function uploadView(samples: readonly RateSample[], totalBytes: number): UploadView {
  const sentBytes = Math.min(samples[samples.length - 1]?.bytes ?? 0, totalBytes);
  const percent = totalBytes > 0 ? Math.floor((sentBytes / totalBytes) * 100) : 0;
  const rate = rateOf(samples);
  const bytesPerSecond = rate !== undefined && rate > 0 ? rate : undefined;
  const remainingSeconds = bytesPerSecond ? Math.max(0, (totalBytes - sentBytes) / bytesPerSecond) : undefined;
  return { percent, sentBytes, totalBytes, bytesPerSecond, remainingSeconds };
}

export function speedText(bytesPerSecond: number | undefined): string {
  return bytesPerSecond === undefined ? "正在测速" : `${formatBytes(bytesPerSecond)}/s`;
}

export function remainingText(seconds: number | undefined): string {
  if (seconds === undefined || !Number.isFinite(seconds)) return "";
  if (seconds < 5) return "即将完成";
  if (seconds < 60) return `剩余约 ${Math.ceil(seconds / 5) * 5} 秒`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) {
    const rest = Math.round((seconds % 60) / 10) * 10;
    return rest > 0 && rest < 60 ? `剩余约 ${minutes} 分 ${rest} 秒` : `剩余约 ${minutes} 分钟`;
  }
  return `剩余约 ${Math.round((minutes / 60) * 10) / 10} 小时`;
}

export function progressDetail(view: UploadView): string {
  const parts = [`${formatBytes(view.sentBytes)} / ${formatBytes(view.totalBytes)}`];
  if (view.sentBytes < view.totalBytes) {
    parts.push(speedText(view.bytesPerSecond));
    const remaining = remainingText(view.remainingSeconds);
    if (remaining) parts.push(remaining);
  }
  return parts.join(" · ");
}
