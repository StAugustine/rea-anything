import { categoryName } from "./format";
import { categories, type Category, type Finding } from "./types";

export type Trio = "own" | "out" | "perm";

export const trios: readonly Trio[] = ["own", "out", "perm"];

export const trioNames: Record<Trio, string> = {
  own: "自己的",
  out: "连出去的",
  perm: "权限与签名",
};

const trioOfCategory: Record<Category, Trio> = {
  identity: "own",
  component: "own",
  storage: "own",
  crypto: "own",
  native: "own",
  behavior: "own",
  sensor: "own",
  system_api: "own",
  persistence: "own",
  install_script: "own",
  risk: "own",
  packer: "own",
  third_party: "out",
  network: "out",
  permission: "perm",
  signature: "perm",
};

const notable: ReadonlySet<Category> = new Set<Category>(["risk", "packer"]);

const clusterOrder: readonly Category[] = [
  "identity",
  "component",
  "behavior",
  "storage",
  "crypto",
  "sensor",
  "native",
  "system_api",
  "persistence",
  "install_script",
  "packer",
  "risk",
  "third_party",
  "network",
  "permission",
  "signature",
];

export interface Cluster {
  category: Category;
  name: string;
  trio: Trio;
  notable: boolean;
}

export interface ClusterCount extends Cluster {
  count: number;
}

export function isCategory(value: string): value is Category {
  return (categories as readonly string[]).includes(value);
}

export function clusterOf(category: Category): Cluster {
  return { category, name: categoryName(category), trio: trioOfCategory[category], notable: notable.has(category) };
}

export function trioOf(category: Category): Trio {
  return trioOfCategory[category];
}

export function isNotable(category: Category): boolean {
  return notable.has(category);
}

export const allClusters: readonly Cluster[] = clusterOrder.map(clusterOf);

export function clustersPresent(findings: readonly Pick<Finding, "category">[]): ClusterCount[] {
  const counts = new Map<Category, number>();
  for (const finding of findings) {
    if (isCategory(finding.category)) counts.set(finding.category, (counts.get(finding.category) ?? 0) + 1);
  }
  return allClusters.filter((cluster) => counts.has(cluster.category)).map((cluster) => ({ ...cluster, count: counts.get(cluster.category) ?? 0 }));
}

export function countTrios(findings: readonly Pick<Finding, "category">[]): Record<Trio, number> & { notable: number } {
  const counts = { own: 0, out: 0, perm: 0, notable: 0 };
  for (const finding of findings) {
    if (!isCategory(finding.category)) continue;
    counts[trioOfCategory[finding.category]] += 1;
    if (notable.has(finding.category)) counts.notable += 1;
  }
  return counts;
}
