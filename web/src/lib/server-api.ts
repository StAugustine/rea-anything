import { cookies } from "next/headers";
import { parseFormats, type FormatSupport } from "./formats";
import type { Job, Listing } from "./types";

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

export async function loadFormats(): Promise<{ formats: FormatSupport[]; maxUploadBytes: number }> {
  try {
    const response = await fetch(`${apiOrigin}/api/formats`, { cache: "no-store" });
    if (!response.ok) return { formats: [], maxUploadBytes: 0 };
    return parseFormats(await response.json());
  } catch {
    return { formats: [], maxUploadBytes: 0 };
  }
}
