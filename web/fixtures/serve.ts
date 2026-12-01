import { createHash } from "node:crypto";
import { readdirSync, readFileSync } from "node:fs";
import { createServer, type IncomingMessage, type Server, type ServerResponse } from "node:http";
import { fileURLToPath } from "node:url";

type Json = Record<string, unknown>;

export interface FixtureOptions {
  stepMs?: number;
  empty?: boolean;
}

const root = fileURLToPath(new URL("./", import.meta.url));
const liveName = "live";
const liveSource = "apk-level";
const liveQueue = [3, 2, 1];
const liveWaitSeconds = 80;
const defaultStepMs = 400;
const defaultListLimit = 24;
const maxListLimit = 60;
const tokenPattern = /^[0-9a-f]{64}$/;
const privateHeaders = { "Cache-Control": "private, no-store", "Content-Type": "application/json" };

function readJson(path: string): Json {
  return JSON.parse(readFileSync(root + path, "utf8")) as Json;
}

function without(job: Json, keys: string[]): Json {
  return Object.fromEntries(Object.entries(job).filter(([key]) => !keys.includes(key)));
}

function findingsOf(job: Json): Json[] {
  return job["findings"] as Json[];
}

function loadJobs(): Map<string, Json> {
  const jobs = new Map<string, Json>();
  for (const file of readdirSync(root + "jobs").sort()) {
    if (file.endsWith(".json")) {
      jobs.set(file.slice(0, -".json".length), readJson("jobs/" + file));
    }
  }
  return jobs;
}

function presentedToken(request: IncomingMessage): string {
  const header = request.headers.authorization ?? "";
  if (header.startsWith("Bearer ")) {
    return header.slice("Bearer ".length);
  }
  const cookie = (request.headers.cookie ?? "").split(";").map((part) => part.trim()).find((part) => part.startsWith("rea_owner="));
  return cookie ? cookie.slice("rea_owner=".length) : "";
}

function isOwner(request: IncomingMessage): boolean {
  return tokenPattern.test(presentedToken(request));
}

function published(job: Json): boolean {
  return job["status"] === "completed" && job["taken_down"] !== true;
}

function publicView(job: Json): Json {
  return {
    ...without(job, ["key_source"]),
    mine: false,
    upload: without(job["upload"] as Json, ["filename", "expires_at"]),
  };
}

function originKeys(job: Json): Set<string> {
  const keys = new Set<string>();
  for (const finding of findingsOf(job)) {
    for (const evidence of (finding["evidence"] ?? []) as Json[]) {
      const origin = evidence["origin"] as Json | undefined;
      if (origin !== undefined && typeof origin["key"] === "string") keys.add(`${String(origin["kind"])}:${origin["key"]}`);
    }
  }
  return keys;
}

const hasChecks: Record<string, (job: Json) => boolean> = {
  network: (job) => findingsOf(job).some((finding) => finding["category"] === "network"),
  third_party: (job) => findingsOf(job).some((finding) => finding["category"] === "third_party"),
  permission: (job) => findingsOf(job).some((finding) => finding["category"] === "permission"),
  notable: (job) => findingsOf(job).some((finding) => finding["category"] === "risk" || finding["category"] === "packer"),
  inferred: (job) => findingsOf(job).some((finding) => finding["confidence"] !== "observed"),
  observed: (job) => findingsOf(job).length > 0 && findingsOf(job).every((finding) => finding["confidence"] === "observed"),
};

function listing(job: Json, mine = false): Json {
  const overview = (job["overview"] ?? {}) as Json;
  const upload = job["upload"] as Json;
  const entry: Json = {
    id: job["id"],
    status: job["status"],
    kind: upload["kind"],
    size: upload["size"],
    categories: findingsOf(job).map((finding) => finding["category"]),
    created_at: job["created_at"],
    origins: originKeys(job).size,
    inferred: findingsOf(job).filter((finding) => finding["confidence"] !== "observed").length,
  };
  const app = job["app"] as Json | undefined;
  if (app !== undefined) {
    entry["app_id"] = app["id"];
    if (typeof app["version"] === "string") entry["version"] = app["version"];
  }
  if (typeof overview["app_name"] === "string") entry["app_name"] = overview["app_name"];
  if (typeof overview["headline"] === "string") entry["headline"] = overview["headline"];
  if (typeof job["finished_at"] === "string") entry["finished_at"] = job["finished_at"];
  if (mine) {
    if (typeof job["error"] === "string") entry["error"] = job["error"];
    if (job["taken_down"] === true) entry["taken_down"] = true;
    if (Array.isArray(overview["limitations"]) && overview["limitations"].length > 0) entry["limited"] = true;
  }
  return entry;
}

