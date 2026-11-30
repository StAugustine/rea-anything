import { describe, expect, it } from "vitest";
import { cacheControlFor, jobIdOfViewPath, viewOf } from "./cache";

describe("viewOf", () => {
  it("treats only an anonymously readable public job as public", () => {
    expect(viewOf(200, { mine: false })).toBe("public");
    expect(viewOf(200, { mine: true })).toBe("owner");
    expect(viewOf(404, { error: "job not found" })).toBe("owner");
    expect(viewOf(500, { mine: false })).toBe("owner");
    expect(viewOf(200, null)).toBe("owner");
    expect(viewOf(200, "public")).toBe("owner");
  });
});

describe("cacheControlFor", () => {
  it("lets shared caches keep public reports for five minutes and nothing else", () => {
    expect(cacheControlFor("public")).toBe("public, s-maxage=300");
    expect(cacheControlFor("owner")).toBe("private, no-store");
  });
});

describe("jobIdOfViewPath", () => {
  it("finds the job in the job page and its share image only", () => {
    expect(jobIdOfViewPath("/jobs/abc")).toBe("abc");
    expect(jobIdOfViewPath("/jobs/abc/opengraph-image")).toBe("abc");
    expect(jobIdOfViewPath("/jobs/abc/opengraph-image-1a2b3c")).toBe("abc");
    expect(jobIdOfViewPath("/jobs/abc/report")).toBeUndefined();
    expect(jobIdOfViewPath("/jobs/abc/events")).toBeUndefined();
    expect(jobIdOfViewPath("/mine")).toBeUndefined();
  });
});
