import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, deleteJob } from "./api";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("deleteJob", () => {
  it("sends DELETE for the job and accepts an empty reply", async () => {
    const fetchMock = vi.fn(async () => new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", fetchMock);
    await deleteJob("a/b");
    expect(fetchMock).toHaveBeenCalledWith("/api/jobs/a%2Fb", { method: "DELETE" });
  });

  it("surfaces the status when the server refuses", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Response.json({ error: "running" }, { status: 409 })));
    await expect(deleteJob("j1")).rejects.toMatchObject({ status: 409, message: "running" });
    await expect(deleteJob("j1")).rejects.toBeInstanceOf(ApiError);
  });
});
