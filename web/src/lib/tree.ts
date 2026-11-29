import { clustersPresent, countTrios, isCategory, isNotable, trioNames, trios, type Cluster, type Trio } from "./clusters";
import { originId, originLabel, originTitle } from "./origin-names";
import type { Finding, Origin } from "./types";

export interface TreeSource {
  id: string;
  label: string;
  title: string;
}

export interface TreeFinding {
  seq: number;
  label: string;
  summary: string;
  observed: boolean;
  notable: boolean;
  sources: TreeSource[];
}

export interface TreeCluster extends Cluster {
  count: number;
  findings: TreeFinding[];
}

export interface TreeGroup {
  trio: Trio;
  name: string;
  count: number;
  clusters: TreeCluster[];
}

export interface Tree {
  total: number;
  notable: number;
  groups: TreeGroup[];
}

const fallbackOrigin: Origin = { kind: "other", key: "其他" };

export function sourcesOf(finding: Finding): TreeSource[] {
  const seen = new Set<string>();
  const sources: TreeSource[] = [];
  for (const evidence of finding.evidence) {
    const origin = evidence.origin ?? fallbackOrigin;
    const id = originId(origin);
    if (seen.has(id)) continue;
    seen.add(id);
    sources.push({ id, label: originLabel(origin), title: originTitle(origin) });
  }
  return sources;
}

export function buildTree(findings: readonly Finding[]): Tree {
  const known = findings.filter((finding) => isCategory(finding.category));
  const counts = countTrios(known);
  const clusters: TreeCluster[] = clustersPresent(known).map((cluster) => ({
    ...cluster,
    findings: known
      .filter((finding) => finding.category === cluster.category)
      .map((finding) => ({
        seq: finding.seq,
        label: finding.label,
        summary: finding.summary,
        observed: finding.confidence === "observed",
        notable: isNotable(finding.category),
        sources: sourcesOf(finding),
      })),
  }));
  const groups = trios
    .map((trio) => ({ trio, name: trioNames[trio], count: counts[trio], clusters: clusters.filter((cluster) => cluster.trio === trio) }))
    .filter((group) => group.count > 0);
  return { total: known.length, notable: counts.notable, groups };
}
