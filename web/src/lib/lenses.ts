import { countGroups } from "./live";
import { groupOfCategory, type Group } from "./map";
import type { Finding, Overview } from "./types";

export type LensId = "all" | "structure" | "connections" | "permissions" | "lessons";

export interface LensView {
  id: LensId;
  label: string;
  eyebrow: string;
  title: string;
  body: string;
  groups: readonly Group[] | undefined;
}

const everything: readonly Group[] | undefined = undefined;

function overall(findings: readonly Finding[], overview: Overview | undefined): LensView {
  const counts = countGroups(findings);
  const parts = [`${findings.length} 个节点里，${counts.own} 个是它自己的代码与数据`, `${counts.third} 个连向第三方或系统`, `${counts.perm} 项权限与签名`];
  if (counts.risk > 0) parts.push(`${counts.risk} 处值得注意`);
  return {
    id: "all",
    label: "全貌",
    eyebrow: "一句话",
    title: overview?.app_name ?? "这个应用",
    body: `${parts.join("，")}。切换上面的镜头，一次只看一件事。`,
    groups: everything,
  };
}

export function buildLenses(findings: readonly Finding[], overview: Overview | undefined): LensView[] {
  const lenses = [overall(findings, overview)];
  if (!overview) return lenses;
  lenses.push(
    { id: "structure", label: "结构", eyebrow: "01 · 它怎么搭的", title: overview.structure.title, body: overview.structure.body, groups: ["own"] },
    { id: "connections", label: "连接", eyebrow: "02 · 它连了谁", title: overview.connections.title, body: overview.connections.body, groups: ["third"] },
    { id: "permissions", label: "权限", eyebrow: "03 · 它要了什么", title: overview.permissions.title, body: overview.permissions.body, groups: ["perm"] },
    { id: "lessons", label: "值得学的", eyebrow: "04 · 值得学的", title: overview.lessons.title, body: overview.lessons.body, groups: ["risk"] },
  );
  return lenses;
}

export function inLens(finding: Finding, lens: LensView, findings: readonly Finding[]): boolean {
  const groups = lens.groups;
  if (groups === undefined) return true;
  const anyMatch = findings.some((item) => groups.includes(groupOfCategory(item.category)));
  if (!anyMatch) return true;
  return groups.includes(groupOfCategory(finding.category));
}
