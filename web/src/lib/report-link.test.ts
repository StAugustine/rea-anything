import { describe, expect, it } from "vitest";
import { reportIssueUrl, repositoryOf } from "./report-link";

describe("reportIssueUrl", () => {
  it("opens the report template with the report address filled in", () => {
    const link = reportIssueUrl("https://github.com/owner/repo/", "https://maps.example", "abc123");
    expect(link).toBeDefined();
    const url = new URL(link ?? "");
    expect(`${url.origin}${url.pathname}`).toBe("https://github.com/owner/repo/issues/new");
    expect(url.searchParams.get("template")).toBe("report.yml");
    expect(url.searchParams.get("report-url")).toBe("https://maps.example/jobs/abc123/report");
  });

  it("escapes the job id instead of letting it change the address", () => {
    const url = new URL(reportIssueUrl("https://github.com/owner/repo", "https://maps.example", "a/../b?x=1&template=evil") ?? "");
    expect(url.searchParams.get("template")).toBe("report.yml");
    expect(url.searchParams.get("report-url")).toBe("https://maps.example/jobs/a%2F..%2Fb%3Fx%3D1%26template%3Devil/report");
  });

  it("offers nothing without a usable repository", () => {
    for (const configured of [undefined, "", "owner/repo", "http://github.com/owner/repo", "javascript:alert(1)", "https://github.com/owner", "https://github.com/owner/repo/issues", "https://user@github.com/owner/repo", "https://github.com/owner/repo?x=1"]) {
      expect(repositoryOf(configured)).toBeUndefined();
      expect(reportIssueUrl(configured, "https://maps.example", "abc")).toBeUndefined();
    }
  });
});
