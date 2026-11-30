import type { Job, PublicEvidence } from "./types";

export const sourcesOnlyLabel = "公开时只保留出处，不公开证据原文";
export const sourcesOnlyHint = "证据原文可能摘录反编译出的代码。勾选后，别人只看到类别、结论、可信度与代码位置；你自己始终看到全部。";
export const withheldNote = "证据原文未公开 · 只列出处";

export function evidenceWithheld(job: Pick<Job, "mine" | "public_evidence">): boolean {
  return !job.mine && job.public_evidence === "sources";
}

export function evidenceChoice(sourcesOnly: boolean): PublicEvidence {
  return sourcesOnly ? "sources" : "full";
}
