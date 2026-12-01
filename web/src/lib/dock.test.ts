import { describe, expect, it } from "vitest";
import { activeIds, dockView } from "./dock";
import { categories, type JobStatus, type Listing } from "./types";

function job(id: string, status: JobStatus, created: string, findings = 0): Listing {
  return { ...unnamedJob(id, status, created, findings), app_name: `app-${id}` };
}

function unnamedJob(id: string, status: JobStatus, created: string, findings = 0): Listing {
  return { id, status, kind: "apk", size: 1, categories: Array.from({ length: findings }, () => categories[0]), created_at: created };
}

const none = new Set<string>();

describe("dockView", () => {
  it("shows the newest active job and counts the rest", () => {
    const items = [job("a", "running", "2026-11-30T01:00:00Z", 3), job("b", "queued", "2026-11-30T02:00:00Z"), job("c", "completed", "2026-11-29T00:00:00Z")];
    expect(dockView(items, none, none, "/")).toMatchObject({ id: "b", tone: "queued", more: 1 });
    expect(activeIds(items)).toEqual(["a", "b"]);
  });

  it("names an unnamed job by its type and size", () => {
    const unnamed = { ...unnamedJob("a", "running", "2026-11-30T01:00:00Z"), size: 2048 };
    expect(dockView([unnamed], none, none, "/")?.name).toMatch(/^APK · /);
  });

  it("reports findings while running", () => {
    expect(dockView([job("a", "running", "2026-11-30T01:00:00Z", 3)], none, none, "/")).toMatchObject({ tone: "running", detail: "已有 3 条发现" });
  });

  it("hides on the job's own page", () => {
    expect(dockView([job("a", "running", "2026-11-30T01:00:00Z")], none, none, "/jobs/a")).toBeUndefined();
    expect(dockView([job("a", "running", "2026-11-30T01:00:00Z")], none, none, "/jobs/b")).toBeDefined();
  });

  it("announces a watched job that finished until dismissed", () => {
    const items = [job("a", "completed", "2026-11-30T01:00:00Z", 2), job("b", "failed", "2026-11-30T00:00:00Z")];
    expect(dockView(items, none, none, "/")).toBeUndefined();
    expect(dockView(items, new Set(["a"]), none, "/")).toMatchObject({ id: "a", tone: "done", more: 0 });
    expect(dockView(items, new Set(["a", "b"]), new Set(["a"]), "/")).toMatchObject({ id: "b", tone: "ended" });
  });
});