function statusOf(job: Json): Json {
  const status: Json = {
    status: job["status"],
    queue_position: job["queue_position"],
    wait_seconds: job["wait_seconds"] ?? 0,
    expected: job["expected"] ?? { low: 0, high: 0, measured: false },
    ahead: job["ahead"] ?? [],
    steps: job["steps"],
    spent_usd: job["spent_usd"],
  };
  if (typeof job["error"] === "string") status["error"] = job["error"];
  return status;
}

function isTerminal(job: Json): boolean {
  return job["status"] !== "queued" && job["status"] !== "running";
}

interface Script {
  activity?: Json;
  prep?: (sinceMs: number, bytes: number) => Json;
  startedSecondsAgo?: number;
  createdSecondsAgo?: number;
}

const scripted: Record<string, Script> = {
  "synth-queued": { createdSecondsAgo: 200 },
  "synth-queued-next": { createdSecondsAgo: 500 },
  "synth-running-empty": { startedSecondsAgo: 8, prep: transferTimeline },
  "synth-running": { activity: { tool: "procedure_pseudo_code", symbol: "getRequiredSensors", in_flight: true, calls: 7 }, startedSecondsAgo: 70 },
  "synth-indexing": { activity: { tool: "open_binary", in_flight: true, calls: 0 }, startedSecondsAgo: 250 },
};

const transferMs = 24_000;
const verifyMs = 3_000;

function transferTimeline(sinceMs: number, sampleBytes: number): Json {
  if (sinceMs < transferMs) {
    const share = Math.min(1, 0.18 + (0.82 * sinceMs) / transferMs);
    return { phase: "transfer", done: Math.floor(sampleBytes * share), total: sampleBytes };
  }
  if (sinceMs < transferMs + verifyMs) return { phase: "transfer", done: sampleBytes, total: sampleBytes };
  return { phase: "sandbox", done: sampleBytes, total: sampleBytes };
}

function liveActivity(job: Json): Json | undefined {
  if (job["status"] !== "running") return undefined;
  const steps = Number(job["steps"]);
  return steps === 0 ? { tool: "open_binary", in_flight: true, calls: 0 } : { tool: "procedure_pseudo_code", in_flight: true, calls: steps };
}

const liveWaitedMs = 42_000;
const liveExpected = { low: 90, high: 180, measured: false };

function liveFrames(source: Json, id: string): Json[] {
  const total = findingsOf(source);
  const waiting = without(source, ["overview", "report", "started_at", "finished_at"]);
  const queued = liveQueue.map((position) => ({
    ...waiting,
    id,
    status: "queued",
    queue_position: position,
    wait_seconds: position * liveWaitSeconds,
    expected: liveExpected,
    ahead: Array.from({ length: position }, (_, index) => ({ kind: index === 0 ? "elf" : "apk", low: index === 0 ? 60 : 90, high: 180, running: index === 0, overdue: false })),
    steps: 0,
    spent_usd: 0,
    findings: [],
  }));
  const started = { ...without(source, ["overview", "report", "finished_at"]), id, status: "running", expected: liveExpected };
  const steps = Number(source["steps"]);
  const spent = Number(source["spent_usd"]);
  const growing = Array.from({ length: total.length + 1 }, (_, count) => ({
    ...started,
    steps: Math.round((steps * count) / total.length),
    spent_usd: Number(((spent * count) / total.length).toFixed(6)),
    findings: total.slice(0, count),
  }));
  return [...queued, ...growing, { ...source, id }];
}

function send(response: ServerResponse, status: number, body: unknown): void {
  response.writeHead(status, privateHeaders);
  response.end(JSON.stringify(body));
}

function writeEvent(response: ServerResponse, name: string, id: string, payload: unknown): void {
  response.write(`${id === "" ? "" : `id: ${id}\n`}event: ${name}\ndata: ${JSON.stringify(payload)}\n\n`);
}

export function liveJobId(): string {
  return createHash("sha256").update(liveName).digest("hex").slice(0, 32);
}

