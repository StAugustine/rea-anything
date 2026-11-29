import { writeFileSync } from "node:fs";

const normalContrast = 4.5;
const largeContrast = 3;
const maxTabPresses = 400;
const sampleLimit = 8;

function measureScroll() {
  const root = document.documentElement;
  return { scrollWidth: root.scrollWidth, clientWidth: root.clientWidth };
}

function measureMaps() {
  const rectOf = (element) => {
    const box = element.getBoundingClientRect();
    return { left: box.left, top: box.top, right: box.right, bottom: box.bottom };
  };
  const overlaps = (a, b) => Math.min(a.right, b.right) - Math.max(a.left, b.left) > 1 && Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) > 1;
  return [...document.querySelectorAll("[data-map]")].map((map) => {
    const center = map.querySelector("[data-map-center]");
    const visible = (node) => {
      const box = node.getBoundingClientRect();
      return box.width > 0 && box.height > 0;
    };
    const nodes = [...map.querySelectorAll('[data-map-node="shown"]')].filter(visible).map((node) => ({
      name: (node.getAttribute("aria-label") ?? node.textContent ?? "").trim(),
      rect: rectOf(node),
      button: node.tagName === "BUTTON",
      spills: node.scrollHeight > node.clientHeight + 1 || node.scrollWidth > node.clientWidth + 1,
    }));
    const collisions = [];
    for (let first = 0; first < nodes.length; first += 1) {
      for (let second = first + 1; second < nodes.length; second += 1) {
        if (overlaps(nodes[first].rect, nodes[second].rect)) collisions.push(`${nodes[first].name} × ${nodes[second].name}`);
      }
    }
    const centerRect = center ? rectOf(center) : undefined;
    const interactive = map.getAttribute("data-map") === "interactive";
    return {
      interactive,
      nodes: nodes.length,
      collisions,
      onCenter: centerRect ? nodes.filter((node) => overlaps(node.rect, centerRect)).map((node) => node.name) : [],
      spills: nodes.filter((node) => node.spills).map((node) => node.name),
      unnamed: interactive ? nodes.filter((node) => node.name === "").length : 0,
      notButtons: interactive ? nodes.filter((node) => !node.button).length : 0,
    };
  });
}

