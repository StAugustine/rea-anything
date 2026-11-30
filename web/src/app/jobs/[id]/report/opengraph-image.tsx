import { ImageResponse } from "next/og";
import { countTrios, type Trio } from "@/lib/clusters";
import { initialOf, platformOf } from "@/lib/format";
import { layoutOrbit, orbitBounds } from "@/lib/orbit-layout";
import { cardFonts } from "@/lib/og-fonts";
import { loadJob } from "@/lib/server-api";

export const size = { width: 1200, height: 630 };
export const contentType = "image/png";
export const alt = "一张公开的应用地图";

const mapWidth = 520;
const mapPadding = 28;
const background = "#070707";
const panel = "#0E0E0D";
const border = "#262624";
const text = "#F2F2F0";
const soft = "#B4B4B0";
const note = "#9A9A96";
const accent = "#FF5B1F";
const notable = "#F5B83D";
const colors: Record<Trio, string> = { own: text, out: accent, perm: "#8E8C85" };
const mostHeadlineRunes = 64;
const mostNameRunes = 28;
const fixedText = "rea 0123456789 自己的 连出去的 权限与签名 其中 处值得注意";

function Legend({ color, label }: { color: string; label: string }) {
  return (
    <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
      <div style={{ width: 10, height: 10, borderRadius: 5, background: color }} />
      <span>{label}</span>
    </div>
  );
}

function shortened(value: string, most: number): string {
  const runes = [...value];
  return runes.length > most ? `${runes.slice(0, most - 1).join("")}…` : value;
}

function nameSize(name: string): number {
  const runes = [...name].length;
  if (runes <= 8) return 72;
  return runes <= 16 ? 52 : 40;
}

export default async function Image({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const job = await loadJob(id, false);
  const name = shortened(job?.overview?.app_name ?? "rea anything", mostNameRunes);
  const headline = job?.overview?.headline ?? "每个应用，都是一张地图。";
  const eyebrow = job ? `${platformOf(job.upload.kind)} · 一张公开的应用地图` : "静态逆向 · 只读，不运行";
  const findings = job?.findings ?? [];
  const counts = countTrios(findings);
  const layout = layoutOrbit(findings.map((item) => ({ category: item.category, observed: item.confidence === "observed" })));
  const view = orbitBounds(layout, 14);
  const scale = Math.min((mapWidth - mapPadding * 2) / view.width, (size.height - mapPadding * 2) / view.height);
  const drawnWidth = Math.round(view.width * scale);
  const drawnHeight = Math.round(view.height * scale);
  const corner = Math.round(26 * scale);
  const shownHeadline = shortened(headline, mostHeadlineRunes);
  const fonts = await cardFonts([fixedText, name, shownHeadline, eyebrow, initialOf(name)]);

  return new ImageResponse(
    (
      <div style={{ width: "100%", height: "100%", display: "flex", background, color: text }}>
        <div style={{ flex: 1, padding: 64, display: "flex", flexDirection: "column", justifyContent: "space-between" }}>
          <div style={{ display: "flex", alignItems: "center", gap: 6, fontSize: 28, fontWeight: 700 }}>
            <span>rea</span>
            <div style={{ width: 10, height: 10, borderRadius: 5, background: accent }} />
          </div>
          <div style={{ display: "flex", flexDirection: "column", gap: 20 }}>
            <span style={{ fontSize: 20, color: note }}>{eyebrow}</span>
            <span style={{ fontSize: nameSize(name), fontWeight: 700, lineHeight: 1.1 }}>{name}</span>
            <span style={{ fontSize: 26, lineHeight: 1.45, color: soft }}>{shownHeadline}</span>
          </div>
          <div style={{ display: "flex", flexWrap: "wrap", columnGap: 20, rowGap: 8, fontSize: 19, color: soft, minHeight: 28 }}>
            {findings.length > 0 ? <Legend color={colors.own} label={`${counts.own} 自己的`} /> : null}
            {findings.length > 0 ? <Legend color={colors.out} label={`${counts.out} 连出去的`} /> : null}
            {findings.length > 0 ? <Legend color={colors.perm} label={`${counts.perm} 权限与签名`} /> : null}
            {counts.notable > 0 ? (
              <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
                <div style={{ width: 14, height: 14, borderRadius: 7, border: `2px solid ${notable}` }} />
                <span>其中 {counts.notable} 处值得注意</span>
              </div>
            ) : null}
          </div>
        </div>
        <div style={{ width: mapWidth, height: size.height, display: "flex", alignItems: "center", justifyContent: "center", background: panel, borderLeft: `1px solid ${border}` }}>
          <div style={{ display: "flex", position: "relative", width: drawnWidth, height: drawnHeight }}>
            <svg width={drawnWidth} height={drawnHeight} viewBox={`${view.x} ${view.y} ${view.width} ${view.height}`} style={{ position: "absolute", left: 0, top: 0 }}>
              <ellipse cx={layout.width / 2} cy={layout.height / 2} rx={layout.hubRing.rx} ry={layout.hubRing.ry} fill="none" stroke={border} strokeWidth="2" strokeDasharray="4 8" />
              {layout.hubs.map((hub) => (
                <path key={hub.category} d={hub.path} fill="none" stroke={colors[hub.trio]} strokeWidth="2" opacity="0.5" />
              ))}
              {layout.nodes.map((node) => (
                <path key={node.index} d={node.path} fill="none" stroke={colors[node.trio]} strokeWidth="2" opacity="0.5" strokeDasharray={node.observed ? undefined : "5 6"} />
              ))}
              {layout.hubs.map((hub) => (
                <circle key={hub.category} cx={hub.x} cy={hub.y} r="6" fill={colors[hub.trio]} opacity="0.7" />
              ))}
              {layout.nodes.map((node) => (
                <g key={node.index}>
                  {node.notable ? <circle cx={node.x} cy={node.y} r="15" fill="none" stroke={notable} strokeWidth="2.5" /> : null}
                  <circle cx={node.x} cy={node.y} r="9" fill={node.observed ? colors[node.trio] : panel} stroke={colors[node.trio]} strokeWidth="3" strokeDasharray={node.observed ? undefined : "4 4"} />
                </g>
              ))}
              <rect x={layout.center.x} y={layout.center.y} width={layout.center.width} height={layout.center.height} rx="26" fill={text} />
            </svg>
            <div
              style={{
                position: "absolute",
                left: Math.round((layout.center.x - view.x) * scale),
                top: Math.round((layout.center.y - view.y) * scale),
                width: Math.round(layout.center.width * scale),
                height: Math.round(layout.center.height * scale),
                borderRadius: corner,
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
                color: background,
                fontSize: Math.round(40 * scale),
                fontWeight: 700,
              }}
            >
              {initialOf(name)}
            </div>
          </div>
        </div>
      </div>
    ),
    { ...size, fonts },
  );
}
