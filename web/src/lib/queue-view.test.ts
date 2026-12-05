import { describe, expect, it } from "vitest";
import { aheadRows, dotSize, rangeText, typicalText, deletionText, flowSteps, keySourceText, orbitTurns, ownKeyOffer, platformHold, publicQueueText, queueStep, queueWords, shortHash, waitedText } from "./queue-view";

describe("queue page wording", () => {
  it("says where you stand and how long, without inventing a number", () => {
    expect(queueWords(3, 240)).toEqual({ headline: "当前排第 3 位。", sub: "前方还有 2 个任务排队，预计约 4 分钟后开始。", ahead: 2, eta: "约 4 分钟后开始", typical: "" });
    expect(queueWords(2, 0)).toEqual({ headline: "当前排第 2 位。", sub: "前方还有 1 个任务排队。", ahead: 1, eta: "", typical: "" });
    expect(queueWords(1, 45)).toEqual({ headline: "即将开始。", sub: "沙箱空闲后将立即开始。", ahead: 0, eta: "约 1 分钟后开始", typical: "" });
    expect(queueWords(1, 0).eta).toBe("即将开始");
    expect(queueWords(0, 0).headline).toBe("即将开始。");
    expect(queueWords(1, 45).sub).not.toMatch(/前方/);
  });

  it("puts the queue third of seven steps", () => {
    expect(flowSteps).toHaveLength(7);
    expect(flowSteps[queueStep]).toBe("排队");
  });

  it("counts the wait coarsely so the page does not tick every second", () => {
    const start = "2026-11-28T08:00:00Z";
    const at = (seconds: number) => Date.parse(start) + seconds * 1000;
    expect(waitedText(start, at(42))).toBe("已等不到 1 分钟");
    expect(waitedText(start, at(150))).toBe("已等 2 分钟");
    expect(waitedText(start, at(3 * 3600 + 5))).toBe("已等 3 小时");
    expect(waitedText(start, at(2 * 86400))).toBe("已等 2 天");
    expect(waitedText(start, at(-5))).toBe("");
    expect(waitedText("nonsense", at(5))).toBe("");
  });

  it("says when the original file goes, from the time the server gave", () => {
    const now = Date.parse("2026-11-28T08:00:00Z");
    expect(deletionText("2026-11-28T14:00:00Z", now)).toBe("约 6 小时后");
    expect(deletionText("2026-11-28T08:20:00Z", now)).toBe("约 20 分钟后");
    expect(deletionText("2026-12-05T08:00:00Z", now)).toBe("约 7 天后");
    expect(deletionText("2026-11-28T07:00:00Z", now)).toBe("分析结束后删除");
    expect(deletionText(undefined, now)).toBe("到期自动删除");
    expect(deletionText("soon", now)).toBe("到期自动删除");
  });

  it("puts the tasks ahead first from the top of the orbit and you after them", () => {
    expect(orbitTurns(2)).toEqual({ ahead: [0, 0.25], self: 0.5 });
    expect(orbitTurns(0)).toEqual({ ahead: [], self: 0 });
    const crowded = orbitTurns(7);
    expect(crowded.ahead).toHaveLength(7);
    expect(crowded.self).toBeCloseTo(7 / 8);
    expect(new Set([...crowded.ahead, crowded.self]).size).toBe(8);
  });

  it("names the key source and shortens the hash", () => {
    expect(keySourceText("platform")).toBe("平台额度");
    expect(keySourceText("user")).toBe("你的密钥");
    expect(keySourceText(undefined)).toBe("");
    expect(shortHash("fbe2fa19b05adc4d1335f7a2456c138b8483b643746c45dee6c6fb14ca7a6db8")).toBe("fbe2fa19…a6db8");
    expect(shortHash("abc")).toBe("abc");
  });
});

