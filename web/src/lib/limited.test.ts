import { describe, expect, it } from "vitest";
import { limitationName, limitedResultTitle, reportLimitations } from "./format";

describe("limitedResultTitle", () => {
  it("names each reason once", () => {
    const title = limitedResultTitle([
      { kind: "packed", detail: "a" },
      { kind: "obfuscated", detail: "b" },
      { kind: "packed", detail: "c" },
    ]);
    expect(title).toBe("结果有限：这个应用加了壳、代码被混淆");
  });

  it("stays truthful for a reason the page does not know", () => {
    expect(limitationName("virtualized")).toBe("分析受限");
    expect(limitedResultTitle([{ kind: "virtualized", detail: "x" }])).toBe("结果有限：这个应用分析受限");
  });
});

describe("reportLimitations", () => {
  it("adds nothing to a completed analysis", () => {
    expect(reportLimitations("completed", undefined)).toEqual([]);
    expect(reportLimitations("completed", [{ kind: "packed", detail: "a" }])).toEqual([{ kind: "packed", detail: "a" }]);
  });

  it("puts the reason an analysis stopped early first and keeps what the analysis declared", () => {
    const limitations = reportLimitations("timeout", [{ kind: "obfuscated", detail: "b" }]);
    expect(limitations).toHaveLength(2);
    expect(limitations[0]?.kind).toBe("incomplete");
    expect(limitations[0]?.detail).toContain("到达时间上限");
    expect(limitations[1]).toEqual({ kind: "obfuscated", detail: "b" });
    expect(limitedResultTitle(limitations)).toBe("结果有限：这个应用只看了一部分、代码被混淆");
  });

  it("covers every way an analysis can end early", () => {
    for (const status of ["failed", "budget_exceeded", "step_limit", "token_limit", "timeout"] as const) {
      expect(reportLimitations(status, undefined)).toHaveLength(1);
    }
  });
});
