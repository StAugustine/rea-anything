const heading = /^#{1,6}\s+(.*)$/;
const bullet = /^\s*(?:[-*]|\d+[.)])\s+(.*)$/;
const gapsHeading = /局限|没覆盖|未覆盖|limitations?/i;
const mostGaps = 6;
const mostRunes = 220;

function plain(text: string): string {
  const cleaned = text
    .replace(/!?\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/\*\*/g, "")
    .replace(/`/g, "")
    .trim();
  const runes = [...cleaned];
  return runes.length > mostRunes ? `${runes.slice(0, mostRunes).join("")}…` : cleaned;
}

export function reportSections(report: string | undefined): string[] {
  if (!report) return [];
  const names: string[] = [];
  for (const line of report.split("\n")) {
    const found = heading.exec(line);
    const name = found?.[1] === undefined ? "" : plain(found[1]);
    if (name !== "" && !name.startsWith("分析报告")) names.push(name);
  }
  return names;
}

export function reportGaps(report: string | undefined): string[] {
  if (!report) return [];
  const gaps: string[] = [];
  let inside = false;
  for (const line of report.split("\n")) {
    const found = heading.exec(line);
    if (found) {
      inside = gapsHeading.test(found[1] ?? "");
      continue;
    }
    if (!inside) continue;
    const item = bullet.exec(line)?.[1];
    if (item === undefined) continue;
    const text = plain(item);
    if (text !== "" && gaps.length < mostGaps) gaps.push(text);
  }
  return gaps;
}

export function isoDay(iso: string | undefined): string {
  if (!iso) return "";
  const at = Date.parse(iso);
  return Number.isNaN(at) ? "" : new Date(at).toISOString().slice(0, 10);
}

const staticOnly = /静态/;
const notRun = /未运行|没有运行|不运行/;

export function saysStaticOnly(gaps: readonly string[]): boolean {
  return gaps.some((gap) => staticOnly.test(gap) && notRun.test(gap));
}
