import { clusterOf, isCategory, isNotable, trioOf, type Trio } from "./clusters";
import { estimateWidth, type Box } from "./evidence-layout";
import type { Category } from "./types";

export interface OrbitItem {
  category: string;
  seq?: number;
  label?: string;
  observed?: boolean;
}

export interface OrbitNode {
  index: number;
  seq: number | undefined;
  category: Category;
  trio: Trio;
  notable: boolean;
  observed: boolean;
  ring: number;
  side: -1 | 1;
  x: number;
  y: number;
  label: string | undefined;
  box: Box | undefined;
  path: string;
}

export interface OrbitHub {
  category: Category;
  name: string;
  trio: Trio;
  count: number;
  x: number;
  y: number;
  path: string;
}

export interface OrbitLayout {
  width: number;
  height: number;
  center: Box;
  hubRing: { rx: number; ry: number };
  hubs: OrbitHub[];
  nodes: OrbitNode[];
}

export interface OrbitOptions {
  labels?: boolean;
  measure?: (text: string, fontSize: number) => number;
}

const designWidth = 1200;
const designHeight = 820;
const centerSize = 96;
const radiusX = 330;
const radiusY = 250;
const hubRatio = 0.42;
const overflowRatios = [0.86, 0.72] as const;
const freeSlots = 72;
const labelRowHeight = 22;
const labelRows = 10;
const labelFont = 12.5;
const labelHeight = 20;
const labelGap = 12;
const labelPadding = 4;
const edgePadding = 16;
const overflowPenalty = 400;
const bundle = 0.78;

const hubAngles: Record<Category, number> = {
  identity: 108,
  component: 121,
  behavior: 134,
  storage: 147,
  crypto: 160,
  sensor: 173,
  native: 186,
  system_api: 199,
  persistence: 212,
  install_script: 225,
  packer: 238,
  risk: 251,
  third_party: -48,
  network: -14,
  permission: 30,
  signature: 62,
};

function round(value: number): number {
  return Math.round(value * 100) / 100;
}

function radians(degrees: number): number {
  return (degrees * Math.PI) / 180;
}

function gap(a: number, b: number): number {
  const difference = Math.abs(a - b) % 360;
  return Math.min(difference, 360 - difference);
}

interface Slot {
  key: string;
  angle: number;
  x: number;
  y: number;
  ring: number;
  labelled: boolean;
}

function ringSlots(count: number, ratio: number, ring: number): Slot[] {
  return Array.from({ length: count }, (_, index) => {
    const angle = (index * 360) / count;
    return { key: `${ring}:${index}`, angle, x: Math.cos(radians(angle)) * radiusX * ratio, y: Math.sin(radians(angle)) * radiusY * ratio, ring, labelled: false };
  });
}

function labelledSlots(): Slot[] {
  const slots: Slot[] = [];
  for (const side of [-1, 1] as const) {
    for (let row = -labelRows; row <= labelRows; row += 1) {
      const y = row * labelRowHeight;
      const x = side * radiusX * Math.sqrt(1 - (y / radiusY) ** 2);
      const angle = (Math.atan2(y / radiusY, x / radiusX) * 180) / Math.PI;
      slots.push({ key: `0:${side}:${row}`, angle: (angle + 360) % 360, x, y, ring: 0, labelled: true });
    }
  }
  return slots;
}

