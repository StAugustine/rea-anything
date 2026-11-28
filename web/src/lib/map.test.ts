import { describe, expect, it } from "vitest";
import { groupOfCategory, layout, layoutCategories, slotCapacity, type Group } from "./map";
import { categories } from "./types";

const realistic: Group[] = [
  "own", "perm", "own", "own", "own", "third", "own", "own", "third", "own",
  "risk", "own", "third", "perm", "own", "risk", "own", "own", "perm", "third",
];

describe("groupOfCategory", () => {
  it("maps every backend category to a map group", () => {
    for (const category of categories) {
      expect(["own", "third", "perm", "risk"]).toContain(groupOfCategory(category));
    }
    expect(groupOfCategory("third_party")).toBe("third");
    expect(groupOfCategory("network")).toBe("third");
    expect(groupOfCategory("permission")).toBe("perm");
    expect(groupOfCategory("risk")).toBe("risk");
    expect(groupOfCategory("storage")).toBe("own");
  });
});

describe("layout", () => {
  it("keeps every node inside the canvas and away from the centre block", () => {
    for (const point of layout(realistic)) {
      expect(point.x).toBeGreaterThanOrEqual(12);
      expect(point.x).toBeLessThanOrEqual(88);
      expect(point.y).toBeGreaterThanOrEqual(9);
      expect(point.y).toBeLessThanOrEqual(91);
      expect(Math.hypot(point.x - 50, point.y - 50)).toBeGreaterThan(18);
    }
  });

  it("never moves earlier nodes when later findings arrive", () => {
    const full = layout(realistic);
    for (let count = 1; count <= realistic.length; count += 1) {
      expect(layout(realistic.slice(0, count))).toEqual(full.slice(0, count));
    }
  });

  it("gives every fixed slot room for a full label and keeps the centre clear", () => {
    const groups: Group[] = ["own", "third", "perm", "risk"];
    const filled = groups.flatMap((group) => Array.from({ length: slotCapacity(group) }, () => group));
    const points = layout(filled);
    for (let a = 0; a < points.length; a += 1) {
      const first = points[a];
      if (!first) throw new Error("missing point");
      expect(Math.abs(first.x - 50) < 17 && Math.abs(first.y - 50) < 13).toBe(false);
      for (let b = a + 1; b < points.length; b += 1) {
        const second = points[b];
        if (!second) throw new Error("missing point");
        const apart = Math.abs(first.x - second.x) >= 17 || Math.abs(first.y - second.y) >= 8;
        expect(apart, `${JSON.stringify(first)} overlaps ${JSON.stringify(second)}`).toBe(true);
      }
    }
  });

  it("still places findings beyond the fixed slots", () => {
    const many: Group[] = Array.from({ length: slotCapacity("own") + 6 }, () => "own");
    const points = layout(many);
    expect(points).toHaveLength(many.length);
    expect(new Set(points.map((point) => `${point.x},${point.y}`)).size).toBe(many.length);
  });

  it("places groups in their regions", () => {
    const [own, third, perm, risk] = layout(["own", "third", "perm", "risk"]);
    if (!own || !third || !perm || !risk) throw new Error("missing point");
    expect(third.x).toBeGreaterThan(70);
    expect(perm.y).toBeGreaterThan(75);
    expect(own.x).toBeLessThan(50);
    expect(risk.x).toBeLessThan(50);
    expect(risk.y).toBeGreaterThan(50);
  });

  it("lays out categories through their groups", () => {
    expect(layoutCategories(["network", "identity"])).toEqual(layout(["third", "own"]));
  });
});

describe("room for noteworthy findings", () => {
  it("has fixed places for the five a native program's report typically carries", () => {
    expect(slotCapacity("risk")).toBeGreaterThanOrEqual(5);
  });
});
