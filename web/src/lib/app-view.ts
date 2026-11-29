import type { Listing } from "./types";

function buildNumber(release: Listing): number {
  const text = release.build ?? "";
  return /^\d{1,12}$/.test(text) ? Number(text) : -1;
}

function finishedAt(release: Listing): number {
  const at = Date.parse(release.finished_at ?? release.created_at);
  return Number.isFinite(at) ? at : 0;
}

export function orderReleases(releases: readonly Listing[]): Listing[] {
  return [...releases].sort((a, b) => buildNumber(b) - buildNumber(a) || finishedAt(b) - finishedAt(a) || (a.id < b.id ? -1 : 1));
}

export function versionName(release: Listing): string {
  return release.version ? `v${release.version}` : "没有写版本";
}

export function releaseLabel(release: Listing, ordered: readonly Listing[]): string {
  const same = ordered.filter((other) => versionName(other) === versionName(release) && (other.build ?? "") === (release.build ?? ""));
  if (same.length < 2) return versionName(release);
  const byTime = [...same].sort((a, b) => finishedAt(a) - finishedAt(b) || (a.id < b.id ? -1 : 1));
  return `${versionName(release)} · 第 ${byTime.findIndex((other) => other.id === release.id) + 1} 次分析`;
}

export interface Picked {
  ordered: Listing[];
  selected: Listing;
  against: Listing | undefined;
  older: Listing | undefined;
  newer: Listing | undefined;
  sameVersion: boolean;
}

export function pickReleases(releases: readonly Listing[], wanted: string, wantedAgainst: string): Picked | undefined {
  const ordered = orderReleases(releases);
  const first = ordered[0];
  if (first === undefined) return undefined;
  const selected = ordered.find((release) => release.id === wanted) ?? first;
  const position = ordered.indexOf(selected);
  const differs = (other: Listing): boolean => versionName(other) !== versionName(selected) || (other.build ?? "") !== (selected.build ?? "");
  const against =
    ordered.find((release) => release.id === wantedAgainst && release.id !== selected.id) ??
    ordered.slice(position + 1).find(differs) ??
    ordered.slice(0, position).reverse().find(differs) ??
    ordered[position + 1] ??
    ordered[position - 1];
  if (against === undefined) return { ordered, selected, against, older: undefined, newer: undefined, sameVersion: false };
  const selectedIsNewer = position < ordered.indexOf(against);
  return {
    ordered,
    selected,
    against,
    older: selectedIsNewer ? against : selected,
    newer: selectedIsNewer ? selected : against,
    sameVersion: versionName(selected) === versionName(against) && (selected.build ?? "") === (against.build ?? ""),
  };
}
