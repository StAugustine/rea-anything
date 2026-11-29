import { describe, expect, it } from "vitest";
import { buildLenses, inLens, lensCount, mutedInLens } from "./lenses";
import type { Finding, Overview } from "./types";

function finding(seq: number, category: Finding["category"]): Finding {
  return { seq, category, label: `f${seq}`, summary: "s", evidence: [{ source: "x" }], confidence: "observed", time: "" };
}

const overview: Overview = {
  app_name: "Level",
  headline: "h",
  structure: { title: "s-title", body: "s-body" },
  connections: { title: "c-title", body: "c-body" },
  permissions: { title: "p-title", body: "p-body" },
  lessons: { title: "l-title", body: "l-body" },
};

const findings = [finding(1, "identity"), finding(2, "network"), finding(3, "permission")];

describe("buildLenses", () => {
  it("offers only the overall lens without an overview", () => {
    const lenses = buildLenses(findings, undefined);
    expect(lenses.map((lens) => lens.id)).toEqual(["all"]);
    expect(lenses[0]?.body).toContain("3 个节点");
  });

  it("builds four lenses from the overview", () => {
    const lenses = buildLenses(findings, overview);
    expect(lenses.map((lens) => lens.id)).toEqual(["all", "structure", "connections", "permissions", "lessons"]);
    expect(lenses[2]).toMatchObject({ title: "c-title", body: "c-body" });
    expect(lenses[0]?.title).toBe("Level");
  });
});

describe("inLens", () => {
  const lenses = buildLenses(findings, overview);
  const byId = (id: string) => {
    const lens = lenses.find((item) => item.id === id);
    if (!lens) throw new Error(id);
    return lens;
  };

  it("keeps only the matching group in focus and counts the same findings", () => {
    expect(findings.filter((item) => inLens(item, byId("connections"))).map((item) => item.seq)).toEqual([2]);
    expect(lensCount(findings, byId("connections"))).toBe(1);
    expect(lensCount(findings, byId("all"))).toBe(3);
    expect([...mutedInLens(findings, byId("connections"))]).toEqual([1, 3]);
  });

  it("counts nothing and dims nothing when a lens has no nodes of its own", () => {
    expect(lensCount(findings, byId("lessons"))).toBe(0);
    expect(mutedInLens(findings, byId("lessons")).size).toBe(0);
    const withRisk = [...findings, finding(4, "risk")];
    expect(lensCount(withRisk, byId("lessons"))).toBe(1);
    expect(mutedInLens(withRisk, byId("lessons")).size).toBe(3);
  });

  it("agrees with the three groups the rest of the page counts by", () => {
    const mixed = [finding(1, "identity"), finding(2, "system_api"), finding(3, "third_party"), finding(4, "signature"), finding(5, "packer")];
    const total = lensCount(mixed, byId("structure")) + lensCount(mixed, byId("connections")) + lensCount(mixed, byId("permissions"));
    expect(total).toBe(mixed.length);
  });

  it("names the file when there is no overview and does not point at tabs that are not there", () => {
    const alone = buildLenses(findings, undefined, "a.apk")[0];
    expect(alone?.title).toBe("a.apk");
    expect(alone?.body).not.toContain("镜头");
  });
});
