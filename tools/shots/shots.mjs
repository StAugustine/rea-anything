import { createHash } from "node:crypto";
import { mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { chromium } from "playwright";

const [webBase, apiBase, fixturesDir, outDir] = process.argv.slice(2);
if (!webBase || !apiBase || !fixturesDir || !outDir) {
  process.stderr.write("usage: shots.mjs <web-url> <fixture-api-url> <fixtures-dir> <out-dir>\n");
  process.exit(2);
}

const viewports = [
  { name: "1440", width: 1440, height: 900 },
  { name: "390", width: 390, height: 844 },
];
const ownerToken = "ab".repeat(32);
const settleMs = 500;
const liveMoments = [
  { name: "queued", afterMs: 300 },
  { name: "growing", afterMs: 5000 },
  { name: "finished", afterMs: 11000 },
];
const liveId = createHash("sha256").update("live").digest("hex").slice(0, 32);

function loadFixtures() {
  return readdirSync(join(fixturesDir, "jobs"))
    .filter((file) => file.endsWith(".json"))
    .sort()
    .map((file) => ({ name: file.slice(0, -".json".length), job: JSON.parse(readFileSync(join(fixturesDir, "jobs", file), "utf8")) }));
}

function isTerminal(job) {
  return job.status !== "queued" && job.status !== "running";
}

function planPages(fixtures) {
  const byName = new Map(fixtures.map((fixture) => [fixture.name, fixture.job]));
  const pages = [
    { name: "home", path: "/" },
    { name: "home--empty", path: "/", empty: true },
    { name: "maps", path: "/maps" },
    { name: "maps--search", path: "/maps?q=jq" },
    { name: "maps--empty", path: "/maps", empty: true },
    { name: "mine", path: "/mine" },
    { name: "mine--empty", path: "/mine", empty: true },
    { name: "formats", path: "/formats" },
    { name: "terms", path: "/terms" },
    { name: "compare", path: `/compare?a=${byName.get("apk-level-m4").id}&b=${byName.get("apk-level").id}` },
    { name: "report--anonymous", path: `/jobs/${byName.get("apk-level").id}/report`, anonymous: true },
    { name: "missing", path: `/jobs/${"0".repeat(32)}`, expect: 404 },
  ];
  for (const { name, job } of fixtures) {
    pages.push({ name: `job--${name}`, path: `/jobs/${job.id}` });
    if (isTerminal(job)) {
      pages.push({ name: `report--${name}`, path: `/jobs/${job.id}/report` });
    }
  }
  return pages;
}

async function post(path) {
  const response = await fetch(apiBase + path, { method: "POST" });
  if (!response.ok) throw new Error(`${path} answered ${response.status}`);
}

async function settle(page) {
  await page.evaluate(() => document.fonts.ready.then(() => undefined));
  await page.waitForTimeout(settleMs);
}

async function capture(context, viewport, entry, results) {
  const page = await context.newPage();
  const errors = [];
  page.on("pageerror", (error) => errors.push(String(error)));
  const file = join(viewport.name, `${entry.name}.png`);
  try {
    const response = await page.goto(webBase + entry.path, { waitUntil: "load", timeout: 30000 });
    await settle(page);
    await page.screenshot({ path: join(outDir, file), fullPage: true });
    const status = response ? response.status() : 0;
    results.push({ page: entry.name, viewport: viewport.name, path: entry.path, status, file, ok: status === (entry.expect ?? 200) && errors.length === 0, errors });
  } catch (error) {
    results.push({ page: entry.name, viewport: viewport.name, path: entry.path, status: 0, file, ok: false, errors: [...errors, String(error)] });
  } finally {
    await page.close();
  }
}

async function captureLive(context, viewport, results) {
  await post("/fixture/reset");
  const page = await context.newPage();
  const errors = [];
  page.on("pageerror", (error) => errors.push(String(error)));
  try {
    const started = Date.now();
    const response = await page.goto(`${webBase}/jobs/${liveId}`, { waitUntil: "load", timeout: 30000 });
    for (const moment of liveMoments) {
      await page.waitForTimeout(Math.max(0, moment.afterMs - (Date.now() - started)));
      const file = join(viewport.name, `live--${moment.name}.png`);
      await page.screenshot({ path: join(outDir, file), fullPage: true });
      const status = response ? response.status() : 0;
      results.push({ page: `live--${moment.name}`, viewport: viewport.name, path: `/jobs/${liveId}`, status, file, ok: status === 200 && errors.length === 0, errors: [...errors] });
    }
  } catch (error) {
    results.push({ page: "live", viewport: viewport.name, path: `/jobs/${liveId}`, status: 0, file: "", ok: false, errors: [...errors, String(error)] });
  } finally {
    await page.close();
  }
}

const fixtures = loadFixtures();
const pages = planPages(fixtures);
const results = [];
const browser = await chromium.launch();
try {
  for (const viewport of viewports) {
    mkdirSync(join(outDir, viewport.name), { recursive: true });
    const size = { width: viewport.width, height: viewport.height };
    const owner = await browser.newContext({ viewport: size, locale: "zh-CN", timezoneId: "UTC" });
    await owner.addCookies([{ name: "rea_owner", value: ownerToken, url: webBase }]);
    const anonymous = await browser.newContext({ viewport: size, locale: "zh-CN", timezoneId: "UTC" });
    for (const entry of pages.filter((item) => item.empty !== true)) {
      await capture(entry.anonymous === true ? anonymous : owner, viewport, entry, results);
    }
    await post("/fixture/empty?on=1");
    for (const entry of pages.filter((item) => item.empty === true)) {
      await capture(owner, viewport, entry, results);
    }
    await post("/fixture/empty?on=0");
    await captureLive(owner, viewport, results);
    await owner.close();
    await anonymous.close();
  }
} finally {
  await browser.close();
}

writeFileSync(join(outDir, "report.json"), JSON.stringify({ pages: results }, null, 2) + "\n");
const failed = results.filter((result) => !result.ok);
process.stdout.write(`${results.length} screenshots, ${failed.length} failed\n`);
for (const result of failed) {
  process.stdout.write(`FAIL ${result.viewport} ${result.page}: status ${result.status} ${result.errors.join("; ")}\n`);
}
process.exit(failed.length === 0 ? 0 : 1);
