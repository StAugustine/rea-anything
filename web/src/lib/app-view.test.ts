import { describe, expect, it } from "vitest";
import { orderReleases, pickReleases, releaseLabel } from "./app-view";
import type { Listing } from "./types";

function release(id: string, version: string | undefined, build: string | undefined, finished: string): Listing {
  const item: Listing = { id, status: "completed", visibility: "public", kind: "apk", size: 1, categories: [], created_at: finished, finished_at: finished };
  if (version !== undefined) item.version = version;
  if (build !== undefined) item.build = build;
  return item;
}

const old = release("a", "3.4", "34", "2026-11-28T00:00:00Z");
const current = release("b", "3.5", "35", "2026-10-01T00:00:00Z");
const currentAgain = release("c", "3.5", "35", "2026-11-20T00:00:00Z");
const unnamed = release("d", undefined, undefined, "2026-12-01T00:00:00Z");

describe("releases of one app", () => {
  it("orders by build number, not by when each was analysed", () => {
    expect(orderReleases([old, current]).map((item) => item.id)).toEqual(["b", "a"]);
    expect(orderReleases([old, current, currentAgain, unnamed]).map((item) => item.id)).toEqual(["c", "b", "a", "d"]);
    expect(orderReleases([release("x", "1", "10", "2026-01-01T00:00:00Z"), release("y", "1", "9", "2026-02-01T00:00:00Z")]).map((item) => item.id)).toEqual(["x", "y"]);
    expect(orderReleases([release("x", "1", "abc", "2026-01-01T00:00:00Z"), release("y", "1", "2", "2025-01-01T00:00:00Z")]).map((item) => item.id)).toEqual(["y", "x"]);
  });

  it("compares the older build with the newer one whichever was analysed first", () => {
    const picked = pickReleases([old, current], "", "");
    expect(picked?.selected.id).toBe("b");
    expect([picked?.older?.id, picked?.newer?.id]).toEqual(["a", "b"]);
    const reversed = pickReleases([old, current], "a", "b");
    expect(reversed?.selected.id).toBe("a");
    expect([reversed?.older?.id, reversed?.newer?.id]).toEqual(["a", "b"]);
  });

  it("falls back to a neighbour, and to nothing when there is only one", () => {
    expect(pickReleases([old, current], "a", "")?.against?.id).toBe("b");
    expect(pickReleases([old, current, currentAgain], "", "")?.against?.id).toBe("a");
    expect(pickReleases([old, current, currentAgain], "b", "")?.against?.id).toBe("a");
    expect(pickReleases([old, current, currentAgain], "a", "")?.against?.id).toBe("b");
    expect(pickReleases([current, currentAgain], "", "")?.against?.id).toBe("b");
    expect(pickReleases([old, current], "a", "a")?.against?.id).toBe("b");
    expect(pickReleases([old, current], "zz", "yy")?.selected.id).toBe("b");
    const alone = pickReleases([old], "", "");
    expect(alone?.against).toBeUndefined();
    expect(alone?.older).toBeUndefined();
    expect(pickReleases([], "", "")).toBeUndefined();
  });

  it("tells two analyses of one version apart and says they are the same version", () => {
    const ordered = orderReleases([old, current, currentAgain]);
    expect(releaseLabel(current, ordered)).toBe("v3.5 · 第 1 次分析");
    expect(releaseLabel(currentAgain, ordered)).toBe("v3.5 · 第 2 次分析");
    expect(releaseLabel(old, ordered)).toBe("v3.4");
    expect(releaseLabel(unnamed, [unnamed])).toBe("没有写版本");
    expect(pickReleases([current, currentAgain], "", "")?.sameVersion).toBe(true);
    expect(pickReleases([old, current], "", "")?.sameVersion).toBe(false);
  });
});
