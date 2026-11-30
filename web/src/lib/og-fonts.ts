const sans = "Noto Sans SC";
const mono = "JetBrains Mono";
const fetchTimeoutMs = 5000;
const mostCached = 256;
const cache = new Map<string, Promise<ArrayBuffer | undefined>>();

type Weight = 400 | 500;
type Face = { family: string; weight: Weight };

const sansRegular: Face = { family: sans, weight: 400 };
const sansMedium: Face = { family: sans, weight: 500 };
const monoFace: Face = { family: mono, weight: 400 };

export type CardFont = { name: string; data: ArrayBuffer; weight: Weight; style: "normal" };
export type CardTexts = { sans: readonly string[]; mono?: readonly string[] };

export const cardFamilies = { sans, mono };

export function glyphsOf(texts: readonly string[]): string {
  const unique = new Set<string>();
  for (const text of texts) {
    for (const rune of text) {
      if (rune.trim() !== "") unique.add(rune);
    }
  }
  return [...unique].sort().join("");
}

export function cssUrl(family: string, weight: Weight, glyphs: string): string {
  const query = new URLSearchParams({ family: `${family}:wght@${weight}`, text: glyphs });
  return `https://fonts.googleapis.com/css2?${query.toString()}`;
}

export function fontUrlIn(css: string): string | undefined {
  const match = /src:\s*url\((https:\/\/fonts\.gstatic\.com\/[^)\s]+)\)\s*format\('(?:truetype|opentype)'\)/.exec(css);
  return match?.[1];
}

async function download(face: Face, glyphs: string): Promise<ArrayBuffer | undefined> {
  try {
    const css = await fetch(cssUrl(face.family, face.weight, glyphs), { signal: AbortSignal.timeout(fetchTimeoutMs) });
    if (!css.ok) return undefined;
    const url = fontUrlIn(await css.text());
    if (!url) return undefined;
    const font = await fetch(url, { signal: AbortSignal.timeout(fetchTimeoutMs) });
    return font.ok ? await font.arrayBuffer() : undefined;
  } catch {
    return undefined;
  }
}

function cached(face: Face, glyphs: string): Promise<ArrayBuffer | undefined> {
  const key = `${face.family}:${face.weight}:${glyphs}`;
  const hit = cache.get(key);
  if (hit) return hit;
  if (cache.size >= mostCached) cache.clear();
  const pending = download(face, glyphs).then((data) => {
    if (!data) cache.delete(key);
    return data;
  });
  cache.set(key, pending);
  return pending;
}

async function load(face: Face, glyphs: string): Promise<CardFont | undefined> {
  const data = await cached(face, glyphs);
  return data ? { name: face.family, data, weight: face.weight, style: "normal" } : undefined;
}

export async function cardFonts(texts: CardTexts): Promise<CardFont[]> {
  const sansGlyphs = glyphsOf(texts.sans);
  if (sansGlyphs === "") return [];
  const monoGlyphs = glyphsOf(texts.mono ?? []);
  const [regular, medium, code] = await Promise.all([
    load(sansRegular, sansGlyphs),
    load(sansMedium, sansGlyphs),
    monoGlyphs === "" ? Promise.resolve(undefined) : load(monoFace, monoGlyphs),
  ]);
  if (!regular || !medium) return [];
  return code ? [regular, medium, code] : [regular, medium];
}
