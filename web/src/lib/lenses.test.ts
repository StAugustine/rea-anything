import { describe, expect, it } from "vitest";
import { buildLenses, inLens } from "./lenses";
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

  it("keeps only the matching group in focus", () => {
    expect(findings.filter((item) => inLens(item, byId("connections"), findings)).map((item) => item.seq)).toEqual([2]);
    expect(findings.filter((item) => inLens(item, byId("all"), findings))).toHaveLength(3);
  });

  it("shows everything when a lens has no nodes of its own", () => {
    expect(findings.filter((item) => inLens(item, byId("lessons"), findings))).toHaveLength(3);
  });
});
