import { describe, expect, it } from "vitest";
import { isoDay, reportGaps, reportSections, saysStaticOnly } from "./report-gaps";

const report = ["## 分析报告：`/in/sample.apk`", "", "### 身份", "- 包名 `a.b`", "", "### 局限", "", "- 仅做**静态**反编译，未运行 APK。", "1. 未校验 `APK` 签名。", "一段不是列表的话", "", "### 之后", "- 不该出现"].join("\n");

describe("report text", () => {
  it("lists what the report says it did not cover, as plain text", () => {
    expect(reportGaps(report)).toEqual(["仅做静态反编译，未运行 APK。", "未校验 APK 签名。"]);
    expect(reportGaps("## Limitations\n- not run")).toEqual(["not run"]);
    expect(reportGaps("### 身份\n- x")).toEqual([]);
    expect(reportGaps(undefined)).toEqual([]);
    expect(reportGaps("### 局限\n- 见 [说明](https://example.invalid/x) 一节")).toEqual(["见 说明 一节"]);
    expect(saysStaticOnly(reportGaps(report))).toBe(true);
    expect(saysStaticOnly(["未校验签名"])).toBe(false);
  });

  it("caps how many and how long", () => {
    const many = `### 局限\n${Array.from({ length: 20 }, (_, index) => `- 第 ${index} 条${"长".repeat(400)}`).join("\n")}`;
    const gaps = reportGaps(many);
    expect(gaps).toHaveLength(6);
    expect([...(gaps[0] ?? "")].length).toBe(221);
  });

  it("names the sections without the title line", () => {
    expect(reportSections(report)).toEqual(["身份", "局限", "之后"]);
    expect(reportSections("")).toEqual([]);
  });

  it("writes a date the same way on the server and in any time zone", () => {
    expect(isoDay("2026-11-28T23:59:59Z")).toBe("2026-11-28");
    expect(isoDay("nope")).toBe("");
    expect(isoDay(undefined)).toBe("");
  });
});