function measureContrast({ normal, large }) {
  const parse = (value) => {
    const match = /rgba?\(([^)]+)\)/.exec(value);
    if (!match) return undefined;
    const parts = match[1].split(/[,\s/]+/).filter((part) => part !== "").map(Number);
    return { r: parts[0], g: parts[1], b: parts[2], a: parts.length > 3 ? parts[3] : 1 };
  };
  const over = (top, bottom) => ({
    r: top.r * top.a + bottom.r * (1 - top.a),
    g: top.g * top.a + bottom.g * (1 - top.a),
    b: top.b * top.a + bottom.b * (1 - top.a),
    a: 1,
  });
  const luminance = (color) => {
    const channel = (value) => {
      const unit = value / 255;
      return unit <= 0.03928 ? unit / 12.92 : ((unit + 0.055) / 1.055) ** 2.4;
    };
    return 0.2126 * channel(color.r) + 0.7152 * channel(color.g) + 0.0722 * channel(color.b);
  };
  const ratio = (a, b) => {
    const [light, dark] = [luminance(a), luminance(b)].sort((x, y) => y - x);
    return (light + 0.05) / (dark + 0.05);
  };
  const hex = (color) => "#" + [color.r, color.g, color.b].map((value) => Math.round(value).toString(16).padStart(2, "0")).join("");
  const opacityOf = (element) => {
    let opacity = 1;
    for (let current = element; current; current = current.parentElement) opacity *= Number(getComputedStyle(current).opacity);
    return opacity;
  };
  const backdropOf = (element) => {
    const layers = [];
    let unknown = false;
    for (let current = element; current; current = current.parentElement) {
      const style = getComputedStyle(current);
      if (style.backgroundImage !== "none") unknown = true;
      const color = parse(style.backgroundColor);
      if (color && color.a > 0) {
        const faded = { ...color, a: color.a * opacityOf(current) };
        layers.push(faded);
        if (faded.a === 1) break;
      }
    }
    let result = { r: 255, g: 255, b: 255, a: 1 };
    for (const layer of layers.reverse()) result = over(layer, result);
    return { color: result, unknown };
  };
  const failures = new Map();
  let checked = 0;
  let skipped = 0;
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const text = node.textContent.trim();
    const element = node.parentElement;
    if (text === "" || !element || element.closest('[aria-hidden="true"], [aria-disabled="true"], :disabled, script, style, noscript')) continue;
    const style = getComputedStyle(element);
    const box = element.getBoundingClientRect();
    if (style.visibility === "hidden" || style.display === "none" || box.width === 0 || box.height === 0) continue;
    const opacity = opacityOf(element);
    if (opacity === 0) continue;
    const foreground = parse(style.color);
    const backdrop = backdropOf(element);
    if (!foreground || backdrop.unknown) {
      skipped += 1;
      continue;
    }
    checked += 1;
    const shown = over({ ...foreground, a: foreground.a * opacity }, backdrop.color);
    const size = Number.parseFloat(style.fontSize);
    const isLarge = size >= 24 || (size >= 18.66 && Number(style.fontWeight) >= 700);
    const measured = ratio(shown, backdrop.color);
    if (measured < (isLarge ? large : normal)) {
      const key = `${hex(shown)} on ${hex(backdrop.color)}${isLarge ? " (large)" : ""}`;
      const entry = failures.get(key) ?? { pair: key, ratio: Math.round(measured * 100) / 100, count: 0, sample: text.slice(0, 40) };
      entry.count += 1;
      failures.set(key, entry);
    }
  }
  return { checked, skipped, failures: [...failures.values()] };
}

function focusedNodeName() {
  const active = document.activeElement;
  if (!active || active === document.body) return { kind: "none" };
  if (active.getAttribute("data-map-node") !== "shown") return { kind: "other" };
  return { kind: "node", name: (active.getAttribute("aria-label") ?? active.textContent ?? "").trim() };
}

async function walkTabs(page, expected) {
  const reached = new Set();
  let idle = 0;
  for (let press = 0; press < maxTabPresses && reached.size < expected.size; press += 1) {
    await page.keyboard.press("Tab");
    const focused = await page.evaluate(focusedNodeName);
    if (focused.kind === "node") reached.add(focused.name);
    idle = focused.kind === "none" ? idle + 1 : 0;
    if (idle > 2) break;
  }
  return [...expected].filter((name) => !reached.has(name));
}

function nodeNames() {
  return [...document.querySelectorAll('[data-map="interactive"] [data-map-node="shown"]')].filter((node) => {
    const box = node.getBoundingClientRect();
    return box.width > 0 && box.height > 0;
  }).map((node) => (node.getAttribute("aria-label") ?? node.textContent ?? "").trim());
}

