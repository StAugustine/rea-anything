import { describe, expect, it } from "vitest";
import { arcPath, pingOf, pointAt, remember, sectors } from "./scan";

describe("scan pings", () => {
  it("places the same tool call at the same spot every time", () => {
    const call = { tool: "inspect_android_class", symbol: "Level", in_flight: true, calls: 3 };
    expect(pingOf(call)).toEqual(pingOf({ ...call }));
    expect(pingOf(call)?.label).toBe("Level");
  });

  it("keeps every ping inside a sector and inside the radar", () => {
    for (let calls = 0; calls < 200; calls += 1) {
      const ping = pingOf({ tool: "search_android_classes", in_flight: calls % 2 === 0, calls });
      expect(ping).toBeDefined();
      if (!ping) continue;
      const inside = sectors.some((sector) => {
        const angle = ping.angle < sector.from ? ping.angle + 360 : ping.angle;
        return angle >= sector.from && angle <= sector.to;
      });
      expect(inside).toBe(true);
      expect(ping.radius).toBeGreaterThanOrEqual(0.36);
      expect(ping.radius).toBeLessThanOrEqual(0.74);
    }
  });

  it("does not ping for findings, the overview or unnamed tools", () => {
    for (const tool of ["emit_finding", "write_overview", "other"]) expect(pingOf({ tool, in_flight: true, calls: 1 })).toBeUndefined();
  });

  it("remembers the last few distinct pings", () => {
    const pings = [1, 2, 3, 4].map((calls) => pingOf({ tool: "inspect_android_method", in_flight: false, calls }));
    let kept = remember([], pings[0], 3);
    kept = remember(kept, pings[0], 3);
    expect(kept).toHaveLength(1);
    for (const ping of pings.slice(1)) kept = remember(kept, ping, 3);
    expect(kept.map((ping) => ping.key)).toEqual(pings.slice(1).map((ping) => ping?.key));
  });

  it("draws arcs on the unit radar", () => {
    expect(pointAt(0, 1)).toEqual({ x: 100, y: 50 });
    expect(arcPath(0, 90, 1)).toBe("M 100.000 50.000 A 50 50 0 0 1 50.000 100.000");
  });
});
