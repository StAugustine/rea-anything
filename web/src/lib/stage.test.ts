import { describe, expect, it } from "vitest";
import { quietText, elapsedSeconds, isFirstLoad, isIndexing, laterStage, noticeFor, remaining, stageOf, stages, tabTitle } from "./stage";

const call = (tool: string, calls: number, inFlight: boolean) => ({ tool, calls, in_flight: inFlight });

describe("stage", () => {
  it("reads the stage from the activity as the server sends it", () => {
    expect(stages).toEqual(["准备", "载入代码", "阅读", "整理"]);
    expect(stageOf(undefined)).toBe(0);
    expect(stageOf(call("other", 0, false))).toBe(0);
    expect(stageOf(call("open_binary", 0, true))).toBe(1);
    expect(stageOf(call("open_binary", 1, false))).toBe(2);
    expect(stageOf(call("procedure_pseudo_code", 1, true))).toBe(2);
    expect(stageOf(call("emit_finding", 0, true))).toBe(2);
    expect(stageOf(call("write_overview", 30, true))).toBe(3);
  });

  it("never goes backwards", () => {
    let stage = 0;
    const seen: number[] = [];
    for (const activity of [call("open_binary", 0, true), call("open_binary", 1, false), call("search_strings", 1, true), call("write_overview", 9, true), call("emit_finding", 10, true)]) {
      stage = laterStage(stage, activity);
      seen.push(stage);
    }
    expect(seen).toEqual([1, 2, 2, 3, 3]);
  });

  it("calls it indexing on the first load or after a long quiet spell with a real tool", () => {
    expect(isIndexing(call("open_binary", 0, true), 0)).toBe(true);
    expect(isIndexing(call("procedure_pseudo_code", 6, true), 10)).toBe(false);
    expect(isIndexing(call("procedure_pseudo_code", 6, true), 45)).toBe(true);
    expect(isIndexing(call("procedure_pseudo_code", 6, false), 50)).toBe(false);
    expect(isIndexing(call("emit_finding", 0, true), 500)).toBe(false);
    expect(isIndexing(call("other", 3, true), 500)).toBe(false);
    expect(isIndexing(undefined, 500)).toBe(false);
    expect(isFirstLoad(call("open_binary", 1, true))).toBe(false);
  });
});

describe("remaining", () => {
  const expected = { low: 90, high: 180, measured: false };
  it("gives a range that only moves in half-minute steps and never goes negative", () => {
    expect(remaining(expected, 0)).toEqual({ text: "预计还要 1.5–3 分钟", overdue: false, share: 0 });
    expect(remaining(expected, 29).text).toBe("预计还要 1.5–3 分钟");
    expect(remaining(expected, 31).text).toBe("预计还要 1–2.5 分钟");
    expect(remaining(expected, 100).text).toBe("预计还要不到 1.5 分钟");
    expect(remaining(expected, 125).text).toBe("预计还要不到 1 分钟");
    expect(remaining(expected, 95).share).toBe(0.5);
  });
  it("says it is slower than usual past the top of the range", () => {
    expect(remaining(expected, 180)).toEqual({ text: "比同类慢一些，还在跑", overdue: true, share: 1 });
    expect(remaining(expected, 9999).overdue).toBe(true);
  });
  it("says nothing when it does not know", () => {
    expect(remaining(undefined, 10).text).toBe("");
    expect(remaining(expected, Number.NaN).text).toBe("");
    expect(remaining({ low: 0, high: 0, measured: false }, 10).text).toBe("");
    expect([quietText(50), quietText(185), quietText(99999), quietText(Number.NaN)]).toEqual(["已经有一阵", "已经 3 分钟", "已经一个多小时", "已经有一阵"]);
    expect(elapsedSeconds(undefined, 5)).toBeNaN();
    expect(elapsedSeconds("2026-01-01T00:00:00Z", Date.parse("2026-01-01T00:01:05Z"))).toBe(65);
    expect(elapsedSeconds("2026-01-01T00:00:10Z", Date.parse("2026-01-01T00:00:00Z"))).toBeNaN();
  });
});

describe("tab title and notices", () => {
  it("puts the state first so it shows in a narrow tab", () => {
    expect(tabTitle("queued", 3, 0, "level.apk")).toBe("(第 3 位) level.apk");
    expect(tabTitle("running", 0, 14, "level.apk")).toBe("(14) 正在读 · level.apk");
    expect(tabTitle("completed", 0, 19, "level.apk")).toBe("✓ 完成 · level.apk");
    expect(tabTitle("timeout", 0, 3, "level.apk")).toBe("提前收尾 · level.apk");
    expect(tabTitle("failed", 0, 0, "level.apk")).toBe("没有完成 · level.apk");
  });
  it("notifies on start and on every kind of ending, once", () => {
    expect(noticeFor("queued", "running", "a.apk")?.title).toBe("开始分析了 · a.apk");
    expect(noticeFor("running", "completed", "a.apk")).toEqual({ title: "✓ 完成 · a.apk", body: "地图画完了，回来看看。" });
    expect(noticeFor("running", "timeout", "a.apk")?.body).toContain("都保留着");
    expect(noticeFor("queued", "failed", "a.apk")?.title).toBe("没有完成 · a.apk");
    expect(noticeFor("running", "running", "a.apk")).toBeUndefined();
    expect(noticeFor("completed", "completed", "a.apk")).toBeUndefined();
    expect(noticeFor("completed", "failed", "a.apk")).toBeUndefined();
  });
});
