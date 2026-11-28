import { describe, expect, it } from "vitest";
import { limitationName, limitedResultTitle } from "./format";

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
