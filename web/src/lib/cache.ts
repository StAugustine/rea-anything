export const viewHeader = "x-rea-view";
export const sharedCache = "public, s-maxage=300";
export const noCache = "private, no-store";

export type ReportViewKind = "public" | "owner";

export function cacheControlFor(view: ReportViewKind): string {
  return view === "public" ? sharedCache : noCache;
}

export function viewOf(status: number, body: unknown): ReportViewKind {
  if (status !== 200 || typeof body !== "object" || body === null) return "owner";
  return (body as { visibility?: unknown }).visibility === "public" ? "public" : "owner";
}

export function jobIdOfReportPath(pathname: string): string | undefined {
  const match = /^\/jobs\/([^/]+)\/report(?:\/.*)?$/.exec(pathname);
  return match?.[1];
}
