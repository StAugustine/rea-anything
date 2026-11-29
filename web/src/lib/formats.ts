import type { Support } from "./format";

export interface FormatSupport {
  kind: string;
  support: Support;
}

const supportLevels: readonly Support[] = ["full", "metadata", "unsupported"];

export function parseFormats(body: unknown): { formats: FormatSupport[]; maxUploadBytes: number; uploadTtlSeconds: number } {
  const source = typeof body === "object" && body !== null ? (body as { formats?: unknown; max_upload_bytes?: unknown; upload_ttl_seconds?: unknown }) : {};
  const rows = Array.isArray(source.formats) ? source.formats : [];
  const formats = rows.flatMap((row): FormatSupport[] => {
    if (typeof row !== "object" || row === null) return [];
    const { kind, support } = row as { kind?: unknown; support?: unknown };
    if (typeof kind !== "string" || typeof support !== "string") return [];
    const level = supportLevels.find((known) => known === support);
    return level ? [{ kind, support: level }] : [];
  });
  return {
    formats,
    maxUploadBytes: typeof source.max_upload_bytes === "number" ? source.max_upload_bytes : 0,
    uploadTtlSeconds: typeof source.upload_ttl_seconds === "number" && source.upload_ttl_seconds > 0 ? source.upload_ttl_seconds : 0,
  };
}

export interface PlatformGroup {
  id: string;
  name: string;
  kinds: readonly string[];
}

export const platformGroups: readonly PlatformGroup[] = [
  { id: "android", name: "Android", kinds: ["apk", "xapk", "apks"] },
  { id: "ios", name: "iOS", kinds: ["ipa"] },
  { id: "windows", name: "Windows", kinds: ["pe", "dotnet", "netbundle"] },
  { id: "macos", name: "macOS", kinds: ["macho", "pkg"] },
  { id: "linux", name: "Linux", kinds: ["elf", "appimage", "deb", "rpm"] },
  { id: "java", name: "Java", kinds: ["jar", "war"] },
  { id: "electron", name: "Electron", kinds: ["electron", "asar"] },
  { id: "archive", name: "压缩包", kinds: ["zip", "tar", "gzip", "xz"] },
];

export const maxSearchLength = 64;

export interface MapSearch {
  q: string;
  platform: string;
  after: string;
}

function first(value: string | string[] | undefined): string {
  return (Array.isArray(value) ? value[0] : value) ?? "";
}

export function readMapSearch(params: Record<string, string | string[] | undefined>): MapSearch {
  const q = Array.from(first(params.q).trim()).slice(0, maxSearchLength).join("");
  const platform = platformGroups.some((group) => group.id === first(params.platform)) ? first(params.platform) : "";
  const after = /^\d{1,16}\.[0-9a-f]{32}$/.test(first(params.after)) ? first(params.after) : "";
  return { q, platform, after };
}

export function apiQuery(search: MapSearch, limit: number): string {
  const query = new URLSearchParams({ limit: String(limit) });
  if (search.q) query.set("q", search.q);
  const group = platformGroups.find((candidate) => candidate.id === search.platform);
  if (group) query.set("kind", group.kinds.join(","));
  if (search.after) query.set("after", search.after);
  return query.toString();
}

export function pageLink(search: MapSearch, after: string): string {
  const query = new URLSearchParams();
  if (search.q) query.set("q", search.q);
  if (search.platform) query.set("platform", search.platform);
  if (after) query.set("after", after);
  const text = query.toString();
  return text ? `/maps?${text}` : "/maps";
}
