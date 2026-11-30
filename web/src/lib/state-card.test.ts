import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { stateCard, type CardKey } from "./state-card";
import type { Job } from "./types";

const directory = fileURLToPath(new URL("../../fixtures/jobs/", import.meta.url));
const jobs = readdirSync(directory)
  .filter((name) => name.endsWith(".json"))
  .map((name) => ({ name: name.slice(0, -".json".length), job: JSON.parse(readFileSync(directory + name, "utf8")) as Job }));

function cardOf(job: Job) {
  return stateCard({ status: job.status, error: job.error, findings: job.findings.length, limitations: job.overview?.limitations, takenDown: job.taken_down, queuePosition: job.queue_position, waitSeconds: job.wait_seconds, mine: job.mine, visibility: job.visibility });
}

describe("state cards", () => {
  it("gives every fixture the card the design table names", () => {
    const expected: Record<string, CardKey> = {
      "apk-level": "completed",
      "elf-jq": "limited",
      "synth-limited": "limited",
      "apk-cicada-timeout": "timeout",
      "zip-cicada-failed": "stopped_partial",
      "zip-no-program": "no_program",
      "gzip-source-only": "source_code",
      "elf-pricing-unconfirmed": "pricing",
      "synth-queued": "queued",
      "synth-queued-next": "queued",
      "synth-running": "reading",
      "synth-running-empty": "starting",
      "synth-budget-run": "budget_run",
      "synth-budget-daily": "budget_daily",
      "synth-budget-exhausted": "budget_platform",
      "synth-step-limit": "step_limit",
      "synth-token-limit": "token_limit",
      "synth-failed-internal": "stopped_empty",
      "synth-oom": "out_of_memory",
      "synth-oom-empty": "out_of_memory",
      "synth-key-rejected": "key_rejected",
      "synth-key-no-credit": "key_no_credit",
      "synth-platform-key-rejected": "key_rejected",
      "synth-model-down": "model_down",
      "synth-failed-restarted": "stopped_empty",
      "synth-failed-stopped": "stopped_partial",
      "synth-failed-spend": "pricing",
      "synth-failed-key": "key_gone",
      "synth-failed-expired": "file_gone",
      "synth-failed-too-large": "too_large",
      "synth-failed-unsafe": "unsafe",
      "synth-failed-inner-kind": "unsupported",
      "synth-failed-kind": "unsupported",
      "synth-failed-unknown": "failed_empty",
      "synth-taken-down": "taken_down",
      "synth-public": "completed",
    };
    for (const [name, key] of Object.entries(expected)) {
      const found = jobs.find((item) => item.name === name);
      expect(found, name).toBeDefined();
      if (found) expect(cardOf(found.job).key, name).toBe(key);
    }
  });

  it("has a card with a sentence and a next step for every fixture, and never shows the server's English", () => {
    for (const { name, job } of jobs) {
      const card = cardOf(job);
      expect(card.title.length, name).toBeGreaterThan(4);
      expect(card.body.length, name).toBeGreaterThan(4);
      expect(card.title + card.body, name).not.toMatch(/[a-z]{4,} [a-z]{3,} [a-z]{3,}/);
      if (job.error) expect(card.title + card.body, name).not.toContain(job.error);
      if (card.key !== "wrapping") expect(card.actions.length, name).toBeGreaterThan(0);
    }
  });

  it("uses the early tone and says the findings are kept whenever an unfinished job has some", () => {
    for (const { name, job } of jobs) {
      const card = cardOf(job);
      const ended = !["queued", "running", "completed"].includes(job.status);
      if (!ended || job.taken_down) continue;
      if (job.findings.length > 0) {
        expect(card.tone, name).toBe("early");
        expect(card.title, name).toContain("保留");
        expect(card.actions, name).toContain("report");
      } else {
        expect(card.tone, name).toBe("none");
        expect(card.actions, name).not.toContain("report");
      }
    }
  });

  it("tells the running states apart from the activity", () => {
    const base = { status: "running" as const, findings: 3 };
    expect(stateCard({ status: "running", findings: 0 }).key).toBe("starting");
    expect(stateCard({ status: "running", findings: 0, activity: { tool: "open_binary", in_flight: true, calls: 0 } }).key).toBe("indexing");
    expect(stateCard({ ...base, activity: { tool: "procedure_pseudo_code", symbol: "0x14001dbc0", in_flight: true, calls: 6 }, quietSeconds: 10 })).toMatchObject({ key: "reading", title: "正在执行：反编译 · 0x14001dbc0。" });
    expect(stateCard({ ...base, activity: { tool: "procedure_pseudo_code", in_flight: true, calls: 6 }, quietSeconds: 50 }).key).toBe("indexing");
    expect(stateCard({ ...base, activity: { tool: "search_strings", in_flight: false, calls: 6 }, quietSeconds: 120 }).key).toBe("reading");
    expect(stateCard({ ...base, activity: { tool: "write_overview", in_flight: true, calls: 9 } }).key).toBe("wrapping");
    expect(stateCard({ ...base, activity: { tool: "emit_finding", in_flight: false, calls: 2 } }).title).toBe("正在分析该应用。");
  });

  it("words the queue by position and the completed card by counts", () => {
    expect(stateCard({ status: "queued", findings: 0, queuePosition: 3, waitSeconds: 240 }).title).toBe("当前排第 3 位，预计约 4 分钟后开始。");
    expect(stateCard({ status: "queued", findings: 0, queuePosition: 1 }).title).toBe("即将开始。");
    expect(stateCard({ status: "completed", findings: 19, origins: 7 }).title).toBe("分析完成：19 条发现，7 处出处。");
    expect(stateCard({ status: "completed", findings: 15, limitations: [{ kind: "packed", detail: "" }, { kind: "packed", detail: "" }, { kind: "incomplete", detail: "" }] }).title).toBe("分析完成，但该应用已加壳、仅覆盖部分代码，结果有限。");
    expect(stateCard({ status: "failed", findings: 0, error: "the main program in the archive is an elf file, which cannot be analyzed yet" }).key).toBe("unsupported");
    expect(stateCard({ status: "failed", findings: 4, error: "brand new failure" })).toMatchObject({ key: "failed_partial", tone: "early" });
  });

  it("does not claim more than it knows", () => {
    const stopped = stateCard({ status: "failed", findings: 0, error: "the analysis sandbox failed" });
    expect(stopped.title).toBe("分析中途中断，未产生发现。");
    expect(stopped.body).toContain("可能");
    expect(stopped.body).toContain("密钥");
    expect(stopped.body).not.toContain("不是你的文件");
    expect(stopped.label).toBe("无结果");
    const capped = stateCard({ status: "budget_exceeded", findings: 14, error: "run budget exceeded" });
    expect(capped.title).toBe("已达单次费用上限，已保留 14 条已有发现。");
    for (const status of ["step_limit", "token_limit", "timeout"] as const) {
      const empty = stateCard({ status, findings: 0, error: "x" });
      expect(empty.body, status).not.toContain("报告");
      expect(empty.label, status).toBe("无结果");
      expect(empty.actions, status).toEqual(["retry"]);
    }
  });

  it("says who can see a finished map according to who is looking", () => {
    expect(stateCard({ status: "completed", findings: 3, mine: true, visibility: "private" }).body).toContain("仅自己可见");
    expect(stateCard({ status: "completed", findings: 3, mine: true, visibility: "public" }).body).toContain("已设为公开");
    expect(stateCard({ status: "completed", findings: 3, mine: false, visibility: "public" }).body).toBe("此为公开地图，由上传者主动公开。");
  });

  it("stays general in a list, where position, activity and reasons are not known", () => {
    expect(stateCard({ status: "queued", findings: 0, live: false }).title).toBe("排队中，轮到后将自动开始。");
    expect(stateCard({ status: "running", findings: 0, live: false }).title).toBe("正在分析，打开可查看实时进度。");
    expect(stateCard({ status: "completed", findings: 9, limited: true })).toMatchObject({ key: "limited", tone: "early", title: "分析完成，但结果有限。" });
  });

  it("puts the takedown above everything else", () => {
    expect(stateCard({ status: "failed", findings: 0, error: "the analysis sandbox failed", takenDown: true }).key).toBe("taken_down");
    expect(stateCard({ status: "completed", findings: 19, takenDown: true }).actions).toEqual(["takedown"]);
    for (const error of ["today's platform budget is used up; try again tomorrow", "the platform budget is exhausted", "the supplied model key is no longer available"]) {
      expect(stateCard({ status: error.includes("key") ? "failed" : "budget_exceeded", findings: 0, error }).actions, error).toEqual(["retry_key", "upload"]);
    }
  });
});
