import { categories, type Category, type Finding, type Job } from "./types";

export interface CategoryChange {
  category: Category;
  added: Finding[];
  removed: Finding[];
  kept: Finding[];
}

export interface Comparison {
  older: Job;
  newer: Job;
  changes: CategoryChange[];
  added: number;
  removed: number;
  kept: number;
}

export function labelKey(label: string): string {
  return label.toLowerCase().replace(/[\s\p{P}\p{S}]+/gu, "");
}

function keyed(findings: readonly Finding[]): Map<string, Finding> {
  const byKey = new Map<string, Finding>();
  for (const finding of findings) {
    const key = labelKey(finding.label);
    if (!byKey.has(key)) byKey.set(key, finding);
  }
  return byKey;
}

export function inOrder(first: Job, second: Job): [Job, Job] {
  const a = Date.parse(first.created_at);
  const b = Date.parse(second.created_at);
  return Number.isFinite(a) && Number.isFinite(b) && a > b ? [second, first] : [first, second];
}

export function compareJobs(first: Job, second: Job): Comparison {
  const [older, newer] = inOrder(first, second);
  return compareReleases(older, newer);
}

export function compareReleases(older: Job, newer: Job): Comparison {
  const changes: CategoryChange[] = [];
  let added = 0;
  let removed = 0;
  let kept = 0;
  for (const category of categories) {
    const before = keyed(older.findings.filter((finding) => finding.category === category));
    const after = keyed(newer.findings.filter((finding) => finding.category === category));
    if (before.size === 0 && after.size === 0) continue;
    const change: CategoryChange = { category, added: [], removed: [], kept: [] };
    for (const [key, finding] of after) (before.has(key) ? change.kept : change.added).push(finding);
    for (const [key, finding] of before) if (!after.has(key)) change.removed.push(finding);
    added += change.added.length;
    removed += change.removed.length;
    kept += change.kept.length;
    changes.push(change);
  }
  return { older, newer, changes, added, removed, kept };
}

export function sameFile(comparison: Comparison): boolean {
  return comparison.older.upload.sha256 === comparison.newer.upload.sha256;
}

export function compareLink(first: string, second: string): string {
  return `/compare?a=${encodeURIComponent(first)}&b=${encodeURIComponent(second)}`;
}
