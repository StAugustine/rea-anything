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


const certainty: Record<string, number> = { observed: 0, inferred: 1, speculative: 2 };

function cited(job: Json, seqs: number[]): Json {
  const confidences = findingsOf(job)
    .filter((finding) => seqs.includes(Number(finding["seq"])))
    .map((finding) => String(finding["confidence"]));
  const weakest = confidences.reduce((worst, next) => ((certainty[next] ?? -1) > (certainty[worst] ?? -1) ? next : worst), "observed");
  return { findings: seqs, confidence: weakest };
}

function withStory(job: Json): Json {
  const item = (title: string, body: string, seqs: number[], undisclosed = false): Json => ({
    title,
    body,
    ...(undisclosed ? { undisclosed } : {}),
    ...cited(job, seqs),
  });
  const know = (subject: string, data: string, holder: string, seqs: number[]): Json => ({ subject, data, holder, ...cited(job, seqs) });
  return {
    ...job,
    overview: {
      ...(job["overview"] as Json),
      story: {
        headline: "在 iPhone 上跑 Linux 的终端，里面的程序能读到你的定位和剪贴板",
        features: [
          item("在手机上用 Linux 命令", "在 iPhone 上模拟一套 Alpine Linux，可以装软件、跑脚本。", [12, 15]),
          item("在「文件」App 里打开", "它的文件会出现在系统「文件」App 里，可以直接拖进拖出。", [20]),
          item("自定义外观与启动命令", "字体、配色、光标样式和开机命令都能自己改。", [21]),
        ],
        secrets: [
          item("里面的程序能读写你的剪贴板", "在 iSH 里运行的任何 Linux 程序，都能通过 /dev/clipboard 读写你复制的内容。", [19]),
          item("里面的程序能拿到你的位置", "你给 iSH 定位权限之后，模拟系统里的程序读 /dev/location 就能拿到 iPhone 的位置。", [17, 18]),
        ],
        steps: [
          item("先搭好 Linux 环境", "启动时把自己的数据目录当成 Linux 的根目录，再开机。", [15]),
          item("读取你手机的 DNS 设置", "把 iPhone 当前用的 DNS 服务器写进模拟系统，让里面的程序能上网。", [16], true),
          item("接上定位和剪贴板", "把定位和剪贴板变成 Linux 里的两个文件，里面的程序随时能读。", [17, 19], true),
          item("挂到「文件」App", "把模拟系统的文件夹登记给系统「文件」App。", [20]),
          item("记住你的偏好", "字体、配色和启动命令保存在本机设置里。", [21]),
        ],
        knows: [
          know("你的位置", "实时定位", "模拟系统里的程序", [17]),
          know("你的剪贴板", "复制的文字", "模拟系统里的程序", [19]),
          know("你的网络", "DNS 服务器", "模拟系统", [16]),
        ],
      },
    },
  };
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
      upload: without(upload, ["filename", "expires_at"]),
    },
    "synth-story": withStory(read("ipa-ish")),
    "synth-public-story": {
      ...without(withStory(read("ipa-ish")), ["key_source"]),
      mine: false,
      upload: without(read("ipa-ish")["upload"] as Json, ["filename", "expires_at"]),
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
