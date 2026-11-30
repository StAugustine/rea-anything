import { describe, expect, it } from "vitest";
import { applyLive, initialLive, parseEvent } from "./live";
import { clockText, confidenceName, eyebrowText, filterOptions, headlineOf, matchesView, readingText, spendText, toneOf } from "./progress";
import type { Finding, Job } from "./types";

const finding = (category: string, label = "x"): Finding => ({ seq: 1, category, label, summary: "", evidence: [], confidence: "observed", time: "" }) as unknown as Finding;

describe("filters", () => {
  it("offers the three groups with counts, and the notable ones only when there are any", () => {
    const findings = [finding("identity"), finding("network"), finding("permission"), finding("risk")];
    expect(filterOptions(findings).map((option) => [option.id, option.count])).toEqual([
      ["all", 4],
      ["own", 2],
      ["out", 1],
      ["perm", 1],
      ["notable", 1],
    ]);
    expect(filterOptions([finding("identity")]).map((option) => option.id)).toEqual(["all", "own", "out", "perm"]);
  });

  it("matches by group or by the notable overlay", () => {
    expect(matchesView(finding("risk"), "own")).toBe(true);
    expect(matchesView(finding("risk"), "notable")).toBe(true);
    expect(matchesView(finding("network"), "own")).toBe(false);
    expect(matchesView(finding("network"), "all")).toBe(true);
    expect(matchesView(finding("made_up"), "own")).toBe(false);
  });
});

describe("progress bar wording", () => {
  it("shows elapsed time as a clock and nothing when it cannot tell", () => {
    const start = "2026-11-28T08:00:00Z";
    const at = (seconds: number) => Date.parse(start) + seconds * 1000;
    expect(clockText(start, at(88))).toBe("01:28");
    expect(clockText(start, at(3723))).toBe("1:02:03");
    expect(clockText(start, at(-1))).toBe("");
    expect(clockText(undefined, at(5))).toBe("");
  });

  it("shows spend without inventing a limit", () => {
    expect(spendText(0)).toBe("$0.00");
    expect(spendText(0.0061)).toBe("$0.0061");
    expect(spendText(0.0199)).toBe("$0.02");
    expect(spendText(Number.NaN)).toBe("$0.00");
  });

  it("says what is being read from the activity, as a fixed phrase plus a symbol", () => {
    expect(readingText("running", { tool: "inspect_android_class", symbol: "a.b.Level", in_flight: true, calls: 3 }, undefined)).toBe("正在执行：类检查 · a.b.Level");
    expect(readingText("running", { tool: "search_strings", in_flight: false, calls: 4 }, undefined)).toBe("已完成：字符串检索");
    expect(readingText("running", { tool: "write_overview", in_flight: true, calls: 9 }, undefined)).toBe("正在执行：整理概览");
    expect(readingText("running", { tool: "emit_finding", in_flight: true, calls: 2 }, finding("identity", "气泡水平仪"))).toBe("最新发现：气泡水平仪");
    expect(readingText("running", undefined, undefined)).toBe("正在初始化沙箱");
    expect(readingText("completed", { tool: "search_strings", in_flight: true, calls: 1 }, undefined)).toBe("已结束，沙箱已销毁");
    expect(readingText("timeout", undefined, finding("identity"))).toBe("已结束，沙箱已销毁");
  });

  it("names the state and picks the tone by whether anything was found", () => {
    expect(eyebrowText("running", 0, undefined)).toBe("分析中 · 0 个发现");
    expect(eyebrowText("running", 14, { ...finding("behavior"), seq: 14 })).toBe("刚读到 · #14 · 行为");
    expect(eyebrowText("completed", 19, finding("behavior"))).toBe("完成 · 19 个发现");
    expect(headlineOf({ ...finding("sensor", "只用加速度计"), summary: "getRequiredSensors() 只返回类型 1；虽然没有注册磁力计，仍把数组传下去。" })).toBe("只用加速度计：getRequiredSensors() 只返回类型 1");
    expect(headlineOf({ ...finding("sensor", "只用加速度计"), summary: "" })).toBe("只用加速度计");
    expect([...headlineOf({ ...finding("sensor", "x"), summary: "长".repeat(200) })].length).toBeLessThan(70);
    expect(confidenceName("observed")).toBe("实证");
    expect(confidenceName("inferred")).toBe("推断");
    expect(confidenceName("speculative")).toBe("猜测");
    expect(toneOf("completed", 19)).toBe("done");
    expect(toneOf("timeout", 15)).toBe("early");
    expect(toneOf("failed", 16)).toBe("early");
    expect(toneOf("failed", 0)).toBe("none");
    expect(toneOf("queued", 0)).toBe("wait");
  });
});

describe("activity events", () => {
  const job = { status: "running", queue_position: 0, steps: 2, spent_usd: 0.001, findings: [] } as unknown as Job;

  it("are accepted only in the shape the server sends, and dropped otherwise", () => {
    expect(parseEvent("activity", `{"tool":"inspect_android_class","symbol":"a.b.Level","in_flight":true,"calls":3}`)).toEqual({
      kind: "activity",
      data: { tool: "inspect_android_class", symbol: "a.b.Level", in_flight: true, calls: 3 },
    });
    expect(parseEvent("activity", `{"tool":"search_strings","in_flight":false,"calls":4}`)?.kind).toBe("activity");
    expect(parseEvent("activity", `{"tool":"<img src=x>","in_flight":true,"calls":1}`)).toBeUndefined();
    expect(parseEvent("activity", `{"in_flight":true}`)).toBeUndefined();
    expect(parseEvent("activity", `not json`)).toBeUndefined();
    const odd = parseEvent("activity", `{"tool":"search_strings","symbol":"a b; rm -rf","in_flight":"yes","calls":-4}`);
    expect(odd).toEqual({ kind: "activity", data: { tool: "search_strings", in_flight: false, calls: 0 } });
  });

  it("update the live state while running and are cleared when the job ends", () => {
    const event = parseEvent("activity", `{"tool":"search_strings","in_flight":true,"calls":4}`);
    if (!event) throw new Error("expected an event");
    const running = applyLive(initialLive(job), event);
    expect(running.activity?.tool).toBe("search_strings");
    const spent = applyLive(running, { kind: "status", data: { status: "running", queue_position: 0, steps: 3, spent_usd: 0.004 } });
    expect(spent.spentUsd).toBe(0.004);
    expect(spent.activity?.tool).toBe("search_strings");
    const done = applyLive(spent, { kind: "status", data: { status: "completed", queue_position: 0, steps: 5, spent_usd: 0.01 } });
    expect(done.activity).toBeUndefined();
    expect(applyLive(done, event).activity).toBeUndefined();
  });
});
