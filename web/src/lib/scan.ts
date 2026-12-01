import { checkName } from "./origin-names";
import type { ActivityEvent } from "./types";

export type SectorId = "own" | "out" | "perm";

export interface Sector {
  id: SectorId;
  name: string;
  from: number;
  to: number;
}

export const sectors: readonly Sector[] = [
  { id: "own", name: "自有代码与数据", from: 150, to: 270 },
  { id: "out", name: "网络与第三方", from: 290, to: 410 },
  { id: "perm", name: "权限与签名", from: 30, to: 130 },
];

export interface Ping {
  key: string;
  angle: number;
  radius: number;
  label: string;
}

function hash(text: string): number {
  let value = 2166136261;
  for (let index = 0; index < text.length; index += 1) {
    value ^= text.charCodeAt(index);
    value = Math.imul(value, 16777619);
  }
  return value >>> 0;
}

export function pingOf(activity: ActivityEvent): Ping | undefined {
  if (activity.tool === "other" || activity.tool === "emit_finding" || activity.tool === "write_overview") return undefined;
  const key = `${activity.tool}:${activity.symbol ?? ""}:${activity.calls}:${activity.in_flight ? 1 : 0}`;
  const spread = hash(key);
  const sector = sectors[spread % sectors.length] ?? sectors[0];
  if (!sector) return undefined;
  const span = sector.to - sector.from - 16;
  const angle = (sector.from + 8 + ((spread >>> 3) % 1000) / 1000 * span) % 360;
  const radius = 0.36 + ((spread >>> 13) % 1000) / 1000 * 0.38;
  return { key, angle, radius, label: activity.symbol ?? checkName(activity.tool) };
}

export function remember(pings: readonly Ping[], next: Ping | undefined, keep: number): Ping[] {
  if (!next || pings.some((ping) => ping.key === next.key)) return [...pings];
  return [...pings, next].slice(-keep);
}

export function pointAt(angle: number, radius: number): { x: number; y: number } {
  const radians = (angle * Math.PI) / 180;
  return { x: 50 + Math.cos(radians) * radius * 50, y: 50 + Math.sin(radians) * radius * 50 };
}

export function arcPath(from: number, to: number, radius: number): string {
  const start = pointAt(from, radius);
  const end = pointAt(to, radius);
  const large = to - from > 180 ? 1 : 0;
  return `M ${start.x.toFixed(3)} ${start.y.toFixed(3)} A ${radius * 50} ${radius * 50} 0 ${large} 1 ${end.x.toFixed(3)} ${end.y.toFixed(3)}`;
}
