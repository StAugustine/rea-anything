import { describe, expect, it } from "vitest";
import { compareJobs, compareLink, compareReleases, labelKey, sameFile } from "./compare";
import type { Category, Finding, Job } from "./types";

function finding(seq: number, category: Category, label: string): Finding {
  return { seq, category, label, summary: `${label} 的说明`, evidence: [{ source: "x" }], confidence: "observed", time: "t" };
}

function job(id: string, created: string, sha: string, findings: Finding[]): Job {
  return {
    id, mine: true, taken_down: false, upload: { sha256: sha, kind: "apk", size: 1 }, status: "completed", visibility: "private", public_evidence: "full",
    queue_position: 0, steps: 1, spent_usd: 0, created_at: created, redactions: 0, findings,
  };
}

const v1 = job("one", "2026-11-01T00:00:00Z", "aa", [
  finding(1, "permission", "WAKE_LOCK"),
  finding(2, "permission", "读取位置"),
  finding(3, "network", "无联网代码"),
  finding(4, "third_party", "Firebase"),
]);
const v2 = job("two", "2026-11-20T00:00:00Z", "bb", [
  finding(1, "permission", "wake_lock"),
  finding(2, "permission", "读取 通讯录"),
  finding(3, "network", "api.example.com"),
  finding(4, "risk", "明文存密钥"),
  finding(5, "risk", "明文存密钥"),
]);

describe("compareJobs", () => {
  const result = compareJobs(v2, v1);

  it("puts the earlier analysis first whichever way round they are given", () => {
    expect(result.older.id).toBe("one");
    expect(result.newer.id).toBe("two");
    expect(compareJobs(v1, v2).older.id).toBe("one");
  });

  it("reports per category what appeared, what went away and what stayed", () => {
    const byCategory = Object.fromEntries(result.changes.map((change) => [change.category, change]));
    expect(byCategory.permission?.kept.map((item) => item.label)).toEqual(["wake_lock"]);
    expect(byCategory.permission?.added.map((item) => item.label)).toEqual(["读取 通讯录"]);
    expect(byCategory.permission?.removed.map((item) => item.label)).toEqual(["读取位置"]);
    expect(byCategory.network?.added.map((item) => item.label)).toEqual(["api.example.com"]);
    expect(byCategory.network?.removed.map((item) => item.label)).toEqual(["无联网代码"]);
    expect(byCategory.third_party?.removed).toHaveLength(1);
    expect(byCategory.risk?.added).toHaveLength(1);
    expect(byCategory.crypto).toBeUndefined();
    expect(result.changes.map((change) => change.category)).toEqual(["permission", "network", "third_party", "risk"]);
    expect({ added: result.added, removed: result.removed, kept: result.kept }).toEqual({ added: 3, removed: 3, kept: 1 });
  });

  it("matches labels regardless of case, spacing and punctuation, and nothing looser", () => {
    expect(labelKey("WAKE_LOCK")).toBe(labelKey("wake lock"));
    expect(labelKey("读取 通讯录")).toBe(labelKey("读取通讯录。"));
    expect(labelKey("读取位置")).not.toBe(labelKey("读取通讯录"));
  });

  it("knows whether the two analyses looked at the same file", () => {
    expect(sameFile(result)).toBe(false);
    expect(sameFile(compareJobs(v1, job("three", "2026-12-01T00:00:00Z", "aa", [])))).toBe(true);
  });

  it("compares a job with itself as all kept", () => {
    const same = compareJobs(v1, v1);
    expect({ added: same.added, removed: same.removed, kept: same.kept }).toEqual({ added: 0, removed: 0, kept: 4 });
  });
});

describe("compareLink", () => {
  it("encodes both ids", () => {
    expect(compareLink("a b", "c/d")).toBe("/compare?a=a%20b&b=c%2Fd");
  });
});

describe("compareReleases", () => {
  it("keeps the order it is given, whichever was analysed first", () => {
    const earlier = job("a", "2026-01-01T00:00:00Z", "aa", [finding(1, "network", "Calls home")]);
    const later = job("b", "2026-02-01T00:00:00Z", "bb", [finding(1, "permission", "Camera")]);
    const forward = compareReleases(earlier, later);
    const backward = compareReleases(later, earlier);
    expect([forward.older.id, forward.newer.id]).toEqual(["a", "b"]);
    expect([backward.older.id, backward.newer.id]).toEqual(["b", "a"]);
    expect(backward.changes.find((change) => change.category === "network")?.added.map((item) => item.label)).toEqual(["Calls home"]);
    expect(backward.changes.find((change) => change.category === "permission")?.removed.map((item) => item.label)).toEqual(["Camera"]);
  });
});
