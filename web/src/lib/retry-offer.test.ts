import { describe, expect, it } from "vitest";
import { keptForText, retryOffer, urgent } from "./retry-offer";
import { stateCard } from "./state-card";

const stopped = stateCard({ status: "failed", error: "the analysis sandbox failed", findings: 8, keySource: "platform" });
const budget = stateCard({ status: "failed", error: "today's platform budget is used up, try again tomorrow", findings: 0 });
const gone = stateCard({ status: "failed", error: "the uploaded file is no longer available", findings: 0 });
const done = stateCard({ status: "completed", findings: 12 });

describe("retry offer", () => {
  it("offers a platform retry to the owner of an interrupted run, with the file's expiry", () => {
    expect(retryOffer(stopped, true, 8, "2026-12-01T10:01:55Z")).toEqual({ platform: true, kept: 8, expiresAt: Date.parse("2026-12-01T10:01:55Z") });
  });

  it("offers only the own-key retry when the platform cannot run it", () => {
    expect(retryOffer(budget, true, 0, undefined)).toEqual({ platform: false, kept: 0 });
  });

  it("offers nothing to visitors, to finished runs or when the file is gone", () => {
    expect(retryOffer(stopped, false, 8, undefined)).toBeUndefined();
    expect(retryOffer(done, true, 12, undefined)).toBeUndefined();
    expect(retryOffer(gone, true, 0, undefined)).toBeUndefined();
  });

  it("says how long the file is kept in hours and minutes", () => {
    expect(keptForText(5 * 3_600_000 + 24 * 60_000 + 30_000)).toBe("5 小时 24 分");
    expect(keptForText(2 * 3_600_000)).toBe("2 小时");
    expect(keptForText(12 * 60_000)).toBe("12 分钟");
    expect(keptForText(20_000)).toBe("1 分钟");
    expect(keptForText(0)).toBe("");
  });

  it("turns urgent in the last hour", () => {
    expect(urgent(59 * 60_000)).toBe(true);
    expect(urgent(61 * 60_000)).toBe(false);
    expect(urgent(-1)).toBe(false);
  });
});

describe("a sample that reached the sandbox too late", () => {
  it("says the analysis never started and offers a retry", () => {
    const card = stateCard({ status: "failed", error: "the sample did not reach the analysis sandbox in time", findings: 0 });
    expect(card.key).toBe("transfer_slow");
    expect(card.label).toBe("未启动");
    expect(retryOffer(card, true, 0, undefined)).toEqual({ platform: true, kept: 0 });
  });
});
