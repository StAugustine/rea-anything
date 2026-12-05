import { createHash } from "node:crypto";
import { mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { chromium } from "playwright";
import { assertPage, assertStill } from "./assertions.mjs";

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
const stillGapMs = 1000;
const stillPages = ["home", "maps", "mine", "job--synth-queued", "job--synth-running", "job--synth-running-empty", "job--apk-level", "job--anonymous"];
const liveId = createHash("sha256").update("live").digest("hex").slice(0, 32);

function loadFixtures() {
  return readdirSync(join(fixturesDir, "jobs"))
    .filter((file) => file.endsWith(".json"))
    .sort()
    .map((file) => ({ name: file.slice(0, -".json".length), job: JSON.parse(readFileSync(join(fixturesDir, "jobs", file), "utf8")) }));
}

function planPages(fixtures) {
  const byName = new Map(fixtures.map((fixture) => [fixture.name, fixture.job]));
  const pages = [
    { name: "home", path: "/" },
    { name: "home--empty", path: "/", empty: true },
    { name: "maps", path: "/maps" },
    { name: "maps--by-app", path: "/maps?by=app" },
    { name: "maps--filtered", path: "/maps?has=inferred,permission&platform=android" },
    { name: "maps--by-origin", path: "/maps?origin=AndroidManifest" },
    { name: "maps--nothing", path: "/maps?q=zzzz-nothing-matches" },
    { name: "app--level", path: `/apps/${byName.get("apk-level").app.id}` },
    { name: "app--level-compare", path: `/apps/${byName.get("apk-level").app.id}?v=${byName.get("apk-level").id}&vs=${byName.get("synth-app-older").id}` },
    { name: "app--other-key", path: `/apps/${byName.get("synth-app-other-key").app.id}` },
    { name: "app--unverified", path: `/apps/${byName.get("synth-app-unverified").app.id}` },
    { name: "app--ios", path: `/apps/${byName.get("ipa-ish").app.id}` },
    { name: "app--missing", path: `/apps/${"0".repeat(32)}`, expect: 404 },
    { name: "maps--search", path: "/maps?q=jq" },
    { name: "maps--empty", path: "/maps", empty: true },
    { name: "mine", path: "/mine" },
    { name: "mine--empty", path: "/mine", empty: true },
    { name: "formats", path: "/formats" },
    { name: "terms", path: "/terms" },
    { name: "privacy", path: "/privacy" },
    { name: "compare", path: `/compare?a=${byName.get("apk-level-m4").id}&b=${byName.get("apk-level").id}` },
    { name: "job--anonymous", path: `/jobs/${byName.get("apk-level").id}`, anonymous: true },
    { name: "job--old-report-address", path: `/jobs/${byName.get("apk-level").id}/report`, anonymous: true },
    { name: "missing", path: `/jobs/${"0".repeat(32)}`, expect: 404 },
    { name: "job--finding-selected", path: `/jobs/${byName.get("apk-level").id}`, click: '[data-map-kind="finding"]', wide: true },
    { name: "job--origin-selected", path: `/jobs/${byName.get("ipa-ish").id}`, click: '[data-map-kind="origin"]', wide: true },
    { name: "job--origin-selected-native", path: `/jobs/${byName.get("macho-jq").id}`, click: '[data-map-kind="origin"]', wide: true },
    { name: "job--sheet", path: `/jobs/${byName.get("apk-level").id}`, click: '[data-map-kind="finding"]', narrowOnly: true, sheet: true },
    { name: "job--menu", path: `/jobs/${byName.get("synth-public").id}`, click: 'summary[aria-label="更多"]' },
    { name: "job--menu-anonymous", path: `/jobs/${byName.get("synth-public").id}`, anonymous: true, click: 'summary[aria-label="更多"]' },
    { name: "job--story-tech", path: `/jobs/${byName.get("synth-story").id}?view=tech` },
    { name: "job--story-revealed", path: `/jobs/${byName.get("synth-story").id}`, click: '[data-secret="sealed"] button' },
    { name: "job--story-anonymous", path: `/jobs/${byName.get("synth-public-story").id}`, anonymous: true },
  ];
  for (const { name, job } of fixtures) {
    pages.push({ name: `job--${name}`, path: `/jobs/${job.id}` });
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

function checkSheet() {
  const problems = [];
  const sheet = document.querySelector('aside[aria-label="检查器"]');
  const row = [...document.querySelectorAll('[data-map-kind="finding"][aria-pressed="true"]')].find((node) => node.getBoundingClientRect().height > 0);
  if (!sheet || !row) return ["the sheet or the selected row is missing"];
  const sheetBox = sheet.getBoundingClientRect();
  const rowBox = row.getBoundingClientRect();
  if (getComputedStyle(sheet).position !== "fixed") problems.push("the inspector is not a bottom sheet at this width");
  if (rowBox.top < 0 || rowBox.bottom > sheetBox.top) problems.push(`the selected row (${Math.round(rowBox.top)}–${Math.round(rowBox.bottom)}) is not visible above the sheet (top ${Math.round(sheetBox.top)})`);
  if (!sheet.contains(document.activeElement)) problems.push("focus did not move into the sheet");
  return problems;
}

async function capture(context, viewport, entry, results) {
  const page = await context.newPage();
  const errors = [];
  page.on("pageerror", (error) => errors.push(String(error)));
  const file = join(viewport.name, `${entry.name}.png`);
  try {
    const response = await page.goto(webBase + entry.path, { waitUntil: "load", timeout: 30000 });
    await settle(page);
    if (entry.click) {
      await page.locator(`${entry.click}:visible`).first().click();
      await page.waitForTimeout(settleMs);
    }
    if (entry.sheet) errors.push(...(await page.evaluate(checkSheet)));
    await page.screenshot({ path: join(outDir, file), fullPage: true });
    const status = response ? response.status() : 0;
    const assertions = await assertPage(page);
    if (entry.click) {
      await page.locator(`${entry.click}:visible`).first().focus();
      await page.keyboard.press("Escape");
      if ((await page.locator("details[open]").count()) > 0) errors.push("the opened menu did not close on Escape");
    }
    results.push({ page: entry.name, viewport: viewport.name, path: entry.path, status, file, ok: status === (entry.expect ?? 200) && errors.length === 0, errors, assertions });
  } catch (error) {
    results.push({ page: entry.name, viewport: viewport.name, path: entry.path, status: 0, file, ok: false, errors: [...errors, String(error)], assertions: {} });
  } finally {
    await page.close();
  }
}

const liveExpectations = {
  queued: { title: /^\(第 \d+ 位\) /, stage: false, nodes: false },
  growing: { title: /^\(\d+\) 正在读 · /, stage: true, nodes: true },
  finished: { title: /^✓ 完成 · /, stage: false, nodes: true },
};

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
      const assertions = await assertPage(page);
      const wanted = liveExpectations[moment.name];
      if (wanted) await page.waitForFunction((source) => new RegExp(source).test(document.title), wanted.title.source, { timeout: 2000 }).catch(() => undefined);
      const seen = await page.evaluate(() => ({
        title: document.title,
        stage: document.querySelector('ol[aria-label="阶段"] [aria-current="step"]')?.textContent ?? "",
        nodes: [...document.querySelectorAll('[data-map-kind="finding"]')].filter((node) => node.getBoundingClientRect().height > 0).length,
      }));
      if (wanted && !wanted.title.test(seen.title)) errors.push(`${moment.name}: tab title is "${seen.title}"`);
      if (wanted && wanted.stage !== (seen.stage !== "")) errors.push(`${moment.name}: stage bar shows "${seen.stage}"`);
      if (wanted && wanted.nodes !== (seen.nodes > 0)) errors.push(`${moment.name}: ${seen.nodes} finding nodes on screen`);
      results.push({ page: `live--${moment.name}`, viewport: viewport.name, path: `/jobs/${liveId}`, status, file, ok: status === 200 && errors.length === 0, errors: [...errors], assertions });
    }
  } catch (error) {
    results.push({ page: "live", viewport: viewport.name, path: `/jobs/${liveId}`, status: 0, file: "", ok: false, errors: [...errors, String(error)], assertions: {} });
  } finally {
    await page.close();
  }
}

