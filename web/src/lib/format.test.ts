import { describe, expect, it } from "vitest";
import { categoryName, formatBytes, initialOf, platformOf, retentionText, stoppedReason } from "./format";

describe("format", () => {
  it("formats sizes", () => {
    expect(formatBytes(512)).toBe("512 B");
    expect(formatBytes(1_342_270)).toBe("1.3 MB");
    expect(formatBytes(104_857_600)).toBe("100 MB");
  });

  it("names platforms and initials", () => {
    expect(platformOf("apk")).toBe("Android");
    expect(initialOf(" level")).toBe("L");
    expect(initialOf("气泡水平仪")).toBe("气");
    expect(initialOf("")).toBe("?");
  });

  it("explains only unfinished endings", () => {
    expect(stoppedReason("completed")).toBeUndefined();
    expect(stoppedReason("budget_exceeded")).toContain("费用");
  });

  it("falls back to the raw category", () => {
    expect(categoryName("risk")).toBe("值得注意");
    expect(categoryName("unknown")).toBe("unknown");
  });
});

describe("retentionText", () => {
  it("says when the original file is deleted, and stays vague when the server does not say", () => {
    expect(retentionText(21600)).toBe("6 小时后");
    expect(retentionText(86400)).toBe("24 小时后");
    expect(retentionText(7 * 86400)).toBe("7 天后");
    expect(retentionText(600)).toBe("1 小时后");
    expect(retentionText(0)).toBe("到期");
    expect(retentionText(Number.NaN)).toBe("到期");
  });
});
