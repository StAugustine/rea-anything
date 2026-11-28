import type { MapNode } from "@/components/AppMap";
import { groupOfCategory, layoutCategories } from "./map";
import type { Finding } from "./types";

interface NodeOptions {
  shownCount: number;
  selected: number | undefined;
  compactExcept: number | undefined;
  isDimmed: (finding: Finding) => boolean;
  isEmphasized: (finding: Finding) => boolean;
}

export function toMapNodes(findings: readonly Finding[], options: NodeOptions): MapNode[] {
  const points = layoutCategories(findings.map((item) => item.category));
  return findings.map((item, index) => ({
    id: item.seq,
    label: item.label,
    group: groupOfCategory(item.category),
    point: points[index] ?? { x: 50, y: 50 },
    shown: index < options.shownCount,
    dimmed: options.isDimmed(item),
    active: options.selected === item.seq,
    emphasized: options.isEmphasized(item),
    compact: options.compactExcept !== item.seq,
  }));
}
