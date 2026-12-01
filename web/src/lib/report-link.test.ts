import { describe, expect, it } from "vitest";
import { removalEmail } from "./publication";
import { reportMailto, repositoryOf } from "./report-link";

function parse(link: string): { to: string; subject: string; body: string } {
  const [to, query] = link.replace(/^mailto:/, "").split("?");
  const params = new URLSearchParams((query ?? "").replace(/\+/g, "%2B"));
  return { to: to ?? "", subject: params.get("subject") ?? "", body: params.get("body") ?? "" };
}

describe("reportMailto", () => {
  it("addresses the operator with the report address filled in", () => {
    const link = reportMailto("https://maps.example", "abc123def456");
    expect(link.startsWith(`mailto:${removalEmail}?`)).toBe(true);
    const mail = parse(link);
    expect(mail.to).toBe(removalEmail);
    expect(mail.subject).toBe("举报报告 abc123de");
    expect(mail.body).toContain("报告链接：https://maps.example/jobs/abc123def456");
  });

  it("escapes the job id instead of letting it change the message", () => {
    const link = reportMailto("https://maps.example", "a/../b?x=1&cc=evil@example.com");
    expect(link.split("?")).toHaveLength(2);
    expect(link).not.toContain("&cc=");
    expect(parse(link).body).toContain("https://maps.example/jobs/a%2F..%2Fb%3Fx%3D1%26cc%3Devil%40example.com");
  });
});

describe("repositoryOf", () => {
  it("accepts an https repository address", () => {
    expect(repositoryOf("https://github.com/owner/repo/")?.toString()).toBe("https://github.com/owner/repo/");
  });

  it("offers nothing without a usable repository", () => {
    for (const configured of [undefined, "", "owner/repo", "http://github.com/owner/repo", "javascript:alert(1)", "https://github.com/owner", "https://github.com/owner/repo/issues", "https://user@github.com/owner/repo", "https://github.com/owner/repo?x=1"]) {
      expect(repositoryOf(configured)).toBeUndefined();
    }
  });
});