const only = process.env.SHOTS_ONLY ? new RegExp(process.env.SHOTS_ONLY) : undefined;
const fixtures = loadFixtures();
const pages = planPages(fixtures).filter((entry) => !only || only.test(entry.name));
const results = [];
const browser = await chromium.launch();
try {
  for (const viewport of viewports) {
    mkdirSync(join(outDir, viewport.name), { recursive: true });
    const size = { width: viewport.width, height: viewport.height };
    const owner = await browser.newContext({ viewport: size, locale: "zh-CN", timezoneId: "UTC" });
    await owner.addCookies([{ name: "rea_owner", value: ownerToken, url: webBase }]);
    const anonymous = await browser.newContext({ viewport: size, locale: "zh-CN", timezoneId: "UTC" });
    for (const entry of pages.filter((item) => item.empty !== true && (item.wide !== true || viewport.width >= 1000) && (item.narrowOnly !== true || viewport.width < 1000))) {
      await capture(entry.anonymous === true ? anonymous : owner, viewport, entry, results);
    }
    await post("/fixture/empty?on=1");
    for (const entry of pages.filter((item) => item.empty === true)) {
      await capture(owner, viewport, entry, results);
    }
    await post("/fixture/empty?on=0");
    if (!only || only.test("live")) await captureLive(owner, viewport, results);
    const still = await browser.newContext({ viewport: size, locale: "zh-CN", timezoneId: "UTC", reducedMotion: "reduce" });
    await still.addCookies([{ name: "rea_owner", value: ownerToken, url: webBase }]);
    for (const entry of pages.filter((item) => stillPages.includes(item.name))) {
      const page = await still.newPage();
      try {
        await page.goto(webBase + entry.path, { waitUntil: "load", timeout: 30000 });
        await settle(page);
        const target = results.find((result) => result.page === entry.name && result.viewport === viewport.name);
        if (target) target.assertions.motion = await assertStill(page, stillGapMs, join(outDir, viewport.name, `still--${entry.name}`));
      } finally {
        await page.close();
      }
    }
    await still.close();
    await owner.close();
    await anonymous.close();
  }
} finally {
  await browser.close();
}

