import { githubRepoPath, parseStargazers, type StarInfo } from "@/lib/stars";

export const dynamic = "force-dynamic";

const freshMs = 15 * 60 * 1000;
const retryMs = 2 * 60 * 1000;
const timeoutMs = 3000;

interface Remembered {
  path: string;
  stars: number | null;
  until: number;
}

let remembered: Remembered | undefined;
let pending: Promise<number | null> | undefined;

async function fetchStars(path: string): Promise<number | null> {
  try {
    const response = await fetch(`https://api.github.com/repos/${path}`, {
      cache: "no-store",
      redirect: "error",
      headers: { Accept: "application/vnd.github+json", "User-Agent": "rea-anything-site" },
      signal: AbortSignal.timeout(timeoutMs),
    });
    if (!response.ok) return null;
    return parseStargazers(await response.json()) ?? null;
  } catch {
    return null;
  }
}

async function starsOf(path: string): Promise<number | null> {
  const now = Date.now();
  if (remembered && remembered.path === path && remembered.until > now) return remembered.stars;
  pending ??= fetchStars(path).finally(() => {
    pending = undefined;
  });
  const stars = await pending;
  const fallback = remembered?.path === path ? remembered.stars : null;
  remembered = { path, stars: stars ?? fallback, until: Date.now() + (stars === null ? retryMs : freshMs) };
  return remembered.stars;
}

export async function GET(): Promise<Response> {
  const configured = process.env.SOURCE_URL;
  const path = githubRepoPath(configured);
  if (!path) return Response.json({ error: "no repository" }, { status: 404, headers: { "Cache-Control": "public, max-age=300" } });
  const body: StarInfo = { repository: `https://github.com/${path}`, stars: await starsOf(path) };
  return Response.json(body, { headers: { "Cache-Control": "public, max-age=300, s-maxage=600, stale-while-revalidate=3600" } });
}
