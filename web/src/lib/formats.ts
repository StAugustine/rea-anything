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
  { id: "windows", name: "Windows", kinds: ["pe", "dotnet", "netbundle", "msi", "nsis", "inno"] },
  { id: "macos", name: "macOS", kinds: ["macho", "pkg", "dmg"] },
  { id: "linux", name: "Linux", kinds: ["elf", "appimage", "deb", "rpm"] },
  { id: "java", name: "Java", kinds: ["jar", "war"] },
  { id: "electron", name: "Electron", kinds: ["electron", "asar"] },
  { id: "archive", name: "压缩包", kinds: ["zip", "tar", "gzip", "xz", "7z"] },
];

export const maxSearchLength = 64;

export type MapView = "job" | "app";

export interface Condition {
  id: string;
  name: string;
  group: "findings" | "confidence";
}

export const conditions: readonly Condition[] = [
  { id: "network", name: "有网络发现", group: "findings" },
  { id: "third_party", name: "有第三方库发现", group: "findings" },
  { id: "permission", name: "有权限发现", group: "findings" },
  { id: "notable", name: "有值得注意的发现", group: "findings" },
  { id: "inferred", name: "含推断，待核实", group: "confidence" },
  { id: "observed", name: "全部是看到的", group: "confidence" },
];

export const appPlatforms: readonly string[] = ["android", "ios"];

export interface MapSearch {
  q: string;
  origin: string;
  platform: string;
  has: string[];
  by: MapView;
  after: string;
}

function first(value: string | string[] | undefined): string {
  return (Array.isArray(value) ? value[0] : value) ?? "";
}

function clipped(value: string): string {
  const visible = Array.from(value).filter((rune) => rune >= " " && rune !== "\u007f").join("");
  return Array.from(visible.trim()).slice(0, maxSearchLength).join("");
}

export function readMapSearch(params: Record<string, string | string[] | undefined>): MapSearch {
  const by: MapView = first(params.by) === "app" ? "app" : "job";
  const offered = by === "app" ? appPlatforms : platformGroups.map((group) => group.id);
  const platform = offered.includes(first(params.platform)) ? first(params.platform) : "";
  const after = by === "job" && /^[1-9]\d{0,15}\.[0-9a-f]{32}$/.test(first(params.after)) ? first(params.after) : "";
  const wanted = new Set(first(params.has).split(","));
  const has = conditions.filter((condition) => wanted.has(condition.id)).map((condition) => condition.id);
  return { q: clipped(first(params.q)), origin: clipped(first(params.origin)), platform, has, by, after };
}

function filters(search: MapSearch): URLSearchParams {
  const query = new URLSearchParams();
  if (search.q) query.set("q", search.q);
  if (search.origin) query.set("origin", search.origin);
  const group = platformGroups.find((candidate) => candidate.id === search.platform);
  if (group) query.set("kind", group.kinds.join(","));
  if (search.has.length > 0) query.set("has", search.has.join(","));
  return query;
}

export function apiQuery(search: MapSearch, limit: number): string {
  const query = filters(search);
  query.set("limit", String(limit));
  if (search.after) query.set("after", search.after);
  return query.toString();
}

export function facetQuery(search: MapSearch): string {
  return filters(search).toString();
}

export function appsQuery(search: MapSearch, limit: number): string {
  const query = new URLSearchParams({ limit: String(limit) });
  if (search.q) query.set("q", search.q);
  if (appPlatforms.includes(search.platform)) query.set("platform", search.platform);
  return query.toString();
}

export function mapsLink(search: MapSearch, change: Partial<MapSearch> = {}): string {
  const next = { ...search, after: "", ...change };
  const query = new URLSearchParams();
  if (next.by === "app") query.set("by", "app");
  if (next.q) query.set("q", next.q);
  if (next.origin && next.by === "job") query.set("origin", next.origin);
  if (next.platform) query.set("platform", next.platform);
  if (next.has.length > 0 && next.by === "job") query.set("has", next.has.join(","));
  if (next.after && next.by === "job") query.set("after", next.after);
  const text = query.toString();
  return text ? `/maps?${text}` : "/maps";
}

export function toggled(has: readonly string[], id: string): string[] {
  const next = has.includes(id) ? has.filter((item) => item !== id) : [...has, id];
  return conditions.filter((condition) => next.includes(condition.id)).map((condition) => condition.id);
}

export function pageLink(search: MapSearch, after: string): string {
  return mapsLink(search, { after });
}

export function platformCounts(kinds: Record<string, number>): { id: string; name: string; count: number }[] {
  return platformGroups.map((group) => ({ id: group.id, name: group.name, count: group.kinds.reduce((sum, kind) => sum + (kinds[kind] ?? 0), 0) }));
}

export function isFiltered(search: MapSearch): boolean {
  return search.q !== "" || search.origin !== "" || search.platform !== "" || search.has.length > 0;
}