export function layoutOrbit(items: readonly OrbitItem[], options: OrbitOptions = {}): OrbitLayout {
  const measure = options.measure ?? estimateWidth;
  const labelled = options.labels === true;
  const cx = designWidth / 2;
  const cy = designHeight / 2;
  const outer = labelled ? labelledSlots() : ringSlots(freeSlots, 1, 0);
  const inner = overflowRatios.flatMap((ratio, index) => ringSlots(freeSlots, ratio, index + 1));
  const taken = new Set<string>();
  const counts = new Map<Category, number>();
  const nodes: OrbitNode[] = [];

  const hubPoint = (category: Category): { x: number; y: number } => ({
    x: Math.cos(radians(hubAngles[category])) * radiusX * hubRatio,
    y: Math.sin(radians(hubAngles[category])) * radiusY * hubRatio,
  });

  items.forEach((item, index) => {
    if (!isCategory(item.category)) return;
    const category = item.category;
    const wanted = (hubAngles[category] + 360) % 360;
    let chosen: Slot | undefined;
    let cost = Number.POSITIVE_INFINITY;
    for (const slot of [...outer, ...inner]) {
      if (taken.has(slot.key)) continue;
      const price = gap(wanted, slot.angle) + slot.ring * overflowPenalty;
      if (price < cost - 1e-9) {
        chosen = slot;
        cost = price;
      }
    }
    if (!chosen) return;
    taken.add(chosen.key);
    counts.set(category, (counts.get(category) ?? 0) + 1);
    const hub = hubPoint(category);
    const side: -1 | 1 = chosen.x < 0 ? -1 : 1;
    const text = chosen.labelled ? item.label : undefined;
    let box: Box | undefined;
    if (text !== undefined && text !== "") {
      const available = designWidth / 2 - edgePadding - Math.abs(chosen.x) - labelGap;
      const width = Math.min(available, measure(text, labelFont) + labelPadding);
      const left = side === 1 ? chosen.x + labelGap : chosen.x - labelGap - width;
      box = { x: round(left + cx), y: round(chosen.y - labelHeight / 2 + cy), width: round(width), height: labelHeight };
    }
    const reach = chosen.ring === 0 ? 1 : (overflowRatios[chosen.ring - 1] ?? 1);
    const controlX = Math.cos(radians(hubAngles[category])) * radiusX * bundle * reach;
    const controlY = Math.sin(radians(hubAngles[category])) * radiusY * bundle * reach;
    nodes.push({
      index,
      seq: item.seq,
      category,
      trio: trioOf(category),
      notable: isNotable(category),
      observed: item.observed !== false,
      ring: chosen.ring,
      side,
      x: round(chosen.x + cx),
      y: round(chosen.y + cy),
      label: box ? text : undefined,
      box,
      path: `M ${round(hub.x + cx)} ${round(hub.y + cy)} Q ${round(controlX + cx)} ${round(controlY + cy)} ${round(chosen.x + cx)} ${round(chosen.y + cy)}`,
    });
  });

  const hubs: OrbitHub[] = [...counts.entries()]
    .sort(([a], [b]) => hubAngles[a] - hubAngles[b])
    .map(([category, count]) => {
      const cluster = clusterOf(category);
      const hub = hubPoint(category);
      const bendX = hub.x * 0.5 - hub.y * 0.12;
      const bendY = hub.y * 0.5 + hub.x * 0.12;
      return {
        category,
        name: cluster.name,
        trio: cluster.trio,
        count,
        x: round(hub.x + cx),
        y: round(hub.y + cy),
        path: `M ${round(cx)} ${round(cy)} Q ${round(bendX + cx)} ${round(bendY + cy)} ${round(hub.x + cx)} ${round(hub.y + cy)}`,
      };
    });

  return {
    width: designWidth,
    height: designHeight,
    center: { x: cx - centerSize / 2, y: cy - centerSize / 2, width: centerSize, height: centerSize },
    hubRing: { rx: round(radiusX * hubRatio), ry: round(radiusY * hubRatio) },
    hubs,
    nodes,
  };
}

export function orbitBounds(layout: OrbitLayout, margin: number): Box {
  const boxes: Box[] = [
    layout.center,
    ...layout.hubs.map((hub) => ({ x: hub.x - 40, y: hub.y - 28, width: 80, height: 40 })),
    ...layout.nodes.map((node) => ({ x: node.x - 16, y: node.y - 16, width: 32, height: 32 })),
    ...layout.nodes.flatMap((node) => (node.box ? [node.box] : [])),
  ];
  const left = Math.max(0, Math.min(...boxes.map((box) => box.x)) - margin);
  const top = Math.max(0, Math.min(...boxes.map((box) => box.y)) - margin);
  const right = Math.min(layout.width, Math.max(...boxes.map((box) => box.x + box.width)) + margin);
  const bottom = Math.min(layout.height, Math.max(...boxes.map((box) => box.y + box.height)) + margin);
  return { x: round(left), y: round(top), width: round(right - left), height: round(bottom - top) };
}
