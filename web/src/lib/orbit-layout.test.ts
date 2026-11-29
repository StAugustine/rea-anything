import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import type { Box } from "./evidence-layout";
import { layoutOrbit, type OrbitItem, type OrbitLayout } from "./orbit-layout";
import type { Finding } from "./types";

const directory = fileURLToPath(new URL("../../fixtures/jobs/", import.meta.url));
const fixtures = readdirSync(directory)
  .filter((name) => name.endsWith(".json"))
  .map((name) => ({ name: name.slice(0, -".json".length), findings: (JSON.parse(readFileSync(directory + name, "utf8")) as { findings: Finding[] }).findings }))
  .filter((fixture) => fixture.findings.length > 0);

function itemsOf(name: string): OrbitItem[] {
  const fixture = fixtures.find((item) => item.name === name);
  expect(fixture, name).toBeDefined();
  return (fixture?.findings ?? []).map((finding) => ({ category: finding.category, seq: finding.seq, label: finding.label, observed: finding.confidence === "observed" }));
}

function overlap(a: Box, b: Box): boolean {
  return Math.min(a.x + a.width, b.x + b.width) - Math.max(a.x, b.x) > 0.5 && Math.min(a.y + a.height, b.y + b.height) - Math.max(a.y, b.y) > 0.5;
}

function dot(x: number, y: number, radius: number): Box {
  return { x: x - radius, y: y - radius, width: radius * 2, height: radius * 2 };
}

function collisions(layout: OrbitLayout): string[] {
  const boxes = [
    { name: "center", box: layout.center },
    ...layout.hubs.map((hub) => ({ name: `hub ${hub.category}`, box: dot(hub.x, hub.y, 5) })),
    ...layout.nodes.map((node) => ({ name: `node ${node.index}`, box: dot(node.x, node.y, 5) })),
    ...layout.nodes.flatMap((node) => (node.box ? [{ name: `label ${node.label}`, box: node.box }] : [])),
  ];
  const found: string[] = [];
  for (let first = 0; first < boxes.length; first += 1) {
    for (let second = first + 1; second < boxes.length; second += 1) {
      const a = boxes[first];
      const b = boxes[second];
      if (a && b && overlap(a.box, b.box)) found.push(`${a.name} × ${b.name}`);
    }
  }
  return found;
}

function outside(layout: OrbitLayout): number {
  const boxes = [...layout.nodes.map((node) => dot(node.x, node.y, 5)), ...layout.nodes.flatMap((node) => (node.box ? [node.box] : []))];
  return boxes.filter((box) => box.x < 0 || box.y < 0 || box.x + box.width > layout.width || box.y + box.height > layout.height).length;
}

describe("orbit layout", () => {
  it.each(fixtures.map((fixture) => fixture.name))("%s: dots, hubs and labels keep clear of each other and of the centre", (name) => {
    for (const labels of [false, true]) {
      const layout = layoutOrbit(itemsOf(name), { labels });
      expect(layout.nodes).toHaveLength(itemsOf(name).length);
      expect(collisions(layout)).toEqual([]);
      expect(outside(layout)).toBe(0);
      expect(layout.width).toBe(1200);
      expect(layout.height).toBe(820);
    }
  });

  it.each([5, 19, 20, 40, 60])("places %i nodes", (count) => {
    const items = count === 19 ? itemsOf("apk-level") : itemsOf(`synth-findings-${count}`);
    expect(items).toHaveLength(count);
    for (const labels of [false, true]) {
      const layout = layoutOrbit(items, { labels });
      expect(layout.nodes).toHaveLength(count);
      expect(collisions(layout)).toEqual([]);
    }
  });

  it.each(["apk-level", "synth-findings-60", "pe-jq"])("%s: adding a node never moves the ones already placed", (name) => {
    const items = itemsOf(name);
    for (const labels of [false, true]) {
      let previous = new Map<number, string>();
      for (let count = 1; count <= items.length; count += 1) {
        const current = new Map(layoutOrbit(items.slice(0, count), { labels }).nodes.map((node) => [node.index, `${node.x},${node.y},${node.ring}`]));
        for (const [index, position] of previous) expect(current.get(index), `node ${index} at ${count}`).toBe(position);
        previous = current;
      }
    }
  });

  it("works from categories alone, as a listing gives them", () => {
    const layout = layoutOrbit(["identity", "network", "network", "permission", "risk"].map((category) => ({ category })));
    expect(layout.nodes).toHaveLength(5);
    expect(layout.nodes.every((node) => node.label === undefined && node.box === undefined)).toBe(true);
    expect(layout.hubs.map((hub) => [hub.category, hub.count])).toEqual([
      ["network", 2],
      ["permission", 1],
      ["identity", 1],
      ["risk", 1],
    ]);
    expect(layout.nodes.find((node) => node.category === "risk")?.notable).toBe(true);
  });

  it("keeps each group on its own side and gathers a cluster around its hub", () => {
    const layout = layoutOrbit(itemsOf("apk-level"));
    const middle = layout.width / 2;
    for (const node of layout.nodes) {
      if (node.trio === "own") expect(node.x).toBeLessThan(middle);
      else expect(node.x).toBeGreaterThan(middle);
    }
    for (const hub of layout.hubs) {
      const mine = layout.nodes.filter((node) => node.category === hub.category);
      expect(mine).toHaveLength(hub.count);
      expect(hub.path).toMatch(/^M [\d.]+ [\d.]+ Q [\d.]+ [\d.]+ [\d.]+ [\d.]+$/);
      for (const node of mine) expect(node.path.startsWith(`M ${hub.x} ${hub.y} Q `)).toBe(true);
    }
  });

  it("labels sit outside the ring and are clipped to the canvas, never drawn over one another", () => {
    const layout = layoutOrbit(itemsOf("synth-findings-40"), { labels: true });
    const middle = layout.width / 2;
    const labelled = layout.nodes.filter((node) => node.box);
    expect(labelled.length).toBeGreaterThan(30);
    for (const node of labelled) {
      const box = node.box as Box;
      if (node.x > middle) expect(box.x).toBeGreaterThan(node.x);
      else expect(box.x + box.width).toBeLessThan(node.x);
    }
    const crowded = layoutOrbit(itemsOf("synth-findings-60"), { labels: true });
    expect(crowded.nodes.filter((node) => node.ring > 0).every((node) => node.box === undefined)).toBe(true);
    expect(crowded.nodes.filter((node) => node.ring > 0).length).toBeGreaterThan(0);
  });

  it("is deterministic and skips what it cannot place", () => {
    const items = itemsOf("ipa-ish");
    expect(layoutOrbit(items, { labels: true })).toEqual(layoutOrbit(items, { labels: true }));
    expect(layoutOrbit([{ category: "made_up" }, { category: "identity" }]).nodes).toHaveLength(1);
    expect(layoutOrbit([]).nodes).toEqual([]);
    const full = layoutOrbit(Array.from({ length: 200 }, (_, index) => ({ category: index % 3 === 0 ? "network" : "component" })));
    expect(full.nodes).toHaveLength(200);
    expect(collisions(full)).toEqual([]);
    expect(layoutOrbit(Array.from({ length: 300 }, () => ({ category: "network" }))).nodes).toHaveLength(216);
  });
});
