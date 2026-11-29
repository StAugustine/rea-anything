import { countTrios, isCategory, isNotable, trioOf, type Trio } from "./clusters";
import type { Finding, Overview } from "./types";

export type LensId = "all" | "structure" | "connections" | "permissions" | "lessons";

export interface LensView {
  id: LensId;
  label: string;
  eyebrow: string;
  title: string;
  body: string;
  shows: Trio | "notable" | undefined;
}

function overall(findings: readonly Finding[], overview: Overview | undefined, name: string): LensView {
  const counts = countTrios(findings);
  const parts = [`${findings.length} 个节点里，${counts.own} 个是它自己的代码与数据`, `${counts.out} 个连向网络或第三方`, `${counts.perm} 项权限与签名`];
  if (counts.notable > 0) parts.push(`其中 ${counts.notable} 处值得注意`);
  return {
    id: "all",
    label: "全貌",
    eyebrow: "一句话",
    title: overview?.app_name ?? name,
    body: `${parts.join("，")}。${overview ? "切换上面的镜头，一次只看一件事。" : ""}`,
    shows: undefined,
  };
}

export function buildLenses(findings: readonly Finding[], overview: Overview | undefined, name = "这个应用"): LensView[] {
  const lenses = [overall(findings, overview, name)];
  if (!overview) return lenses;
  lenses.push(
    { id: "structure", label: "结构", eyebrow: "01 · 它怎么搭的", title: overview.structure.title, body: overview.structure.body, shows: "own" },
    { id: "connections", label: "连接", eyebrow: "02 · 它连了谁", title: overview.connections.title, body: overview.connections.body, shows: "out" },
    { id: "permissions", label: "权限", eyebrow: "03 · 它要了什么", title: overview.permissions.title, body: overview.permissions.body, shows: "perm" },
    { id: "lessons", label: "值得学的", eyebrow: "04 · 值得学的", title: overview.lessons.title, body: overview.lessons.body, shows: "notable" },
  );
  return lenses;
}

export function inLens(finding: Finding, lens: LensView): boolean {
  if (lens.shows === undefined) return true;
  if (!isCategory(finding.category)) return false;
  return lens.shows === "notable" ? isNotable(finding.category) : trioOf(finding.category) === lens.shows;
}

export function lensCount(findings: readonly Finding[], lens: LensView): number {
  return findings.filter((finding) => inLens(finding, lens)).length;
}

export function mutedInLens(findings: readonly Finding[], lens: LensView | undefined): Set<number> {
  if (lens === undefined || lensCount(findings, lens) === 0) return new Set();
  return new Set(findings.filter((finding) => !inLens(finding, lens)).map((finding) => finding.seq));
}