export async function assertPage(page) {
  const scroll = await page.evaluate(measureScroll);
  const maps = await page.evaluate(measureMaps);
  const contrast = await page.evaluate(measureContrast, { normal: normalContrast, large: largeContrast });
  const expected = new Set((await page.evaluate(nodeNames)).filter((name) => name !== ""));
  const unreachable = expected.size === 0 ? [] : await walkTabs(page, expected);
  const collisions = maps.flatMap((map) => map.collisions);
  const onCenter = maps.flatMap((map) => map.onCenter);
  const spills = maps.flatMap((map) => map.spills);
  const unnamed = maps.reduce((sum, map) => sum + map.unnamed, 0);
  const notButtons = maps.reduce((sum, map) => sum + map.notButtons, 0);
  return {
    scroll: {
      ok: scroll.scrollWidth <= scroll.clientWidth,
      detail: scroll.scrollWidth <= scroll.clientWidth ? "" : `content is ${scroll.scrollWidth}px wide in a ${scroll.clientWidth}px viewport`,
    },
    overlap: {
      ok: collisions.length === 0 && onCenter.length === 0 && spills.length === 0,
      detail: [
        collisions.length === 0 ? "" : `${collisions.length} overlapping pairs, e.g. ${collisions.slice(0, sampleLimit).join("; ")}`,
        onCenter.length === 0 ? "" : `${onCenter.length} on the center: ${onCenter.slice(0, sampleLimit).join("; ")}`,
        spills.length === 0 ? "" : `${spills.length} labels do not fit their box: ${spills.slice(0, sampleLimit).join("; ")}`,
      ].filter((part) => part !== "").join(" | "),
    },
    keyboard: {
      ok: unreachable.length === 0 && unnamed === 0 && notButtons === 0,
      detail: [
        unreachable.length === 0 ? "" : `${unreachable.length} of ${expected.size} nodes not reached by Tab, e.g. ${unreachable.slice(0, sampleLimit).join("; ")}`,
        unnamed === 0 ? "" : `${unnamed} nodes without a name`,
        notButtons === 0 ? "" : `${notButtons} nodes are not buttons`,
      ].filter((part) => part !== "").join(" | "),
      nodes: expected.size,
    },
    contrast: {
      ok: contrast.failures.length === 0,
      detail: contrast.failures.map((failure) => `${failure.pair} ${failure.ratio}:1 ×${failure.count} “${failure.sample}”`).slice(0, sampleLimit).join(" | "),
      checked: contrast.checked,
      skipped: contrast.skipped,
    },
  };
}

const noiseLevel = 3;

function countChanged({ first, second, tolerance }) {
  const load = (data) =>
    new Promise((resolve, reject) => {
      const image = new Image();
      image.onload = () => resolve(image);
      image.onerror = reject;
      image.src = `data:image/png;base64,${data}`;
    });
  return Promise.all([load(first), load(second)]).then(([a, b]) => {
    if (a.width !== b.width || a.height !== b.height) return { changed: -1, size: `${a.width}x${a.height} vs ${b.width}x${b.height}` };
    const read = (image) => {
      const canvas = document.createElement("canvas");
      canvas.width = image.width;
      canvas.height = image.height;
      const context = canvas.getContext("2d");
      context.drawImage(image, 0, 0);
      return context.getImageData(0, 0, image.width, image.height).data;
    };
    const left = read(a);
    const right = read(b);
    let changed = 0;
    for (let index = 0; index < left.length; index += 4) {
      if (Math.abs(left[index] - right[index]) > tolerance || Math.abs(left[index + 1] - right[index + 1]) > tolerance || Math.abs(left[index + 2] - right[index + 2]) > tolerance) changed += 1;
    }
    return { changed, size: `${a.width}x${a.height}` };
  });
}

export async function assertStill(page, gapMs, keepAs) {
  await page.addStyleTag({ content: "[data-live-clock] { visibility: hidden !important; }" });
  const first = await page.screenshot({ fullPage: true });
  await page.waitForTimeout(gapMs);
  const second = await page.screenshot({ fullPage: true });
  if (first.equals(second)) return { ok: true, detail: "" };
  const bench = await page.context().newPage();
  let result;
  try {
    result = await bench.evaluate(countChanged, { first: first.toString("base64"), second: second.toString("base64"), tolerance: noiseLevel });
  } finally {
    await bench.close();
  }
  const ok = result.changed === 0;
  if (keepAs && !ok) {
    writeFileSync(`${keepAs}-a.png`, first);
    writeFileSync(`${keepAs}-b.png`, second);
  }
  const what = result.changed < 0 ? `the page changed size (${result.size})` : `${result.changed} pixels changed by more than ${noiseLevel} levels`;
  return { ok, detail: ok ? "" : `two screenshots ${gapMs}ms apart differ under prefers-reduced-motion: ${what}` };
}
