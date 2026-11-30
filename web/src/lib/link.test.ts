import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, isReleaseLink, linkErrorText, submitLink } from "./api";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("isReleaseLink", () => {
  it("accepts a release download link", () => {
    expect(isReleaseLink("https://github.com/wquguru/cicada/releases/download/v1.10.1/Cicada-1.10.1-arm64.dmg")).toBe(true);
    expect(isReleaseLink("  https://github.com/o/r/releases/download/v1/a%20b.exe  ")).toBe(true);
  });

  it("refuses everything else", () => {
    for (const bad of [
      "",
      "http://github.com/o/r/releases/download/v1/f",
      "https://github.com.evil.example/o/r/releases/download/v1/f",
      "https://evil.example/o/r/releases/download/v1/f",
      "https://github.com/o/r/releases/download/v1/f?x=1",
      "https://github.com/o/r/releases/download/v1/f#x",
      "https://github.com/o/r/releases/download/v1",
      "https://github.com/o/r/releases/download/v1/f/g",
      "https://github.com/o/r/archive/refs/heads/main.zip",
      "https://github.com/o/r/releases/tag/v1",
      `https://github.com/o/r/releases/download/v1/${"a".repeat(2100)}`,
    ]) {
      expect(isReleaseLink(bad), bad).toBe(false);
    }
  });
});

describe("submitLink", () => {
  it("posts the link as JSON and passes the key only when one is given", async () => {
    const calls: { url: string; init: RequestInit }[] = [];
    vi.stubGlobal("fetch", (url: string, init: RequestInit) => {
      calls.push({ url, init });
      return Promise.resolve(new Response(JSON.stringify({ job_id: "j1", reused: calls.length === 2 }), { status: 201 }));
    });
    expect(await submitLink(" https://github.com/o/r/releases/download/v1/f ", "")).toEqual({ jobId: "j1", reused: false, shared: false });
    expect(await submitLink("https://github.com/o/r/releases/download/v1/f", "sk-some-user-key-000", true)).toEqual({ jobId: "j1", reused: true, shared: false });
    expect(calls[0]?.url).toBe("/api/uploads/links");
    expect(calls[0]?.init.body).toBe(JSON.stringify({ url: "https://github.com/o/r/releases/download/v1/f" }));
    expect(calls[0]?.init.headers).toEqual({ "Content-Type": "application/json", "X-Publish-Result": "agreed" });
    expect(calls[1]?.url).toBe("/api/uploads/links?rerun=1");
    expect(calls[1]?.init.headers).toEqual({ "Content-Type": "application/json", "X-Publish-Result": "agreed", "X-Model-Key": "sk-some-user-key-000" });
  });
});

describe("linkErrorText", () => {
  it("explains each refusal in the reader's terms", () => {
    expect(linkErrorText(new ApiError(400, "expected a GitHub release download link"))).toContain("releases/download");
    expect(linkErrorText(new ApiError(400, "the supplied model key is not valid"))).toContain("密钥");
    expect(linkErrorText(new ApiError(404, "fetching from links is not enabled"))).toContain("直接上传");
    expect(linkErrorText(new ApiError(502, "x"))).toContain("公开");
    expect(linkErrorText(new ApiError(504, "x"))).toContain("超时");
    expect(linkErrorText(new ApiError(503, "other downloads are in progress"))).toContain("下载");
    expect(linkErrorText(new ApiError(503, "the analysis queue is full"))).toContain("排队");
    expect(linkErrorText(new ApiError(413, "x"))).toContain("过大");
    expect(linkErrorText(new ApiError(415, "x", undefined, "msi", ["apk"]))).not.toBe("");
    expect(linkErrorText(new Error("offline"))).toContain("网络");
  });
});
