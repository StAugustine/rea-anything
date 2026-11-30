import { describe, expect, it } from "vitest";
import type { Category } from "./types";
import { calloutsOf, shortened, structureOf } from "./og-xray";

function finding(category: Category, label: string) {
  return { category, label };
}

describe("calloutsOf", () => {
  it("labels each slot with the first matching finding, in a fixed order", () => {
    const findings = [
      finding("signature", "签名带 6 项权限"),
      finding("risk", "后台常驻定位授权"),
      finding("permission", "4 项隐私权限"),
      finding("permission", "另一项权限"),
      finding("network", "出网地址与 captive 探测"),
    ];
    expect(calloutsOf(findings, [])).toEqual([
      { slot: "permission", text: "4 项隐私权限" },
      { slot: "outbound", text: "出网地址与 capti…" },
      { slot: "notable", text: "后台常驻定位授权" },
      { slot: "signature", text: "签名带 6 项权限" },
    ]);
  });

  it("counts endpoints instead of quoting a network finding when there are any", () => {
    const callouts = calloutsOf([finding("network", "出网")], [{ host: "a.example" }, { host: "b.example" }]);
    expect(callouts).toEqual([{ slot: "outbound", text: "2 个出网地址" }]);
  });

  it("leaves out slots nothing supports", () => {
    expect(calloutsOf([finding("component", "组件")], [])).toEqual([]);
  });
});

describe("structureOf", () => {
  it("draws the package layout of the uploaded kind", () => {
    expect(structureOf("apk").header).toBe("AndroidManifest.xml");
    expect(structureOf("ipa").header).toBe("Info.plist");
    expect(structureOf("elf").code).toBe(".text");
  });

  it("falls back to a neutral layout for kinds it does not know", () => {
    expect(structureOf("zip").header).toBe("header");
  });
});

describe("shortened", () => {
  it("cuts by rune and marks the cut", () => {
    expect(shortened("一二三四五", 4)).toBe("一二三…");
    expect(shortened("一二三", 4)).toBe("一二三");
  });
});