describe("expected ranges", () => {
  it("writes a range in minutes and never a countdown", () => {
    expect(rangeText(90, 180)).toBe("1.5–3 分钟");
    expect(rangeText(180, 600)).toBe("3–10 分钟");
    expect(rangeText(30, 60)).toBe("不到 1 分钟");
    expect(rangeText(0, 90)).toBe("0.5–1.5 分钟");
    expect(rangeText(120, 120)).toBe("约 2 分钟");
    expect(rangeText(0, 0)).toBe("");
    expect(rangeText(Number.NaN, 60)).toBe("");
  });

  it("says whether the range was measured and when the whole map is likely", () => {
    expect(typicalText({ low: 90, high: 180, measured: false }, 0)).toBe("同类文件一般耗时 1.5–3 分钟，预计约 2 分钟后可查看完整报告。");
    expect(typicalText({ low: 90, high: 180, measured: true }, 810)).toBe("同类文件近期通常耗时 1.5–3 分钟，预计约 16 分钟后可查看完整报告。");
    expect(typicalText(undefined, 300)).toBe("");
    expect(typicalText({ low: 0, high: 0, measured: false }, 300)).toBe("");
    expect(queueWords(3, 240, { low: 90, high: 180, measured: false }).typical).toContain("1.5–3 分钟");
    expect(queueWords(3, 240, undefined, 1).sub).toBe("前方还有 2 个任务排队，1 个分析中，预计约 4 分钟后开始。");
    expect(queueWords(1, 60, undefined, 1).sub).toContain("当前任务完成后");
  });

  it("lists what is ahead with a dot that grows with the expected time", () => {
    const rows = aheadRows([
      { kind: "elf", low: 60, high: 480, running: true, overdue: false },
      { kind: "apk", low: 90, high: 180, running: false, overdue: false },
      { kind: "apk", low: 30, high: 30, running: true, overdue: true },
    ]);
    expect(rows.map((row) => row.time)).toEqual(["正在分析，还剩 1–8 分钟", "预计 1.5–3 分钟", "正在分析，比同类慢一些，还在跑"]);
    expect(rows.map((row) => row.running)).toEqual([true, false, true]);
    expect(rows[0]?.name).toBe("Linux 程序");
    expect(new Set(rows.map((row) => row.key)).size).toBe(3);
    expect(dotSize(60)).toBeLessThan(dotSize(480));
    expect(dotSize(480)).toBeLessThan(dotSize(1200));
    expect(dotSize(99999)).toBe(dotSize(1200));
    expect(dotSize(-5)).toBe(8);
  });
});

describe("ownKeyOffer", () => {
  it("says what switching to one's own key does to the wait", () => {
    expect(ownKeyOffer(600, 0)).toBe("改走自带密钥通道，可立即开始。");
    expect(ownKeyOffer(600, 180)).toBe("改走自带密钥通道，预计约 3 分钟。");
    expect(ownKeyOffer(120, 600)).toBe("需排在平台额度任务之后，预计约 10 分钟。");
    expect(ownKeyOffer(0, 0)).toBe("预计等待时间不变。");
    expect(ownKeyOffer(600, undefined)).toBe("");
    expect(ownKeyOffer(600, Number.NaN)).toBe("");
  });
});

describe("publicQueueText", () => {
  const busy = { queued: 2, running: 1, waitSeconds: 420, ownKeyWaitSeconds: 0 };

  it("tells anyone how loaded the sandbox is and when a new upload would start", () => {
    expect(publicQueueText(busy, false)).toBe("正在分析 1 个、排队 2 个，现在上传预计约 7 分钟后开始。");
    expect(publicQueueText(busy, true)).toBe("正在分析 1 个、排队 2 个，现在上传马上就能开始。");
  });

  it("says plainly when nothing is running", () => {
    expect(publicQueueText({ queued: 0, running: 0, waitSeconds: 0, ownKeyWaitSeconds: 0 }, false)).toBe("当前空闲，上传后马上开始。");
  });

  it("falls back to the bare count when an older server gives no estimate", () => {
    expect(publicQueueText({ queued: 3, running: undefined, waitSeconds: undefined, ownKeyWaitSeconds: undefined }, false)).toBe("前方还有 3 个任务。");
    expect(publicQueueText({ queued: 0, running: undefined, waitSeconds: undefined, ownKeyWaitSeconds: undefined }, false)).toBe("当前无需排队。");
    expect(publicQueueText(undefined, false)).toBe("");
  });
});


describe("platformHold", () => {
  it("explains a paused or offline platform instead of counting down", () => {
    expect(platformHold(undefined)).toBeUndefined();
    expect(platformHold("paused")?.headline).toContain("任务已保留");
    expect(platformHold("offline")?.sub).toContain("无需重新上传");
  });

  it("warns before upload only on the platform-key path", () => {
    const queue = { queued: 2, running: 0, waitSeconds: 60, ownKeyWaitSeconds: 0, platform: "paused" as const };
    expect(publicQueueText(queue, false)).toContain("急用请改用自己的密钥");
    expect(publicQueueText(queue, true)).not.toContain("暂时不可用");
  });
});
