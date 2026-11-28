import { describe, expect, it } from "vitest";
import { cacheControlFor, jobIdOfReportPath, viewOf } from "./cache";

describe("viewOf", () => {
  it("treats only an anonymously readable public job as public", () => {
    expect(viewOf(200, { visibility: "public" })).toBe("public");
    expect(viewOf(200, { visibility: "private" })).toBe("owner");
    expect(viewOf(404, { error: "job not found" })).toBe("owner");
    expect(viewOf(500, { visibility: "public" })).toBe("owner");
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

describe("jobIdOfReportPath", () => {
  it("finds the job in report and share-image paths only", () => {
    expect(jobIdOfReportPath("/jobs/abc/report")).toBe("abc");
    expect(jobIdOfReportPath("/jobs/abc/report/opengraph-image")).toBe("abc");
    expect(jobIdOfReportPath("/jobs/abc")).toBeUndefined();
    expect(jobIdOfReportPath("/jobs/abc/reports")).toBeUndefined();
    expect(jobIdOfReportPath("/mine")).toBeUndefined();
  });
});
