import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { allClusters, clusterOf, clustersPresent, countTrios, isCategory, trioNames, trioOf, trios } from "./clusters";
import { categories, type Finding } from "./types";

const design = readFileSync(fileURLToPath(new URL("../../../docs/design.md", import.meta.url)), "utf8");
const fixtures = fileURLToPath(new URL("../../fixtures/jobs/", import.meta.url));

function designRow(label: string): string[] {
  const row = design.split("\n").find((line) => line.startsWith(`| ${label}`));
  expect(row, `the design table has no row for ${label}`).toBeDefined();
  return (row ?? "").split("|")[2]?.match(/[a-z_]+/g) ?? [];
}

describe("clusters", () => {
  it("give every category exactly one cluster, in one of three groups", () => {
    expect(allClusters.map((cluster) => cluster.category).sort()).toEqual([...categories].sort());
    for (const cluster of allClusters) {
      expect(trios).toContain(cluster.trio);
      expect(cluster.name).not.toBe(cluster.category);
      expect(cluster.name.length).toBeGreaterThan(0);
    }
  });

  it("follow the table in the design document", () => {
    const own = designRow("自己的");
    const out = designRow("连出去的");
    const perm = designRow("权限与签名");
    const overlay = designRow("值得注意");
    expect([...own, ...out, ...perm, ...overlay].sort()).toEqual([...categories].sort());
    for (const category of own) expect(trioOf(category as never)).toBe("own");
    for (const category of out) expect(trioOf(category as never)).toBe("out");
    for (const category of perm) expect(trioOf(category as never)).toBe("perm");
    for (const category of overlay) expect(clusterOf(category as never).notable).toBe(true);
    expect(allClusters.filter((cluster) => cluster.notable).map((cluster) => cluster.category).sort()).toEqual([...overlay].sort());
    expect(design).toContain(trioNames.own);
    expect(design).toContain(trioNames.out);
    expect(design).toContain(trioNames.perm);
  });

  it("keeps notable findings inside the three groups instead of making a fourth", () => {
    const findings = [{ category: "risk" }, { category: "packer" }, { category: "network" }, { category: "permission" }, { category: "identity" }] as Finding[];
    expect(countTrios(findings)).toEqual({ own: 3, out: 1, perm: 1, notable: 2 });
  });

  it("lists only clusters that have findings, in a fixed order, with counts", () => {
    const findings = [{ category: "network" }, { category: "identity" }, { category: "network" }, { category: "signature" }] as Finding[];
    expect(clustersPresent(findings).map((cluster) => [cluster.category, cluster.count])).toEqual([
      ["identity", 1],
      ["network", 2],
      ["signature", 1],
    ]);
    expect(clustersPresent([])).toEqual([]);
  });

  it("ignores a category it does not know rather than failing", () => {
    const findings = [{ category: "made_up" }, { category: "identity" }] as unknown as Finding[];
    expect(isCategory("made_up")).toBe(false);
    expect(clustersPresent(findings).map((cluster) => cluster.category)).toEqual(["identity"]);
    expect(countTrios(findings)).toEqual({ own: 1, out: 0, perm: 0, notable: 0 });
  });

  it("accounts for every finding in every fixture", () => {
    for (const file of readdirSync(fixtures).filter((name) => name.endsWith(".json"))) {
      const job = JSON.parse(readFileSync(fixtures + file, "utf8")) as { findings: Finding[] };
      const present = clustersPresent(job.findings);
      const counted = countTrios(job.findings);
      expect(present.reduce((sum, cluster) => sum + cluster.count, 0), file).toBe(job.findings.length);
      expect(counted.own + counted.out + counted.perm, file).toBe(job.findings.length);
    }
  });
});
