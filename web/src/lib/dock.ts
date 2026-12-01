import { formatBytes } from "./format";
import { isTerminal, type Listing } from "./types";

export type DockTone = "queued" | "running" | "done" | "ended";

export interface DockView {
  id: string;
  name: string;
  tone: DockTone;
  title: string;
  detail: string;
  more: number;
}

export function activeIds(items: readonly Listing[]): string[] {
  return items.filter((item) => !isTerminal(item.status)).map((item) => item.id);
}

function newestFirst(a: Listing, b: Listing): number {
  return Date.parse(b.created_at) - Date.parse(a.created_at);
}

function findingsText(count: number): string {
  return count > 0 ? `已有 ${count} 条发现` : "正在读代码";
}

export function dockView(items: readonly Listing[], watched: ReadonlySet<string>, dismissed: ReadonlySet<string>, pathname: string): DockView | undefined {
  const active = items.filter((item) => !isTerminal(item.status)).sort(newestFirst);
  const finished = items.filter((item) => isTerminal(item.status) && watched.has(item.id) && !dismissed.has(item.id)).sort(newestFirst);
  const primary = active[0] ?? finished[0];
  if (primary === undefined || pathname === `/jobs/${primary.id}`) return undefined;
  const name = primary.app_name ?? `${primary.kind.toUpperCase()} · ${formatBytes(primary.size)}`;
  const more = active.length + finished.length - 1;
  const count = primary.categories.length;
  if (primary.status === "queued") return { id: primary.id, name, tone: "queued", title: "排队中", detail: "轮到后自动开始", more };
  if (primary.status === "running") return { id: primary.id, name, tone: "running", title: "分析中", detail: findingsText(count), more };
  if (primary.status === "completed") return { id: primary.id, name, tone: "done", title: "分析完成", detail: count > 0 ? `${count} 条发现，点开看地图` : "点开查看报告", more };
  return { id: primary.id, name, tone: "ended", title: "分析已结束", detail: "点开查看结果", more };
}
