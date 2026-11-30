import { describe, expect, it } from "vitest";
import { addSample, progressDetail, rateOf, remainingText, speedText, uploadView, type RateSample } from "./upload-rate";

const mb = 1024 * 1024;

function feed(points: [number, number][]): RateSample[] {
  return points.reduce<RateSample[]>((samples, [at, bytes]) => addSample(samples, { at, bytes }), []);
}

describe("upload rate", () => {
  it("waits for enough time before measuring", () => {
    expect(rateOf(feed([[0, 0], [300, mb]]))).toBeUndefined();
    expect(rateOf(feed([[0, 0], [1000, 2 * mb]]))).toBe(2 * mb);
  });

  it("measures only the recent window", () => {
    const samples = feed([[0, 0], [1000, 10 * mb], [5000, 11 * mb], [6000, 12 * mb]]);
    expect(samples[0]).toEqual({ at: 5000, bytes: 11 * mb });
    expect(rateOf(samples)).toBe(mb);
  });

  it("restarts when the byte count goes backwards", () => {
    const samples = feed([[0, 0], [1000, 8 * mb], [1500, 4 * mb]]);
    expect(samples).toEqual([{ at: 1500, bytes: 4 * mb }]);
  });

  it("derives percent, speed and time left", () => {
    const view = uploadView(feed([[0, 0], [2000, 20 * mb]]), 100 * mb);
    expect(view.percent).toBe(20);
    expect(view.bytesPerSecond).toBe(10 * mb);
    expect(view.remainingSeconds).toBe(8);
    expect(progressDetail(view)).toBe("20.0 MB / 100 MB · 10.0 MB/s · 剩余约 10 秒");
  });

  it("drops speed once every byte is sent", () => {
    expect(progressDetail(uploadView(feed([[0, 0], [1000, 4 * mb]]), 4 * mb))).toBe("4.0 MB / 4.0 MB");
  });

  it("words speed and time left", () => {
    expect(speedText(undefined)).toBe("正在测速");
    expect(remainingText(undefined)).toBe("");
    expect(remainingText(3)).toBe("即将完成");
    expect(remainingText(42)).toBe("剩余约 45 秒");
    expect(remainingText(122)).toBe("剩余约 2 分钟");
    expect(remainingText(150)).toBe("剩余约 2 分 30 秒");
    expect(remainingText(7200)).toBe("剩余约 2 小时");
  });
});
