import { describe, expect, it } from "vitest";
import { groupOfCategory, layout, layoutCategories, type Group } from "./map";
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

  it("does not stack nodes on top of each other", () => {
    const points = layout(realistic);
    for (let a = 0; a < points.length; a += 1) {
      for (let b = a + 1; b < points.length; b += 1) {
        const first = points[a];
        const second = points[b];
        if (!first || !second) throw new Error("missing point");
        expect(Math.hypot((first.x - second.x) * 1.6, first.y - second.y)).toBeGreaterThan(6);
      }
    }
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
