import { cookies } from "next/headers";
import { parseFormats, type FormatSupport } from "./formats";
import type { Job, Listing, AppCard, AppDetail, Facets } from "./types";

const apiOrigin = process.env.API_ORIGIN ?? "http://127.0.0.1:8080";
const ownerCookie = "rea_owner";

async function ownerHeaders(): Promise<Record<string, string>> {
  const store = await cookies();
  const token = store.get(ownerCookie)?.value;
  return token ? { Authorization: `Bearer ${token}` } : {};
}

export async function loadJob(id: string, asOwner: boolean): Promise<Job | undefined> {
  try {
    const headers = asOwner ? await ownerHeaders() : {};
    const response = await fetch(`${apiOrigin}/api/jobs/${encodeURIComponent(id)}`, { headers, cache: "no-store" });
    if (!response.ok) return undefined;
    return (await response.json()) as Job;
  } catch {
    return undefined;
  }
}

export async function loadPublic(limit: number): Promise<Listing[]> {
  try {
    const response = await fetch(`${apiOrigin}/api/public?limit=${limit}`, { cache: "no-store" });
    if (!response.ok) return [];
    const body = (await response.json()) as { jobs: Listing[] };
    return body.jobs;
  } catch {
    return [];
  }
}

export async function loadFormats(): Promise<{ formats: FormatSupport[]; maxUploadBytes: number; uploadTtlSeconds: number }> {
  try {
    const response = await fetch(`${apiOrigin}/api/formats`, { cache: "no-store" });
    if (!response.ok) return { formats: [], maxUploadBytes: 0, uploadTtlSeconds: 0 };
    return parseFormats(await response.json());
  } catch {
    return { formats: [], maxUploadBytes: 0, uploadTtlSeconds: 0 };
  }
}

export async function searchPublic(query: string): Promise<{ jobs: Listing[]; next: string; failed: boolean }> {
  try {
    const response = await fetch(`${apiOrigin}/api/public?${query}`, { cache: "no-store" });
    if (!response.ok) return { jobs: [], next: "", failed: true };
    const body = (await response.json()) as { jobs?: Listing[]; next?: unknown };
    return { jobs: Array.isArray(body.jobs) ? body.jobs : [], next: typeof body.next === "string" ? body.next : "", failed: false };
  } catch {
    return { jobs: [], next: "", failed: true };
  }
}

export async function loadFacets(query: string): Promise<Facets | undefined> {
  try {
    const response = await fetch(`${apiOrigin}/api/public/facets?${query}`, { cache: "no-store" });
    if (!response.ok) return undefined;
    const body = (await response.json()) as Partial<Facets>;
    if (typeof body.total !== "number" || body.kinds === undefined || body.has === undefined) return undefined;
    return { total: body.total, kinds: body.kinds, has: body.has };
  } catch {
    return undefined;
  }
}

export async function loadApps(query: string): Promise<{ apps: AppCard[]; failed: boolean }> {
  try {
    const response = await fetch(`${apiOrigin}/api/apps?${query}`, { cache: "no-store" });
    if (!response.ok) return { apps: [], failed: true };
    const body = (await response.json()) as { apps?: AppCard[] };
    return { apps: Array.isArray(body.apps) ? body.apps : [], failed: false };
  } catch {
    return { apps: [], failed: true };
  }
}

export async function loadApp(id: string): Promise<AppDetail | undefined> {
  if (!/^[0-9a-f]{32}$/.test(id)) return undefined;
  try {
    const response = await fetch(`${apiOrigin}/api/apps/${id}`, { cache: "no-store" });
    if (!response.ok) return undefined;
    return (await response.json()) as AppDetail;
  } catch {
    return undefined;
  }
}
