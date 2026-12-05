import { describe, expect, it } from "vitest";
import { applyLive, parseEvent, type LiveState, aheadOf, expectedOf } from "./live";
import type { Finding } from "./types";

function finding(seq: number, category: Finding["category"]): Finding {
  return { seq, category, label: `f${seq}`, summary: "s", evidence: [{ source: "x" }], confidence: "observed", time: "2026-11-28T00:00:00Z" };
}

const queued: LiveState = { status: "queued", expected: undefined, ahead: [], stage: 0, startedAt: undefined, queuePosition: 2, waitSeconds: 240, platformState: undefined, steps: 0, spentUsd: 0, activity: undefined, prep: undefined, sawUnpack: false, prepSamples: [], findings: [] };

describe("applyLive", () => {
  it("tracks queue position, status and steps", () => {
    const running = applyLive(queued, { kind: "status", data: { status: "running", queue_position: 0, steps: 3, spent_usd: 0.01 } });
    expect(running).toMatchObject({ status: "running", queuePosition: 0, steps: 3 });
    expect(running.waitSeconds).toBe(0);
    const stillQueued = applyLive(queued, { kind: "status", data: { status: "queued", queue_position: 1, wait_seconds: 90, steps: 0, spent_usd: 0 } });
    expect(stillQueued).toMatchObject({ queuePosition: 1, waitSeconds: 90 });
    expect(parseEvent("status", '{"status":"queued","queue_position":3,"wait_seconds":"soon"}')).toMatchObject({ data: { wait_seconds: 0 } });
    expect(parseEvent("status", '{"status":"queued","queue_position":3,"wait_seconds":-5}')).toMatchObject({ data: { wait_seconds: 0 } });
    expect(queued.status).toBe("queued");
  });

  it("carries why a platform-key job is held and drops it once the platform is back", () => {
    const parsed = parseEvent("status", '{"status":"queued","queue_position":1,"platform_state":"paused"}');
    expect(parsed).toMatchObject({ data: { platform_state: "paused" } });
    expect(parseEvent("status", '{"status":"queued","queue_position":1,"platform_state":"<b>"}')?.data).not.toHaveProperty("platform_state");
    const held = applyLive(queued, parsed!);
    expect(held.platformState).toBe("paused");
    expect(applyLive(held, { kind: "status", data: { status: "queued", queue_position: 1, steps: 0, spent_usd: 0 } }).platformState).toBeUndefined();
  });

  it("appends findings in sequence order and ignores replays", () => {
    let state = applyLive(queued, { kind: "finding", data: finding(2, "network") });
    state = applyLive(state, { kind: "finding", data: finding(1, "identity") });
    const again = applyLive(state, { kind: "finding", data: finding(2, "network") });
    expect(state.findings.map((item) => item.seq)).toEqual([1, 2]);
    expect(again).toBe(state);
  });
});

describe("parseEvent", () => {
  it("accepts well-formed payloads", () => {
    expect(parseEvent("status", '{"status":"running","queue_position":0,"steps":1,"spent_usd":0}')?.kind).toBe("status");
    expect(parseEvent("finding", JSON.stringify(finding(1, "risk")))?.kind).toBe("finding");
  });

  it("rejects malformed payloads", () => {
    expect(parseEvent("status", "not json")).toBeUndefined();
    expect(parseEvent("status", '{"status":5}')).toBeUndefined();
    expect(parseEvent("finding", '{"seq":"1","label":"x"}')).toBeUndefined();
    expect(parseEvent("finding", "null")).toBeUndefined();
  });
});

describe("expected time and the queue ahead", () => {
  it("takes them from a status event and drops what is malformed", () => {
    const event = parseEvent("status", JSON.stringify({
      status: "queued", queue_position: 2, wait_seconds: 150, steps: 0, spent_usd: 0,
      expected: { low: 90, high: 180, measured: true },
      ahead: [
        { kind: "apk", low: 30, high: 90, running: true },
        { kind: "<script>", low: 30, high: 90, running: false },
        { kind: "elf", low: 500, high: 90, running: false },
        { kind: "elf", low: "1", high: 90 },
        null,
        { kind: "ipa", low: 180, high: 600, running: false },
      ],
    }));
    expect(event?.kind).toBe("status");
    if (event?.kind !== "status") return;
    expect(event.data.expected).toEqual({ low: 90, high: 180, measured: true });
    expect(event.data.ahead).toEqual([
      { kind: "apk", low: 30, high: 90, running: true, overdue: false },
      { kind: "ipa", low: 180, high: 600, running: false, overdue: false },
    ]);
  });

  it("treats a missing or empty range as unknown", () => {
    expect(expectedOf({ low: 0, high: 0, measured: false })).toBeUndefined();
    expect(expectedOf(undefined)).toBeUndefined();
    expect(aheadOf("nope")).toEqual([]);
    expect(aheadOf(Array.from({ length: 30 }, () => ({ kind: "apk", low: 1, high: 2, running: false })))).toHaveLength(8);
  });
});

describe("start time", () => {
  it("is taken from the first running status when the page opened while the job was queued", () => {
    const queued: LiveState = { status: "queued", expected: undefined, ahead: [], stage: 0, startedAt: undefined, queuePosition: 1, waitSeconds: 0, platformState: undefined, steps: 0, spentUsd: 0, activity: undefined, prep: undefined, sawUnpack: false, prepSamples: [], findings: [] };
    const status = (name: "queued" | "running") => ({ kind: "status" as const, data: { status: name, queue_position: 0, steps: 0, spent_usd: 0 } });
    expect(applyLive(queued, status("queued"), 1000).startedAt).toBeUndefined();
    const running = applyLive(queued, status("running"), Date.parse("2026-01-01T00:00:05Z"));
    expect(running.startedAt).toBe("2026-01-01T00:00:05.000Z");
    expect(applyLive(running, status("running"), Date.parse("2026-01-01T00:09:00Z")).startedAt).toBe("2026-01-01T00:00:05.000Z");
  });
});
