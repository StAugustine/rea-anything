import type { Job, PublicEvidence } from "./types";

export const sourcesOnlyLabel = "公开时只保留出处，不公开证据原文";
export const sourcesOnlyHint = "证据原文和完整的 rea 输出都可能摘录反编译出的代码。勾选后，别人只看到类别、结论、可信度与代码位置；你自己始终看到全部。";
export const reportWithheldNote = "完整的 rea 输出随证据原文一起未公开；上面的发现与出网地址不受影响。";
export const withheldNote = "证据原文未公开 · 只列出处";

export function evidenceWithheld(job: Pick<Job, "mine" | "public_evidence">): boolean {
  return !job.mine && job.public_evidence === "sources";
}

export function evidenceChoice(sourcesOnly: boolean): PublicEvidence {
  return sourcesOnly ? "sources" : "full";
}
