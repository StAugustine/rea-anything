import type { JobStatus } from "./types";

const units = ["B", "KB", "MB", "GB"] as const;

export function formatBytes(bytes: number): string {
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit += 1;
  }
  const digits = unit === 0 || value >= 100 ? 0 : 1;
  return `${value.toFixed(digits)} ${units[unit] ?? "B"}`;
}

export function platformOf(kind: string): string {
  return kind === "apk" ? "Android" : kind.toUpperCase();
}

export function initialOf(name: string): string {
  const first = Array.from(name.trim())[0];
  return first ? first.toUpperCase() : "?";
}

export function formatDate(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "";
  return `${date.getMonth() + 1} 月 ${date.getDate()} 日`;
}

const stopped: Partial<Record<JobStatus, string>> = {
  failed: "分析没有完成",
  budget_exceeded: "到达费用上限，已提前结束",
  step_limit: "到达步数上限，已提前结束",
  token_limit: "到达用量上限，已提前结束",
  timeout: "到达时间上限，已提前结束",
};

export function stoppedReason(status: JobStatus): string | undefined {
  return stopped[status];
}

export function confidenceText(confidence: string): string {
  if (confidence === "observed") return "直接读到";
  if (confidence === "inferred") return "由观察推断";
  return "猜测";
}

const categoryNames: Record<string, string> = {
  identity: "身份",
  permission: "权限",
  component: "组件",
  network: "网络",
  storage: "存储",
  crypto: "加密",
  sensor: "传感器",
  third_party: "第三方",
  native: "原生库",
  behavior: "行为",
  risk: "值得注意",
};

export function categoryName(category: string): string {
  return categoryNames[category] ?? category;
}
