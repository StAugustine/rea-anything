import type { Confidence, Endpoint, Job, Story } from "./types";

export type Reading = "plain" | "tech";

export const techParam = "tech";

export function storyOf(job: Pick<Job, "status" | "overview">): Story | undefined {
  const story = job.overview?.story;
  if (!story) return undefined;
  const items = (story.features?.length ?? 0) + (story.secrets?.length ?? 0) + (story.steps?.length ?? 0) + (story.knows?.length ?? 0);
  return items > 0 ? story : undefined;
}

export function readingOf(view: string | undefined, story: Story | undefined): Reading {
  if (!story) return "tech";
  return view === techParam ? "tech" : "plain";
}

export function readingSearch(search: string, reading: Reading): string {
  const params = new URLSearchParams(search);
  if (reading === "tech") params.set("view", techParam);
  else params.delete("view");
  const text = params.toString();
  return text === "" ? "" : `?${text}`;
}

export function certaintyName(confidence: Confidence): string {
  return confidence === "observed" ? "亲眼看到" : "推断，可能有误";
}

export interface Flow {
  name: string;
  named: boolean;
  internal: boolean;
  hosts: string[];
  findings: number[];
}

export function flowsOf(endpoints: readonly Endpoint[] | undefined): Flow[] {
  const byName = new Map<string, Flow>();
  for (const endpoint of endpoints ?? []) {
    const reached = (endpoint.schemes?.length ?? 0) > 0 || (endpoint.ports?.length ?? 0) > 0 || endpoint.kind === "ip";
    if (!reached) continue;
    const internal = endpoint.private === true;
    const name = internal ? "内网地址" : (endpoint.operator ?? endpoint.host);
    const flow = byName.get(name) ?? { name, named: !internal && endpoint.operator !== undefined, internal, hosts: [], findings: [] };
    flow.hosts.push(endpoint.host);
    for (const seq of endpoint.findings) if (!flow.findings.includes(seq)) flow.findings.push(seq);
    byName.set(name, flow);
  }
  return [...byName.values()].sort((a, b) => Number(a.internal) - Number(b.internal) || Number(b.named) - Number(a.named) || b.hosts.length - a.hosts.length || a.name.localeCompare(b.name));
}

export function flowsHeadline(flows: readonly Flow[]): string {
  const outside = flows.filter((flow) => !flow.internal);
  const companies = outside.filter((flow) => flow.named).length;
  if (outside.length === 0) return "代码里没有写着外部地址";
  if (companies === 0) return `代码里写着 ${outside.length} 个外部地址`;
  if (companies === outside.length) return `代码里写着 ${companies} 家公司的地址`;
  return `代码里写着 ${outside.length} 个外部地址，其中 ${companies} 家是我们认得的公司`;
}

export function storyLede(story: Story): string {
  const features = (story.features ?? []).slice(0, 3).map((feature) => feature.title);
  const secrets = story.secrets?.length ?? 0;
  const offers = features.length > 0 ? `它能${features.join("、")}。` : "";
  const hidden = secrets > 0 ? `拆开代码一看，还有 ${secrets} 件它没告诉你。` : "拆开代码看了一遍，下面是它在你设备上做的事。";
  return offers + hidden;
}
