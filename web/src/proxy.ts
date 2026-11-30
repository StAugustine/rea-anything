import { NextResponse, type NextRequest } from "next/server";
import { cacheControlFor, jobIdOfViewPath, viewHeader, viewOf, type ReportViewKind } from "@/lib/cache";

const apiOrigin = process.env.API_ORIGIN ?? "http://127.0.0.1:8080";

async function anonymousView(id: string): Promise<ReportViewKind> {
  try {
    const response = await fetch(`${apiOrigin}/api/jobs/${encodeURIComponent(id)}`, { cache: "no-store" });
    return viewOf(response.status, await response.json());
  } catch {
    return "owner";
  }
}

export async function proxy(request: NextRequest): Promise<NextResponse> {
  const id = jobIdOfViewPath(request.nextUrl.pathname);
  const view = id ? await anonymousView(id) : "owner";
  const headers = new Headers(request.headers);
  headers.set(viewHeader, view);
  const response = NextResponse.next({ request: { headers } });
  response.headers.set("Cache-Control", cacheControlFor(view));
  return response;
}

export const config = { matcher: ["/jobs/:id", "/jobs/:id/:image(opengraph-image.*)"] };