const shareCards = ["apk-level", "synth-findings-60", "macho-jq"];
const shareSize = { width: 1200, height: 630 };
const siteImages = [
  { name: "site", path: "/opengraph-image", type: "image/png", size: shareSize },
  { name: "apple-icon", path: "/apple-icon", type: "image/png", size: { width: 180, height: 180 } },
  { name: "icon", path: "/icon.svg", type: "image/svg+xml" },
];

async function captureImage({ name, path, type, size }) {
  const file = join("share", `${name}.${type === "image/png" ? "png" : "svg"}`);
  const errors = [];
  let status = 0;
  try {
    const response = await fetch(webBase + path);
    status = response.status;
    const bytes = Buffer.from(await response.arrayBuffer());
    const kind = response.headers.get("content-type") ?? "";
    if (!kind.startsWith(type)) errors.push(`content type is ${kind}`);
    if (size) {
      const width = bytes.length > 24 ? bytes.readUInt32BE(16) : 0;
      const height = bytes.length > 24 ? bytes.readUInt32BE(20) : 0;
      if (width !== size.width || height !== size.height) errors.push(`image is ${width}x${height}`);
    }
    writeFileSync(join(outDir, file), bytes);
  } catch (error) {
    errors.push(String(error));
  }
  results.push({ page: `share--${name}`, viewport: "card", path, status, file, ok: status === 200 && errors.length === 0, errors, assertions: {} });
}

function shareCardImage(name) {
  const job = fixtures.find((fixture) => fixture.name === name)?.job;
  return { name, path: `/jobs/${job?.id}/opengraph-image`, type: "image/png", size: shareSize };
}

mkdirSync(join(outDir, "share"), { recursive: true });
for (const image of [...shareCards.map(shareCardImage), ...siteImages].filter((item) => !only || only.test(`share--${item.name}`))) {
  await captureImage(image);
}

const assertionNames = ["scroll", "overlap", "keyboard", "contrast", "motion"];
const summary = Object.fromEntries(
  assertionNames.map((name) => {
    const checked = results.filter((result) => result.assertions[name] !== undefined);
    const failing = checked.filter((result) => !result.assertions[name].ok);
    return [name, { checked: checked.length, failed: failing.length, pages: failing.map((result) => `${result.viewport}/${result.page}`) }];
  }),
);
writeFileSync(join(outDir, "report.json"), JSON.stringify({ summary, pages: results }, null, 2) + "\n");

const broken = results.filter((result) => !result.ok);
process.stdout.write(`${results.length} screenshots, ${broken.length} did not render cleanly\n`);
for (const result of broken) {
  process.stdout.write(`FAIL render ${result.viewport}/${result.page}: status ${result.status} ${result.errors.join("; ")}\n`);
}
for (const name of assertionNames) {
  process.stdout.write(`${name}: ${summary[name].checked - summary[name].failed} of ${summary[name].checked} pages pass\n`);
  for (const result of results.filter((item) => item.assertions[name] !== undefined && !item.assertions[name].ok)) {
    process.stdout.write(`FAIL ${name} ${result.viewport}/${result.page}: ${result.assertions[name].detail}\n`);
  }
}
const failedAssertions = assertionNames.reduce((sum, name) => sum + summary[name].failed, 0);
process.exit(broken.length === 0 && failedAssertions === 0 ? 0 : 1);
