import { describe, expect, it } from "vitest";
import { certaintyName, flowsHeadline, flowsOf, readingOf, readingSearch, storyLede, storyOf } from "./story";
import type { Endpoint, Story } from "./types";

const story: Story = { headline: "h", secrets: [{ title: "t", body: "b", findings: [1], confidence: "observed" }] };

function endpoint(host: string, extra: Partial<Endpoint> = {}, reached = true): Endpoint {
  const base: Endpoint = { host, kind: "domain", confidence: "observed", findings: [1], ...extra };
  return reached && base.kind === "domain" ? { schemes: ["https"], ...base } : base;
}

describe("story", () => {
  it("offers the plain reading only when the story has items", () => {
    expect(storyOf({ status: "completed" })).toBeUndefined();
    const lens = { title: "", body: "" };
    const overview = { app_name: "a", headline: "h", structure: lens, connections: lens, permissions: lens, lessons: lens };
    expect(storyOf({ status: "completed", overview: { ...overview, story: { headline: "h" } } })).toBeUndefined();
    expect(storyOf({ status: "completed", overview: { ...overview, story } })).toBe(story);
  });

  it("opens plain by default and tech on request, and tech when there is no story", () => {
    expect(readingOf(undefined, story)).toBe("plain");
    expect(readingOf("tech", story)).toBe("tech");
    expect(readingOf("anything", story)).toBe("plain");
    expect(readingOf(undefined, undefined)).toBe("tech");
  });

  it("keeps other query parameters when switching", () => {
    expect(readingSearch("", "tech")).toBe("?view=tech");
    expect(readingSearch("?view=tech", "plain")).toBe("");
    expect(readingSearch("?a=1&view=tech", "plain")).toBe("?a=1");
  });

  it("never calls an inference something it saw", () => {
    expect(certaintyName("observed")).toBe("亲眼看到");
    expect(certaintyName("inferred")).toBe("推断，可能有误");
    expect(certaintyName("speculative")).toBe("推断，可能有误");
  });

  it("groups reachable addresses by the company that runs them", () => {
    const flows = flowsOf([
      endpoint("api.amemv.com", { operator: "字节跳动", findings: [11, 18] }),
      endpoint("open.douyin.com", { operator: "字节跳动", findings: [11, 12] }),
      endpoint("code.byted.org", { operator: "字节跳动" }, false),
      endpoint("jqlang.github.io"),
      endpoint("10.0.0.9", { kind: "ip", private: true }, false),
    ]);
    expect(flows.map((flow) => [flow.name, flow.hosts.length, flow.named, flow.internal])).toEqual([
      ["字节跳动", 2, true, false],
      ["jqlang.github.io", 1, false, false],
      ["内网地址", 1, false, true],
    ]);
    expect(flows[0]?.findings).toEqual([11, 18, 12]);
    expect(flowsHeadline(flows)).toBe("代码里写着 2 个外部地址，其中 1 家是我们认得的公司");
    expect(flowsHeadline(flows.slice(0, 1))).toBe("代码里写着 1 家公司的地址");
    expect(flowsHeadline([])).toBe("代码里没有写着外部地址");
  });

  it("writes the lede only from the story's own items", () => {
    const item = (title: string) => ({ title, body: "b", findings: [1], confidence: "observed" as const });
    expect(storyLede({ headline: "h", features: [item("扫码登录"), item("以图搜内容")], secrets: [item("s")] })).toBe("它能扫码登录、以图搜内容。拆开代码一看，还有 1 件它没告诉你。");
    expect(storyLede({ headline: "h", steps: [item("x")] })).toBe("拆开代码看了一遍，下面是它在你设备上做的事。");
  });
});
