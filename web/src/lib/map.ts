import type { Category } from "./types";

export type Group = "own" | "third" | "perm" | "risk";

export interface Point {
  x: number;
  y: number;
}

const groupOf: Record<Category, Group> = {
  identity: "own",
  component: "own",
  storage: "own",
  crypto: "own",
  native: "own",
  behavior: "own",
  sensor: "own",
  third_party: "third",
  network: "third",
  permission: "perm",
  risk: "risk",
};

const slots: Record<Group, readonly Point[]> = {
  own: [
    { x: 17, y: 24 },
    { x: 31, y: 11 },
    { x: 15, y: 50 },
    { x: 56, y: 9 },
    { x: 17, y: 37 },
    { x: 34, y: 30 },
    { x: 16, y: 63 },
    { x: 33, y: 62 },
    { x: 15, y: 11 },
    { x: 35, y: 20 },
  ],
  third: [
    { x: 83, y: 44 },
    { x: 80, y: 22 },
    { x: 83, y: 67 },
    { x: 66, y: 30 },
    { x: 67, y: 62 },
    { x: 84, y: 33 },
    { x: 84, y: 55 },
    { x: 83, y: 78 },
  ],
  perm: [
    { x: 56, y: 91 },
    { x: 72, y: 88 },
    { x: 62, y: 78 },
    { x: 45, y: 79 },
  ],
  risk: [
    { x: 20, y: 88 },
    { x: 38, y: 90 },
    { x: 17, y: 76 },
  ],
};

const overflowAngles: Record<Group, readonly [number, number]> = {
  own: [150, 300],
  third: [-40, 42],
  perm: [52, 104],
  risk: [114, 162],
};

const overflowRings = [0.7, 0.55, 0.85] as const;
const radiusX = 37;
const radiusY = 39;
const center = 50;
const minX = 12;
const maxX = 88;
const minY = 9;
const maxY = 91;

export const colors = {
  ink: "#111111",
  third: "#FF5B1F",
  perm: "#8E8C85",
  warn: "#B83A0E",
  line: "#BEBCB4",
  idle: "#E2E0D8",
} as const;

export function groupOfCategory(category: Category): Group {
  return groupOf[category];
}

export function colorOfGroup(group: Group): string {
  switch (group) {
    case "third":
      return colors.third;
    case "perm":
      return colors.perm;
    case "risk":
      return colors.warn;
    case "own":
      return colors.ink;
  }
}

export function lineOfGroup(group: Group): string {
  if (group === "third") return colors.third;
  if (group === "risk") return colors.warn;
  return colors.line;
}

function spreadFraction(index: number): number {
  let fraction = 0;
  let scale = 0.5;
  let rest = index + 1;
  while (rest > 0) {
    if (rest % 2 === 1) fraction += scale;
    rest = Math.floor(rest / 2);
    scale /= 2;
  }
  return fraction;
}

function clamp(value: number, low: number, high: number): number {
  return Math.min(high, Math.max(low, value));
}

function overflowSlot(group: Group, index: number): Point {
  const [from, to] = overflowAngles[group];
  const angle = from + (to - from) * spreadFraction(index);
  const ring = overflowRings[index % overflowRings.length] ?? 0.7;
  const radians = (angle * Math.PI) / 180;
  return {
    x: clamp(center + Math.cos(radians) * radiusX * ring, minX, maxX),
    y: clamp(center + Math.sin(radians) * radiusY * ring, minY, maxY),
  };
}

function slot(group: Group, index: number): Point {
  const fixed = slots[group];
  return fixed[index] ?? overflowSlot(group, index - fixed.length);
}

export function slotCapacity(group: Group): number {
  return slots[group].length;
}

export function layout(groups: readonly Group[]): Point[] {
  const used: Record<Group, number> = { own: 0, third: 0, perm: 0, risk: 0 };
  return groups.map((group) => {
    const point = slot(group, used[group]);
    used[group] += 1;
    return point;
  });
}

export function layoutCategories(list: readonly Category[]): Point[] {
  return layout(list.map(groupOfCategory));
}
