import { repositoryOf } from "./report-link";

export interface StarInfo {
  repository: string;
  stars: number | null;
}

export interface Spot {
  x: number;
  y: number;
  r: number;
  delay: number;
}

const goldenAngle = Math.PI * (3 - Math.sqrt(5));

export function githubRepoPath(configured: string | undefined): string | undefined {
  const repository = repositoryOf(configured);
  if (!repository || repository.hostname !== "github.com") return undefined;
  const [owner, name] = repository.pathname.replace(/^\/+|\/+$/g, "").split("/");
  const segment = /^[A-Za-z0-9_.-]{1,100}$/;
  if (!owner || !name || !segment.test(owner) || !segment.test(name)) return undefined;
  return `${owner}/${name.replace(/\.git$/, "")}`;
}

export function parseStargazers(body: unknown): number | undefined {
  if (typeof body !== "object" || body === null) return undefined;
  const count = (body as { stargazers_count?: unknown }).stargazers_count;
  return typeof count === "number" && Number.isSafeInteger(count) && count >= 0 ? count : undefined;
}

export function parseStarInfo(body: unknown): StarInfo | undefined {
  if (typeof body !== "object" || body === null) return undefined;
  const { repository, stars } = body as { repository?: unknown; stars?: unknown };
  if (typeof repository !== "string" || githubRepoPath(repository) === undefined) return undefined;
  if (stars === null) return { repository, stars: null };
  const count = parseStargazers({ stargazers_count: stars });
  return count === undefined ? undefined : { repository, stars: count };
}

export function compactCount(count: number): string {
  if (count < 1000) return String(count);
  if (count < 10000) return `${(Math.floor(count / 100) / 10).toFixed(1).replace(/\.0$/, "")}k`;
  return `${Math.floor(count / 1000)}k`;
}

export function constellation(count: number, cap: number): Spot[] {
  const shown = Math.max(0, Math.min(count, cap)) + 1;
  return Array.from({ length: shown }, (_, index) => {
    const radius = Math.sqrt((index + 0.5) / shown) * 0.44;
    const angle = index * goldenAngle;
    return {
      x: 0.5 + radius * Math.cos(angle),
      y: 0.5 + radius * Math.sin(angle),
      r: 0.006 + ((index * 7) % 5) * 0.0018,
      delay: ((index * 37) % 23) / 10,
    };
  });
}
