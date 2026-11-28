import type { Category } from "./types";

export type Group = "own" | "third" | "perm" | "risk";

export interface Point {
  x: number;
  y: number;
}

interface Sector {
  from: number;
  to: number;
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

const sectors: Record<Group, Sector> = {
  third: { from: -40, to: 42 },
  perm: { from: 52, to: 104 },
  risk: { from: 114, to: 162 },
  own: { from: 172, to: 310 },
};

const rings = [1, 0.62, 0.82] as const;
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

function slot(group: Group, index: number): Point {
  const sector = sectors[group];
  const angle = sector.from + (sector.to - sector.from) * spreadFraction(index);
  const ring = rings[index % rings.length] ?? 1;
  const radians = (angle * Math.PI) / 180;
  return {
    x: clamp(center + Math.cos(radians) * radiusX * ring, minX, maxX),
    y: clamp(center + Math.sin(radians) * radiusY * ring, minY, maxY),
  };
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
