import type { AddressInfo } from "node:net";
import type { Server } from "node:http";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { createFixtureServer, liveJobId } from "../../fixtures/serve";
import { parseFormats } from "./formats";
import { applyLive, initialLive, parseEvent } from "./live";
import type { Job, Listing } from "./types";

const owner = { Authorization: `Bearer ${"ab".repeat(32)}` };

async function listen(server: Server): Promise<string> {
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  return `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
}

interface Frame {
  event: string;
  data: string;
}

async function readStream(url: string, headers: Record<string, string>): Promise<Frame[]> {
  const response = await fetch(url, { headers });
  expect(response.headers.get("content-type")).toBe("text/event-stream");
  const text = await response.text();
  return text
    .split("\n\n")
    .filter((block) => block.includes("event: "))
    .map((block) => ({
      event: /^event: (.+)$/m.exec(block)?.[1] ?? "",
      data: /^data: (.+)$/m.exec(block)?.[1] ?? "",
    }));
}

describe("fixture api", () => {
  const server = createFixtureServer({ stepMs: 10 });
  const empty = createFixtureServer({ empty: true });
  let base = "";
  let emptyBase = "";

  beforeAll(async () => {
    base = await listen(server);
    emptyBase = await listen(empty);
  });

  afterAll(() => {
    server.close();
    empty.close();
  });

  it("serves a job to its owner by fixture name and by id", async () => {
    const byName = (await (await fetch(`${base}/api/jobs/apk-level`, { headers: owner })).json()) as Job;
    const byId = (await (await fetch(`${base}/api/jobs/${byName.id}`, { headers: owner })).json()) as Job;
    expect(byName.mine).toBe(true);
    expect(byName.upload.filename).toBe("org.woheller69.level_35.apk");
    expect(byId).toEqual(byName);
  });

  it("gives strangers the public view of finished jobs and hides the rest", async () => {
    const finished = await fetch(`${base}/api/jobs/apk-level`);
    const view = (await finished.json()) as Job;
    expect(finished.headers.get("cache-control")).toBe("private, no-store");
    expect(view.mine).toBe(false);
    expect(view.upload.filename).toBeUndefined();
    expect(view.key_source).toBeUndefined();
    for (const hidden of ["synth-queued", "apk-cicada-timeout", "synth-taken-down", "no-such-job"]) {
      const response = await fetch(`${base}/api/jobs/${hidden}`);
      expect(response.status).toBe(404);
      expect(await response.json()).toEqual({ error: "job not found" });
    }
  });

  it("lists public jobs newest first and filters them", async () => {
    const all = ((await (await fetch(`${base}/api/public?limit=60`)).json()) as { jobs: Listing[] }).jobs;
    expect(all.length).toBeGreaterThanOrEqual(10);
    expect(all.every((entry) => entry.status === "completed" && entry.taken_down !== true)).toBe(true);
    const finished = all.map((entry) => entry.finished_at ?? "");
    expect(finished).toEqual([...finished].sort().reverse());
    const few = ((await (await fetch(`${base}/api/public?limit=3`)).json()) as { jobs: Listing[] }).jobs;
    expect(few).toHaveLength(3);
    const ipa = ((await (await fetch(`${base}/api/public?kind=ipa`)).json()) as { jobs: Listing[] }).jobs;
    expect(ipa.length).toBeGreaterThan(0);
    expect(new Set(ipa.map((entry) => entry.kind))).toEqual(new Set(["ipa"]));
    const named = ((await (await fetch(`${base}/api/public?q=jq`)).json()) as { jobs: Listing[] }).jobs;
    expect(named.length).toBeGreaterThan(0);
    expect(named.every((entry) => (entry.app_name ?? "").toLowerCase().includes("jq"))).toBe(true);
  });

  it("lists the owner's jobs only when a token is presented", async () => {
    const anonymous = (await (await fetch(`${base}/api/mine`)).json()) as { jobs: Listing[] };
    expect(anonymous.jobs).toEqual([]);
    const mine = ((await (await fetch(`${base}/api/mine?limit=60`, { headers: owner })).json()) as { jobs: Listing[] }).jobs;
    const statuses = new Set(mine.map((entry) => entry.status));
    expect(statuses).toEqual(new Set(["queued", "running", "completed", "failed", "budget_exceeded", "step_limit", "token_limit", "timeout"]));
  });

  it("replays the intake and format catalog captured from the real api", async () => {
    const intake = (await (await fetch(`${base}/api/queue`)).json()) as { queued: number; accepted: string[]; links: boolean };
    expect(intake.queued).toBe(3);
    expect(intake.accepted).toContain("ipa");
    expect(intake.links).toBe(true);
    const parsed = parseFormats(await (await fetch(`${base}/api/formats`)).json());
    expect(parsed.formats.length).toBeGreaterThan(20);
    expect(parsed.maxUploadBytes).toBe(524288000);
  });

  it("serves empty lists in empty mode", async () => {
    expect(await (await fetch(`${emptyBase}/api/public`)).json()).toEqual({ jobs: [] });
    expect(await (await fetch(`${emptyBase}/api/mine`, { headers: owner })).json()).toEqual({ jobs: [] });
    expect(((await (await fetch(`${emptyBase}/api/queue`)).json()) as { queued: number }).queued).toBe(0);
  });

  it("switches to empty lists and back on request", async () => {
    await fetch(`${base}/fixture/empty?on=1`, { method: "POST" });
    expect(await (await fetch(`${base}/api/public`)).json()).toEqual({ jobs: [] });
    await fetch(`${base}/fixture/empty?on=0`, { method: "POST" });
    expect(((await (await fetch(`${base}/api/public`)).json()) as { jobs: Listing[] }).jobs.length).toBeGreaterThan(0);
  });

  it("refuses every write", async () => {
    for (const [method, path] of [["POST", "/api/uploads"], ["DELETE", "/api/jobs/apk-level"], ["POST", "/api/jobs/apk-level/visibility"]] as const) {
      const response = await fetch(base + path, { method, headers: owner });
      expect(response.status).toBe(405);
    }
  });

  it("streams a finished job as status, findings and done", async () => {
    const frames = await readStream(`${base}/api/jobs/macho-jq/events`, owner);
    expect(frames.map((frame) => frame.event)).toEqual(["status", ...Array.from({ length: 13 }, () => "finding"), "done"]);
    const resumed = await readStream(`${base}/api/jobs/macho-jq/events`, { ...owner, "Last-Event-ID": "10" });
    expect(resumed.filter((frame) => frame.event === "finding")).toHaveLength(3);
  });

  it("plays the live job from the queue through growth to completion", async () => {
    await fetch(`${base}/fixture/reset`, { method: "POST" });
    const before = (await (await fetch(`${base}/api/jobs/live`, { headers: owner })).json()) as Job;
    expect(before.id).toBe(liveJobId());
    expect(before.status).toBe("queued");
    expect(before.queue_position).toBe(3);

    const frames = await readStream(`${base}/api/jobs/live/events`, owner);
    let state = initialLive(before);
    const statuses: string[] = [];
    for (const frame of frames) {
      if (frame.event === "status" || frame.event === "finding") {
        const event = parseEvent(frame.event, frame.data);
        expect(event).toBeDefined();
        if (event) state = applyLive(state, event);
      }
      if (frame.event === "status") statuses.push((JSON.parse(frame.data) as { status: string }).status);
    }
    expect(statuses[0]).toBe("queued");
    expect(statuses).toContain("running");
    expect(statuses.at(-1)).toBe("completed");
    expect(frames.at(-1)?.event).toBe("done");
    expect(state.findings.map((finding) => finding.seq)).toEqual(Array.from({ length: 19 }, (_, index) => index + 1));

    const after = (await (await fetch(`${base}/api/jobs/live`, { headers: owner })).json()) as Job;
    expect(after.status).toBe("completed");
    expect(after.overview?.app_name).toBeTruthy();
  });
});
