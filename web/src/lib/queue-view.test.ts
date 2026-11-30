import { describe, expect, it } from "vitest";
import { aheadRows, dotSize, rangeText, typicalText, deletionText, flowSteps, keySourceText, orbitTurns, ownKeyOffer, queueStep, queueWords, shortHash, waitedText } from "./queue-view";

describe("queue page wording", () => {
  it("says where you stand and how long, without inventing a number", () => {
    expect(queueWords(3, 240)).toEqual({ headline: "你排在第 3 位。", sub: "前面还有 2 个任务在排队，预计约 4 分钟后开始。", ahead: 2, eta: "约 4 分钟后开始", typical: "" });
    expect(queueWords(2, 0)).toEqual({ headline: "你排在第 2 位。", sub: "前面还有 1 个任务在排队。", ahead: 1, eta: "", typical: "" });
    expect(queueWords(1, 45)).toEqual({ headline: "下一个就是你。", sub: "沙箱一空出来，地图就开始生长。", ahead: 0, eta: "约 1 分钟后开始", typical: "" });
    expect(queueWords(1, 0).eta).toBe("马上开始");
    expect(queueWords(0, 0).headline).toBe("下一个就是你。");
    expect(queueWords(1, 45).sub).not.toMatch(/前面/);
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
    expect(typicalText({ low: 90, high: 180, measured: false }, 0)).toBe("这类文件一般要 1.5–3 分钟，大约 2 分钟后能看到完整地图。");
    expect(typicalText({ low: 90, high: 180, measured: true }, 810)).toBe("这类文件最近通常要 1.5–3 分钟，大约 16 分钟后能看到完整地图。");
    expect(typicalText(undefined, 300)).toBe("");
    expect(typicalText({ low: 0, high: 0, measured: false }, 300)).toBe("");
    expect(queueWords(3, 240, { low: 90, high: 180, measured: false }).typical).toContain("1.5–3 分钟");
    expect(queueWords(3, 240, undefined, 1).sub).toBe("前面还有 2 个任务在排队，1 个正在分析，预计约 4 分钟后开始。");
    expect(queueWords(1, 60, undefined, 1).sub).toContain("正在分析的那个一结束");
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
    expect(ownKeyOffer(600, 0)).toBe("改走自带密钥的通道，马上就能开始。");
    expect(ownKeyOffer(600, 180)).toBe("改走自带密钥的通道，大约还要等 3 分钟。");
    expect(ownKeyOffer(120, 600)).toBe("要排在平台额度的任务后面，大约还要等 10 分钟。");
    expect(ownKeyOffer(0, 0)).toBe("等待时间不变。");
    expect(ownKeyOffer(600, undefined)).toBe("");
    expect(ownKeyOffer(600, Number.NaN)).toBe("");
  });
});
