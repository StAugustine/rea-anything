import { describe, expect, it } from "vitest";
import { applyLive, initialLive, parseEvent } from "./live";
import { currentStep, etaText, filledCells, nextSamples, prepOf, prepReading, prepTitle, rateOf, shareOf, stepsOf } from "./prep";
import type { Job } from "./types";

const moving = (done: number, total = 1000) => ({ phase: "transfer" as const, done, total });

describe("prep", () => {
  it("accepts only the phases and counts the server sends", () => {
    expect(prepOf({ phase: "transfer", done: 400, total: 1000 })).toEqual(moving(400));
    expect(prepOf({ phase: "transfer", done: 4000, total: 1000 })).toEqual(moving(1000));
    expect(prepOf({ phase: "download_the_internet", done: 1, total: 2 })).toBeUndefined();
    expect(prepOf({ phase: "transfer", done: -1, total: 2 })).toBeUndefined();
    expect(prepOf({ phase: "sandbox", total: 2 })).toBeUndefined();
    expect(prepOf(null)).toBeUndefined();
  });

  it("names the step from what the sandbox reported", () => {
    expect(currentStep(undefined)).toBeUndefined();
    expect(currentStep({ phase: "unpack", done: 0, total: 9 })).toBe("unpack");
    expect(currentStep(moving(10))).toBe("transfer");
    expect(currentStep(moving(1000))).toBe("verify");
    expect(currentStep({ phase: "sandbox", done: 9, total: 9 })).toBe("sandbox");
    expect(stepsOf(false)).toEqual(["transfer", "verify", "sandbox"]);
    expect(stepsOf(true)[0]).toBe("unpack");
    expect(prepTitle(undefined)).toBe("正在分配隔离沙箱");
    expect(prepReading(moving(425))).toBe("正在传输样本 · 42%");
    expect(prepReading(moving(1000))).toBe("样本已送达，正在核对指纹");
  });

  it("lights one block per 1/64 of the bytes that arrived", () => {
    expect(filledCells(moving(0), 64)).toBe(0);
    expect(filledCells(moving(500), 64)).toBe(32);
    expect(filledCells(moving(1000), 64)).toBe(64);
    expect(filledCells({ phase: "unpack", done: 0, total: 1 }, 64)).toBe(0);
    expect(shareOf({ phase: "sandbox", done: 0, total: 0 })).toBe(1);
    expect(shareOf(moving(5, 0))).toBe(0);
  });

  it("measures the rate over the last few seconds and starts over when a transfer restarts", () => {
    let samples = nextSamples([], moving(0), 0);
    samples = nextSamples(samples, moving(200), 1000);
    samples = nextSamples(samples, moving(400), 2000);
    expect(rateOf(samples)).toBe(200);
    expect(etaText(moving(400), rateOf(samples))).toBe("约 3 秒");
    samples = nextSamples(samples, moving(450), 20000);
    expect(rateOf(samples)).toBeCloseTo(50 / 18, 5);
    expect(nextSamples(samples, moving(10), 21000)).toEqual([{ at: 21000, done: 10 }]);
    expect(nextSamples(samples, { phase: "sandbox", done: 1, total: 1 }, 22000)).toEqual([]);
    expect(rateOf([])).toBe(0);
    expect(etaText(moving(400), 0)).toBe("");
    expect(etaText(moving(0, 600 * 1000), 1000)).toBe("约 10 分钟");
  });

  it("keeps prep only while the job runs", () => {
    const running = initialLive({ status: "running", queue_position: 0, steps: 0, spent_usd: 0, findings: [] } as unknown as Job);
    const event = parseEvent("prep", '{"phase":"unpack","done":0,"total":5}');
    expect(event).toEqual({ kind: "prep", data: { phase: "unpack", done: 0, total: 5 } });
    const unpacking = applyLive(running, event!, 0);
    expect(unpacking.prep?.phase).toBe("unpack");
    expect(unpacking.sawUnpack).toBe(true);
    const sending = applyLive(unpacking, { kind: "prep", data: moving(100) }, 1000);
    expect(sending.sawUnpack).toBe(true);
    expect(sending.prepSamples).toEqual([{ at: 1000, done: 100 }]);
    const ended = applyLive(sending, { kind: "status", data: { status: "completed", queue_position: 0, steps: 0, spent_usd: 0, ahead: [] } });
    expect(ended.prep).toBeUndefined();
    expect(applyLive(ended, { kind: "prep", data: moving(5) }).prep).toBeUndefined();
    expect(parseEvent("prep", "{nope")).toBeUndefined();
  });
});
