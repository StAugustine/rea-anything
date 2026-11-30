import { createHash } from "node:crypto";
import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

type Json = Record<string, unknown>;
type Read = (name: string) => Json;

const jobsDirectory = fileURLToPath(new URL("./jobs/", import.meta.url));
const base = "apk-level";
const pool = ["apk-level", "apk-level-m4", "apk-cicada-timeout", "ipa-ish", "macho-jq"];
const stepSeconds = 6;
const limitationKinds = ["packed", "obfuscated", "encrypted", "incomplete"];

function identifier(name: string): string {
  return createHash("sha256").update(name).digest("hex").slice(0, 32);
}

function findingsOf(job: Json): Json[] {
  return job["findings"] as Json[];
}

function pooledFindings(read: Read): Json[] {
  const seen = new Set<string>();
  const merged: Json[] = [];
  for (const name of pool) {
    for (const finding of findingsOf(read(name))) {
      const label = String(finding["label"]);
      if (!seen.has(label)) {
        seen.add(label);
        merged.push(finding);
      }
    }
  }
  return merged;
}

function renumbered(findings: Json[], startedAt: string): Json[] {
  const start = Date.parse(startedAt);
  return findings.map((finding, index) => ({
    ...finding,
    seq: index + 1,
    time: new Date(start + (index + 1) * stepSeconds * 1000).toISOString(),
  }));
}

function without(job: Json, keys: string[]): Json {
  return Object.fromEntries(Object.entries(job).filter(([key]) => !keys.includes(key)));
}

function sourcesOnly(findings: Json[]): Json[] {
  return findings.map((finding) => ({
    ...finding,
    evidence: (finding["evidence"] as Json[]).map((item) => without(item, ["detail"])),
  }));
}

function sorted(value: unknown): unknown {
  if (Array.isArray(value)) {
    return value.map(sorted);
  }
  if (value !== null && typeof value === "object") {
    const entries = Object.entries(value as Json).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0));
    return Object.fromEntries(entries.map(([key, item]) => [key, sorted(item)]));
  }
  return value;
}

