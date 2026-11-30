const family = "Noto Sans SC";
const weights = [400, 700] as const;
const fetchTimeoutMs = 5000;
const mostCached = 256;
const cache = new Map<string, Promise<ArrayBuffer | undefined>>();

type Weight = (typeof weights)[number];

export type CardFont = { name: string; data: ArrayBuffer; weight: Weight; style: "normal" };

export function glyphsOf(texts: readonly string[]): string {
  const unique = new Set<string>();
  for (const text of texts) {
    for (const rune of text) {
      if (rune.trim() !== "") unique.add(rune);
    }
  }
  return [...unique].sort().join("");
}

export function cssUrl(weight: Weight, glyphs: string): string {
  const query = new URLSearchParams({ family: `${family}:wght@${weight}`, text: glyphs });
  return `https://fonts.googleapis.com/css2?${query.toString()}`;
}

export function fontUrlIn(css: string): string | undefined {
  const match = /src:\s*url\((https:\/\/fonts\.gstatic\.com\/[^)\s]+)\)\s*format\('(?:truetype|opentype)'\)/.exec(css);
  return match?.[1];
}

async function download(weight: Weight, glyphs: string): Promise<ArrayBuffer | undefined> {
  try {
    const css = await fetch(cssUrl(weight, glyphs), { signal: AbortSignal.timeout(fetchTimeoutMs) });
    if (!css.ok) return undefined;
    const url = fontUrlIn(await css.text());
    if (!url) return undefined;
    const font = await fetch(url, { signal: AbortSignal.timeout(fetchTimeoutMs) });
    return font.ok ? await font.arrayBuffer() : undefined;
  } catch {
    return undefined;
  }
}

function cached(weight: Weight, glyphs: string): Promise<ArrayBuffer | undefined> {
  const key = `${weight}:${glyphs}`;
  const hit = cache.get(key);
  if (hit) return hit;
  if (cache.size >= mostCached) cache.clear();
  const pending = download(weight, glyphs).then((data) => {
    if (!data) cache.delete(key);
    return data;
  });
  cache.set(key, pending);
  return pending;
}

export async function cardFonts(texts: readonly string[]): Promise<CardFont[]> {
  const glyphs = glyphsOf(texts);
  if (glyphs === "") return [];
  const loaded = await Promise.all(weights.map(async (weight) => ({ weight, data: await cached(weight, glyphs) })));
  const fonts: CardFont[] = [];
  for (const { weight, data } of loaded) {
    if (!data) return [];
    fonts.push({ name: family, data, weight, style: "normal" });
  }
  return fonts;
}
