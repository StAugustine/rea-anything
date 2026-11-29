import { isCategory, isNotable, trioOf, type Trio } from "./clusters";
import { originLabel, originTitle } from "./origin-names";
import type { Category, Finding, OriginKind } from "./types";

export interface Box {
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface PlacedFinding {
  seq: number;
  label: string;
  category: Category;
  trio: Trio;
  notable: boolean;
  observed: boolean;
  side: -1 | 1;
  row: number;
  x: number;
  y: number;
  box: Box;
  origins: string[];
}

export interface PlacedOrigin {
  id: string;
  kind: OriginKind;
  key: string;
  label: string;
  title: string;
  slot: number;
  x: number;
  y: number;
  box: Box;
  count: number;
}

export interface PlacedLink {
  seq: number;
  origin: string;
  trio: Trio;
  path: string;
}

export interface PlacedSpoke {
  origin: string;
  path: string;
}

export interface EvidenceLayout {
  width: number;
  height: number;
  center: Box;
  findings: PlacedFinding[];
  origins: PlacedOrigin[];
  links: PlacedLink[];
  spokes: PlacedSpoke[];
}

export interface EvidenceOptions {
  settled?: boolean;
  width?: number;
  measure?: (text: string, fontSize: number) => number;
}

export const otherOriginId = "other:其他";
export const maxOrigins = 12;
const otherSlot = -1;

export const minDesignWidth = 1000;
export const maxDesignWidth = 1400;
const defaultWidth = 1200;
const designHeight = 800;
const centerSize = 108;
const rowHeight = 28;
const labelHeight = 26;
const labelFont = 12.5;
const labelPadding = 28;
const edgePadding = 20;
const verticalPadding = 22;
const dotGap = 12;
const arcBase = 198;
const arcPerWidth = 0.1;
const arcHeight = 470;
const arcMinimum = 188;
const originInsideArc = 142;
const originRadiusY = 150;
const originFont = 11;
const originPadding = 50;
const centerMargin = 10;
const curveSamples = 40;
const detourStep = 30;
const detourLimit = 600;
const originHeight = 30;
const originMaxWidth = 132;
const originInset = 12;
const originSlots = maxOrigins;
const otherDrop = 46;
const sideways = 0.2;
const crossSidePenalty = 1000;
const growthPenalty = 100_000;
const pull = 0.55;
const safetyFactor = 1.05;
const anchorSpread = 0.65;

const anchors: Record<Category, { side: -1 | 1; at: number }> = {
  identity: { side: -1, at: -0.9 },
  component: { side: -1, at: -0.7 },
  behavior: { side: -1, at: -0.5 },
  storage: { side: -1, at: -0.3 },
  crypto: { side: -1, at: -0.12 },
  sensor: { side: -1, at: 0.05 },
  native: { side: -1, at: 0.22 },
  system_api: { side: -1, at: 0.4 },
  persistence: { side: -1, at: 0.56 },
  install_script: { side: -1, at: 0.7 },
  packer: { side: -1, at: 0.82 },
  risk: { side: -1, at: 0.94 },
  third_party: { side: 1, at: -0.6 },
  network: { side: 1, at: -0.15 },
  permission: { side: 1, at: 0.45 },
  signature: { side: 1, at: 0.8 },
};

export function estimateWidth(text: string, fontSize: number): number {
  let units = 0;
  for (const character of text) {
    const code = character.codePointAt(0) ?? 0;
    if (code >= 0x2e80) units += 1;
    else if (character >= "A" && character <= "Z") units += 0.72;
    else if (character === "W" || character === "M" || character === "m" || character === "w" || character === "@") units += 0.9;
    else if (character === " " || character === "." || character === "i" || character === "l" || character === ":" || character === ",") units += 0.34;
    else units += 0.6;
  }
  return units * fontSize * safetyFactor;
}

function round(value: number): number {
  return Math.round(value * 100) / 100;
}

export function designWidthFor(available: number): number {
  if (!Number.isFinite(available) || available <= 0) return defaultWidth;
  return Math.round(Math.min(maxDesignWidth, Math.max(minDesignWidth, available)));
}

function arcWidthOf(width: number): number {
  return arcBase + arcPerWidth * width;
}

function arcX(y: number, width: number): number {
  const ratio = Math.min(1, Math.abs(y) / arcHeight);
  return Math.max(arcMinimum, arcWidthOf(width) * Math.sqrt(1 - ratio * ratio));
}

function rowsAvailable(): number {
  return Math.floor((designHeight / 2 - verticalPadding - labelHeight / 2) / rowHeight);
}

function originIdOf(kind: string, key: string): string {
  return `${kind}:${key}`;
}

function originsOf(finding: Finding): { id: string; kind: OriginKind; key: string }[] {
  const seen = new Set<string>();
  const found: { id: string; kind: OriginKind; key: string }[] = [];
  for (const evidence of finding.evidence) {
    const kind = evidence.origin?.kind ?? "other";
    const key = evidence.origin?.key ?? "其他";
    const id = kind === "other" ? otherOriginId : originIdOf(kind, key);
    if (!seen.has(id)) {
      seen.add(id);
      found.push({ id, kind, key });
    }
  }
  return found;
}

function slotAngle(slot: number): number {
  return (-Math.PI / 2 + (slot * 2 * Math.PI) / originSlots + 2 * Math.PI) % (2 * Math.PI);
}

function angleGap(a: number, b: number): number {
  const gap = Math.abs(a - b) % (2 * Math.PI);
  return Math.min(gap, 2 * Math.PI - gap);
}

interface RowPlan {
  side: -1 | 1;
  row: number;
  rows: number;
}

function chooseRows(taken: Set<string>, category: Category, rowsNeeded: number, limit: number): RowPlan {
  const anchor = anchors[category];
  const preferred = anchor.at * limit * anchorSpread;
  let best: RowPlan | undefined;
  let bestCost = Number.POSITIVE_INFINITY;
  const reach = limit + taken.size + rowsNeeded + 1;
  for (const side of [anchor.side, -anchor.side as -1 | 1]) {
    for (let row = -reach; row <= reach; row += 1) {
      let free = true;
      for (let offset = 0; offset < rowsNeeded; offset += 1) {
        if (taken.has(`${side}:${row + offset}`)) {
          free = false;
          break;
        }
      }
      if (!free) continue;
      const last = row + rowsNeeded - 1;
      const outside = Math.max(0, Math.abs(row) - limit, Math.abs(last) - limit);
      const cost = Math.abs(row + (rowsNeeded - 1) / 2 - preferred) + (side === anchor.side ? 0 : crossSidePenalty) + outside * growthPenalty;
      if (cost < bestCost - 1e-9) {
        best = { side, row, rows: rowsNeeded };
        bestCost = cost;
      }
    }
  }
  return best ?? { side: anchor.side, row: 0, rows: rowsNeeded };
}

function entersCenter(x0: number, y0: number, controlX: number, controlY: number, x1: number, y1: number): boolean {
  const reach = centerSize / 2 + centerMargin;
  for (let step = 1; step < curveSamples; step += 1) {
    const t = step / curveSamples;
    const x = (1 - t) ** 2 * x0 + 2 * (1 - t) * t * controlX + t ** 2 * x1;
    const y = (1 - t) ** 2 * y0 + 2 * (1 - t) * t * controlY + t ** 2 * y1;
    if (Math.abs(x) < reach && Math.abs(y) < reach) return true;
  }
  return false;
}

function routeAround(x0: number, y0: number, x1: number, y1: number): { x: number; y: number } {
  const middleX = (x0 + x1) / 2;
  const middleY = (y0 + y1) / 2;
  const pulled = { x: middleX * pull, y: middleY * pull };
  if (!entersCenter(x0, y0, pulled.x, pulled.y, x1, y1)) return pulled;
  const length = Math.hypot(x1 - x0, y1 - y0) || 1;
  const normalX = -(y1 - y0) / length;
  const normalY = (x1 - x0) / length;
  const outward = middleX * normalX + middleY * normalY >= 0 ? 1 : -1;
  for (let push = detourStep; push <= detourLimit; push += detourStep) {
    for (const direction of [outward, -outward]) {
      const candidate = { x: middleX + normalX * push * direction, y: middleY + normalY * push * direction };
      if (!entersCenter(x0, y0, candidate.x, candidate.y, x1, y1)) return candidate;
    }
  }
  return pulled;
}

interface OriginTally {
  id: string;
  kind: OriginKind;
  key: string;
  count: number;
  first: number;
  angle: number;
}

export function layoutEvidence(findings: readonly Finding[], options: EvidenceOptions = {}): EvidenceLayout {
  const measure = options.measure ?? estimateWidth;
  const designWidth = designWidthFor(options.width ?? defaultWidth);
  const originRadiusX = arcWidthOf(designWidth) - originInsideArc;
  const limit = rowsAvailable();
  const taken = new Set<string>();
  const placed: PlacedFinding[] = [];
  const tallies = new Map<string, OriginTally>();
  let lowest = 0;
  let highest = 0;

  for (const finding of findings) {
    if (!isCategory(finding.category)) continue;
    const textWidth = measure(finding.label, labelFont) + labelPadding;
    const widthAt = (plan: RowPlan): number => {
      const middle = (plan.row + (plan.rows - 1) / 2) * rowHeight;
      return designWidth / 2 - edgePadding - arcX(middle, designWidth) - dotGap;
    };
    let plan = chooseRows(taken, finding.category, 1, limit);
    let lines = Math.max(1, Math.ceil(textWidth / widthAt(plan)));
    if (lines > 1) {
      plan = chooseRows(taken, finding.category, lines, limit);
      lines = Math.max(lines, Math.ceil(textWidth / widthAt(plan)));
      if (lines > plan.rows) plan = chooseRows(taken, finding.category, lines, limit);
    }
    for (let offset = 0; offset < plan.rows; offset += 1) taken.add(`${plan.side}:${plan.row + offset}`);
    const y = (plan.row + (plan.rows - 1) / 2) * rowHeight;
    const dotX = plan.side * arcX(y, designWidth);
    const available = widthAt(plan);
    const width = Math.min(textWidth, available);
    const height = labelHeight + (plan.rows - 1) * rowHeight;
    const boxX = plan.side === 1 ? dotX + dotGap : dotX - dotGap - width;
    lowest = Math.min(lowest, y - height / 2);
    highest = Math.max(highest, y + height / 2);
    const origins = originsOf(finding);
    for (const origin of origins) {
      const tally = tallies.get(origin.id);
      if (tally) tally.count += 1;
      else tallies.set(origin.id, { ...origin, count: 1, first: placed.length, angle: Math.atan2(y, dotX) });
    }
    placed.push({
      seq: finding.seq,
      label: finding.label,
      category: finding.category,
      trio: trioOf(finding.category),
      notable: isNotable(finding.category),
      observed: finding.confidence === "observed",
      side: plan.side,
      row: plan.row,
      x: dotX,
      y,
      box: { x: boxX, y: y - height / 2, width, height },
      origins: origins.map((origin) => origin.id),
    });
  }

  const named = [...tallies.values()].filter((tally) => tally.id !== otherOriginId);
  const order = options.settled === true ? [...named].sort((a, b) => b.count - a.count || a.first - b.first) : named;
  const shown = order.slice(0, maxOrigins);
  const shownIds = new Set(shown.map((tally) => tally.id));
  const otherCount = placed.filter((finding) => finding.origins.some((id) => id === otherOriginId || !shownIds.has(id))).length;

  const usedSlots = new Set<number>();
  const takeSlot = (angle: number): number => {
    const wanted = (angle + 2 * Math.PI) % (2 * Math.PI);
    let best = 0;
    let bestGap = Number.POSITIVE_INFINITY;
    for (let slot = 0; slot < originSlots; slot += 1) {
      if (usedSlots.has(slot)) continue;
      const gap = angleGap(wanted, slotAngle(slot));
      if (gap < bestGap - 1e-9) {
        best = slot;
        bestGap = gap;
      }
    }
    usedSlots.add(best);
    return best;
  };

  const half = Math.max(designHeight / 2, -lowest + verticalPadding, highest + verticalPadding);
  const height = Math.ceil(half * 2);
  const cx = designWidth / 2;
  const cy = height / 2;

  const origins: PlacedOrigin[] = [];
  const place = (id: string, kind: OriginKind, key: string, count: number, slot: number) => {
    const label = originLabel({ kind, key });
    const width = Math.min(originMaxWidth, measure(label, originFont) + originPadding);
    const theta = slotAngle(slot);
    const x = slot === otherSlot ? 0 : Math.cos(theta) * originRadiusX;
    const y = slot === otherSlot ? originRadiusY + otherDrop : Math.sin(theta) * originRadiusY;
    const lean = slot === otherSlot ? 0 : Math.cos(theta);
    const left = lean > sideways ? x - originInset : lean < -sideways ? x + originInset - width : x - width / 2;
    origins.push({
      id,
      kind,
      key,
      label,
      title: originTitle({ kind, key }),
      slot,
      count,
      x: round(x + cx),
      y: round(y + cy),
      box: { x: round(left + cx), y: round(y - originHeight / 2 + cy), width: round(width), height: originHeight },
    });
  };
  for (const tally of [...shown].sort((a, b) => a.first - b.first)) place(tally.id, tally.kind, tally.key, tally.count, takeSlot(tally.angle));
  if (otherCount > 0) place(otherOriginId, "other", "其他", otherCount, otherSlot);

  const originAt = new Map(origins.map((origin) => [origin.id, origin]));
  const links: PlacedLink[] = [];
  const findingsOut = placed.map((finding) => {
    const targets = [...new Set(finding.origins.map((id) => (shownIds.has(id) ? id : otherOriginId)))].filter((id) => originAt.has(id));
    const x = round(finding.x + cx);
    const y = round(finding.y + cy);
    for (const id of targets) {
      const origin = originAt.get(id);
      if (!origin) continue;
      const control = routeAround(x - cx, y - cy, origin.x - cx, origin.y - cy);
      links.push({ seq: finding.seq, origin: id, trio: finding.trio, path: `M ${x} ${y} Q ${round(control.x + cx)} ${round(control.y + cy)} ${origin.x} ${origin.y}` });
    }
    const box = { x: round(finding.box.x + cx), y: round(finding.box.y + cy), width: round(finding.box.width), height: round(finding.box.height) };
    return { ...finding, x, y, box, origins: targets };
  });
  const spokes = origins.map((origin) => ({ origin: origin.id, path: `M ${round(cx)} ${round(cy)} L ${origin.x} ${origin.y}` }));

  return {
    width: designWidth,
    height,
    center: { x: cx - centerSize / 2, y: cy - centerSize / 2, width: centerSize, height: centerSize },
    findings: findingsOut,
    origins,
    links,
    spokes,
  };
}