export function synthesize(read: Read): Record<string, Json> {
  const completed = without(read(base), ["app", "endpoints"]);
  const startedAt = String(completed["started_at"]);
  const all = pooledFindings(read);
  const unfinished = without(completed, ["overview", "report"]);
  const unstarted = {
    ...without(unfinished, ["started_at"]),
    findings: [],
    steps: 0,
    spent_usd: 0,
  };

  const withFindings = (count: number): Json => ({
    ...completed,
    findings: renumbered(all.slice(0, count), startedAt),
  });
  const stopped = (status: string, error: string, count: number): Json => ({
    ...unfinished,
    status,
    error,
    findings: renumbered(all.slice(0, count), startedAt),
  });
  const refused = (error: string, changes: Json = {}): Json => ({
    ...unstarted,
    status: "failed",
    error,
    ...changes,
  });
  const expected = { low: 90, high: 180, measured: false };
  const waiting = (position: number, seconds: number, ahead: Json[]): Json => ({
    ...without(unstarted, ["finished_at"]),
    status: "queued",
    queue_position: position,
    wait_seconds: seconds,
    expected,
    ahead,
  });
  const running = (count: number): Json => ({
    ...without(unfinished, ["finished_at"]),
    status: "running",
    expected,
    findings: renumbered(all.slice(0, count), startedAt),
    steps: count === 0 ? 1 : count,
    spent_usd: count === 0 ? 0.0004 : 0.0061,
  });
  const upload = completed["upload"] as Json;
  const overview = completed["overview"] as Json;

  const app = read(base)["app"] as Json;
  const appKey = (signer: string): string => `android:${String(app["identifier"])}:${signer}`;
  const appId = (key: string): string => createHash("sha256").update(key).digest("hex").slice(0, 32);
  const otherSigner = "b2".repeat(32);
  const daysBefore = (iso: unknown, days: number): string => new Date(Date.parse(String(iso)) - days * 86_400_000).toISOString();

  const variants: Record<string, Json> = {
    "synth-app-older": {
      ...withFindings(12),
      app: { ...app, version: "3.4", build: "34" },
      created_at: daysBefore(completed["created_at"], 30),
      started_at: daysBefore(completed["started_at"], 30),
      finished_at: daysBefore(completed["finished_at"], 30),
    },
    "synth-app-other-key": {
      ...withFindings(8),
      app: { ...app, version: "9.9", build: "99", signer: otherSigner, id: appId(appKey(otherSigner)) },
      finished_at: daysBefore(completed["finished_at"], 3),
    },
    "synth-app-unverified": {
      ...withFindings(6),
      app: { ...without(app, ["signer"]), version: "3.5-mod", build: "35", verified: false, id: appId(`unverified:${identifier("synth-app-unverified")}`) },
      finished_at: daysBefore(completed["finished_at"], 1),
    },
    "synth-findings-5": withFindings(5),
    "synth-findings-20": withFindings(20),
    "synth-findings-40": withFindings(40),
    "synth-findings-60": withFindings(60),
    "synth-queued": {
      ...waiting(3, 540, [
        { kind: "elf", low: 30, high: 30, running: true, overdue: true },
        { kind: "apk", low: 90, high: 180, running: false, overdue: false },
        { kind: "ipa", low: 180, high: 600, running: false, overdue: false },
      ]),
      own_key_wait_seconds: 0,
    },
    "synth-queued-next": waiting(1, 60, [{ kind: "apk", low: 30, high: 90, running: true, overdue: false }]),
    "synth-running": running(6),
    "synth-running-empty": running(0),
    "synth-indexing": { ...running(2), expected: { low: 180, high: 600, measured: true } },
    "synth-budget-run": stopped("budget_exceeded", "run budget exceeded", 14),
    "synth-budget-daily": {
      ...unstarted,
      status: "budget_exceeded",
      error: "today's platform budget is used up; try again tomorrow",
    },
    "synth-step-limit": { ...stopped("step_limit", "reached 40 steps", 22), steps: 40 },
    "synth-token-limit": stopped("token_limit", "reached 2000000 tokens", 18),
    "synth-failed-internal": refused("the analysis stopped because of an internal error"),
    "synth-oom": stopped("failed", "the analysis ran out of memory", 7),
    "synth-oom-empty": refused("the analysis ran out of memory"),
    "synth-key-rejected": refused("the model key was rejected", { key_source: "user" }),
    "synth-key-no-credit": refused("the model key has no credit left", { key_source: "user" }),
    "synth-platform-key-rejected": refused("the model key was rejected"),
    "synth-model-down": stopped("failed", "the model service could not be reached", 4),
    "synth-failed-restarted": refused("worker restarted while the job was running"),
    "synth-failed-stopped": stopped("failed", "the worker was stopped during the analysis", 9),
    "synth-failed-spend": refused("spend tracking is unavailable, so the analysis was not started"),
    "synth-failed-kind": refused("this file type cannot be analyzed yet"),
    "synth-failed-unknown": refused("a failure this page has never heard of"),
    "synth-budget-exhausted": { ...unstarted, status: "budget_exceeded", error: "the platform budget is exhausted" },
    "synth-failed-key": refused("the supplied model key is no longer available", { key_source: "user" }),
    "synth-failed-expired": refused("the uploaded file is no longer available"),
    "synth-failed-too-large": refused("the archive unpacks to more than the allowed size", {
      upload: { ...upload, kind: "zip", filename: "bundle.zip" },
    }),
    "synth-failed-unsafe": refused("the archive could not be unpacked safely", {
      upload: { ...upload, kind: "zip", filename: "bundle.zip" },
    }),
    "synth-failed-inner-kind": refused("the main program in the archive is a dmg file, which cannot be analyzed yet", {
      upload: { ...upload, kind: "zip", filename: "bundle.zip" },
    }),
    "synth-taken-down": { ...completed, taken_down: true },
    "synth-public": {
      ...without(completed, ["key_source"]),
      mine: false,
      visibility: "public",
      upload: without(upload, ["filename", "expires_at"]),
    },
    "synth-public-sources": {
      ...without(completed, ["key_source"]),
      mine: false,
      visibility: "public",
      public_evidence: "sources",
      upload: without(upload, ["filename", "expires_at"]),
      findings: sourcesOnly(findingsOf(completed)),
    },
    "synth-limited": {
      ...completed,
      overview: {
        ...overview,
        limitations: limitationKinds.map((kind) => ({ kind, detail: `合成夹具：这里是「${kind}」这一种结果受限的说明文字。` })),
      },
    },
  };

  return Object.fromEntries(
    Object.entries(variants).map(([name, job]) => [name, sorted({ ...job, id: identifier(name) }) as Json]),
  );
}

export function serialize(job: Json): string {
  return JSON.stringify(job, null, 2) + "\n";
}

function readReal(name: string): Json {
  return JSON.parse(readFileSync(jobsDirectory + name + ".json", "utf8")) as Json;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  for (const [name, job] of Object.entries(synthesize(readReal))) {
    writeFileSync(jobsDirectory + name + ".json", serialize(job));
    process.stdout.write(`wrote fixtures/jobs/${name}.json\n`);
  }
}