export function createFixtureServer(options: FixtureOptions = {}): Server {
  const stepMs = options.stepMs ?? defaultStepMs;
  const jobs = loadJobs();
  const byId = new Map<string, Json>();
  for (const [name, job] of jobs) {
    byId.set(name, job);
    byId.set(String(job["id"]), job);
  }
  const formats = readJson("api/formats.json");
  const intake = readJson("api/queue.json");
  const liveId = liveJobId();
  const frames = liveFrames(jobs.get(liveSource) ?? {}, liveId);
  let liveStartedAt: number | undefined;
  let empty = options.empty === true;

  const liveFrameIndex = (): number => {
    if (liveStartedAt === undefined) return 0;
    return Math.min(frames.length - 1, Math.floor((Date.now() - liveStartedAt) / stepMs));
  };

  const scriptOf = new Map<string, Script>();
  for (const [name, script] of Object.entries(scripted)) {
    scriptOf.set(name, script);
    const job = jobs.get(name);
    if (job !== undefined) scriptOf.set(String(job["id"]), script);
  }

  const liveFrame = (): Json | undefined => {
    const index = liveFrameIndex();
    const frame = frames[index];
    if (frame === undefined || liveStartedAt === undefined) return frame;
    if (frame["status"] === "queued") return { ...frame, created_at: new Date(liveStartedAt - liveWaitedMs).toISOString() };
    if (frame["status"] !== "running") return frame;
    const runningSince = liveStartedAt + liveQueue.length * stepMs;
    const findings = findingsOf(frame);
    return {
      ...frame,
      started_at: new Date(runningSince).toISOString(),
      findings: findings.map((finding, at) => ({ ...finding, time: new Date(runningSince + (at + 1) * stepMs).toISOString() })),
    };
  };

  const lookup = (key: string): Json | undefined => {
    if (key === liveName || key === liveId) return liveFrame();
    const job = byId.get(key);
    const script = scriptOf.get(key);
    if (job === undefined || script === undefined) return job;
    const second = Math.floor(Date.now() / 1000) * 1000;
    if (script.createdSecondsAgo !== undefined) return { ...job, created_at: new Date(second - script.createdSecondsAgo * 1000).toISOString() };
    const ago = script.startedSecondsAgo ?? 0;
    const startedAt = second - ago * 1000;
    const findings = findingsOf(job);
    const spacing = (ago * 1000) / (findings.length + 1);
    return {
      ...job,
      started_at: new Date(startedAt).toISOString(),
      findings: findings.map((finding, index) => ({ ...finding, time: new Date(startedAt + Math.round((index + 1) * spacing)).toISOString() })),
    };
  };

  const visible = (request: IncomingMessage, key: string): Json | undefined => {
    const job = lookup(key);
    if (job === undefined) return undefined;
    if (isOwner(request)) return job;
    return published(job) ? publicView(job) : undefined;
  };

  const listed = (request: IncomingMessage, url: URL, entries: Json[]): Json => {
    const requested = Number.parseInt(url.searchParams.get("limit") ?? "", 10);
    const limit = Number.isFinite(requested) && requested > 0 ? Math.min(requested, maxListLimit) : defaultListLimit;
    return { jobs: empty ? [] : entries.slice(0, limit) };
  };

  const matching = (url: URL, withKinds: boolean, withHas: boolean): Json[] => {
    const query = (url.searchParams.get("q") ?? "").trim().toLowerCase();
    const origin = (url.searchParams.get("origin") ?? "").trim().toLowerCase();
    const kinds = (url.searchParams.get("kind") ?? "").split(",").filter((kind) => kind !== "");
    const has = (url.searchParams.get("has") ?? "").split(",").filter((name) => name !== "");
    const seen = new Set<unknown>();
    return [...jobs.values()]
      .filter(published)
      .filter((job) => (seen.has(job["id"]) ? false : seen.add(job["id"]) !== undefined))
      .filter((job) => !withKinds || kinds.length === 0 || kinds.includes(String((job["upload"] as Json)["kind"])))
      .filter((job) => {
        const overview = (job["overview"] ?? {}) as Json;
        return query === "" || `${String(overview["app_name"] ?? "")} ${String((job["upload"] as Json)["kind"])}`.toLowerCase().includes(query);
      })
      .filter((job) => origin === "" || [...originKeys(job)].some((key) => key.toLowerCase().includes(origin)))
      .filter((job) => !withHas || has.every((name) => hasChecks[name]?.(job) === true));
  };

  const publicList = (request: IncomingMessage, url: URL): Json => {
    const entries = matching(url, true, true)
      .map((job) => listing(job))
      .sort((a, b) => String(b["finished_at"]).localeCompare(String(a["finished_at"])));
    return listed(request, url, entries);
  };

  const publicFacets = (url: URL): Json => {
    const kinds: Record<string, number> = {};
    for (const job of matching(url, false, true)) {
      const kind = String((job["upload"] as Json)["kind"]);
      kinds[kind] = (kinds[kind] ?? 0) + 1;
    }
    const base = matching(url, true, false);
    const chosen = (url.searchParams.get("has") ?? "").split(",").filter((name) => name !== "");
    const has = Object.fromEntries(
      Object.entries(hasChecks).map(([name, check]) => [name, base.filter((job) => check(job) && chosen.every((other) => other === name || hasChecks[other]?.(job) === true)).length]),
    );
    return { total: empty ? 0 : matching(url, true, true).length, kinds: empty ? {} : kinds, has: empty ? Object.fromEntries(Object.keys(hasChecks).map((name) => [name, 0])) : has };
  };

  const appGroups = (): Map<string, Json[]> => {
    const groups = new Map<string, Json[]>();
    const seen = new Set<unknown>();
    for (const job of jobs.values()) {
      const app = job["app"] as Json | undefined;
      if (!published(job) || app === undefined || seen.has(job["id"])) continue;
      seen.add(job["id"]);
      const id = String(app["id"]);
      groups.set(id, [...(groups.get(id) ?? []), job]);
    }
    for (const group of groups.values()) group.sort((a, b) => String(b["finished_at"]).localeCompare(String(a["finished_at"])));
    return groups;
  };

  const appSummary = (group: Json[]): Json => {
    const newest = group[0] as Json;
    const app = newest["app"] as Json;
    const summary: Json = { id: app["id"], platform: app["platform"], identifier: app["identifier"], verified: app["verified"] === true, versions: group.length, latest_at: newest["finished_at"] };
    if (typeof app["signer"] === "string") summary["signer"] = app["signer"];
    if (typeof app["team"] === "string") summary["team"] = app["team"];
    return summary;
  };

  const release = (job: Json): Json => {
    const app = job["app"] as Json;
    const entry = listing(job);
    if (typeof app["build"] === "string") entry["build"] = app["build"];
    return entry;
  };

  const appList = (url: URL): Json => {
    const query = (url.searchParams.get("q") ?? "").trim().toLowerCase();
    const platform = url.searchParams.get("platform") ?? "";
    const apps = [...appGroups().values()]
      .filter((group) => platform === "" || (group[0] as Json)["app"] !== undefined && ((group[0] as Json)["app"] as Json)["platform"] === platform)
      .filter((group) => query === "" || String(((group[0] as Json)["app"] as Json)["identifier"]).toLowerCase().includes(query))
      .sort((a, b) => String((b[0] as Json)["finished_at"]).localeCompare(String((a[0] as Json)["finished_at"])))
      .map((group) => ({ ...appSummary(group), latest: release(group[0] as Json) }));
    return { apps: empty ? [] : apps };
  };

  const appDetail = (id: string): Json | undefined => {
    const groups = appGroups();
    const group = groups.get(id);
    if (group === undefined || empty) return undefined;
    const summary = appSummary(group);
    const others = [...groups.values()]
      .map(appSummary)
      .filter((other) => other["id"] !== id && other["platform"] === summary["platform"] && other["identifier"] === summary["identifier"]);
    return { ...summary, releases: group.map(release), others };
  };

  const mineList = (request: IncomingMessage, url: URL): Json => {
    if (!isOwner(request)) return { jobs: [] };
    const entries = [...jobs.values()]
      .filter((job) => job["mine"] === true)
      .map((job) => listing(job, true))
      .sort((a, b) => String(b["created_at"]).localeCompare(String(a["created_at"])));
    return listed(request, url, entries);
  };

  const stream = (request: IncomingMessage, response: ServerResponse, key: string): void => {
    const first = visible(request, key);
    if (first === undefined) {
      send(response, 404, { error: "job not found" });
      return;
    }
    response.writeHead(200, { "Cache-Control": "no-store", "Content-Type": "text/event-stream", Connection: "keep-alive" });
    const resumed = Number.parseInt(String(request.headers["last-event-id"] ?? ""), 10);
    let lastSeq = Number.isFinite(resumed) && resumed > 0 ? resumed : 0;
    let previous = "";
    let doing = "";
    let preparing = "";
    const connectedAt = Date.now();
    const live = key === liveName || key === liveId;
    if (live && liveStartedAt === undefined) liveStartedAt = Date.now();

    const pump = (): boolean => {
      const job = visible(request, key);
      if (job === undefined) return true;
      const status = statusOf(job);
      const encoded = JSON.stringify(status);
      if (encoded !== previous) {
        writeEvent(response, "status", "", status);
        previous = encoded;
      }
      const activity = live ? liveActivity(job) : scriptOf.get(key)?.activity;
      const encodedActivity = activity === undefined ? "" : JSON.stringify(activity);
      if (encodedActivity !== "" && encodedActivity !== doing) {
        writeEvent(response, "activity", "", activity);
        doing = encodedActivity;
      }
      const prep = job["status"] === "running" ? scriptOf.get(key)?.prep?.(Date.now() - connectedAt, Number((job["upload"] as Json)["size"])) : undefined;
      const encodedPrep = prep === undefined ? "" : JSON.stringify(prep);
      if (encodedPrep !== "" && encodedPrep !== preparing) {
        writeEvent(response, "prep", "", prep);
        preparing = encodedPrep;
      }
      for (const finding of findingsOf(job)) {
        const seq = Number(finding["seq"]);
        if (seq > lastSeq) {
          writeEvent(response, "finding", String(seq), finding);
          lastSeq = seq;
        }
      }
      if (isTerminal(job)) {
        writeEvent(response, "done", "", status);
        return true;
      }
      return false;
    };

    if (pump()) {
      response.end();
      return;
    }
    const timer = setInterval(() => {
      if (pump()) {
        clearInterval(timer);
        response.end();
      }
    }, Math.max(20, Math.floor(stepMs / 2)));
    request.on("close", () => clearInterval(timer));
  };

  return createServer((request, response) => {
    const url = new URL(request.url ?? "/", "http://fixtures.invalid");
    const path = url.pathname;
    if (request.method === "POST" && path === "/fixture/reset") {
      liveStartedAt = undefined;
      send(response, 200, { reset: true });
      return;
    }
    if (request.method === "POST" && path === "/fixture/empty") {
      empty = url.searchParams.get("on") === "1";
      send(response, 200, { empty });
      return;
    }
    if (request.method !== "GET") {
      send(response, 405, { error: "the fixture service is read-only" });
      return;
    }
    const job = /^\/api\/jobs\/([A-Za-z0-9-]+)$/.exec(path);
    const events = /^\/api\/jobs\/([A-Za-z0-9-]+)\/events$/.exec(path);
    const app = /^\/api\/apps\/([0-9a-f]{32})$/.exec(path);
    if (path === "/healthz") {
      response.writeHead(200, { "Content-Type": "text/plain" });
      response.end("ok\n");
    } else if (path === "/api/formats") {
      send(response, 200, formats);
    } else if (path === "/api/queue") {
      send(response, 200, { ...intake, queued: empty ? 0 : liveQueue.length });
    } else if (path === "/api/public/facets") {
      send(response, 200, publicFacets(url));
    } else if (path === "/api/apps") {
      send(response, 200, appList(url));
    } else if (app?.[1] !== undefined) {
      const found = appDetail(app[1]);
      send(response, found === undefined ? 404 : 200, found ?? { error: "app not found" });
    } else if (path === "/api/public") {
      send(response, 200, publicList(request, url));
    } else if (path === "/api/mine") {
      send(response, 200, mineList(request, url));
    } else if (events?.[1] !== undefined) {
      stream(request, response, events[1]);
    } else if (job?.[1] !== undefined) {
      const found = visible(request, job[1]);
      send(response, found === undefined ? 404 : 200, found ?? { error: "job not found" });
    } else {
      send(response, 404, { error: "not found" });
    }
  });
}

function flag(name: string): string | undefined {
  const index = process.argv.indexOf(name);
  return index === -1 ? undefined : process.argv[index + 1];
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const port = Number.parseInt(flag("--port") ?? "8080", 10);
  const stepMs = Number.parseInt(flag("--step-ms") ?? String(defaultStepMs), 10);
  const server = createFixtureServer({ stepMs, empty: process.argv.includes("--empty") });
  server.listen(port, "127.0.0.1", () => {
    process.stdout.write(`fixture api listening on http://127.0.0.1:${port}\n`);
  });
}
