import { ImageResponse } from "next/og";
import { initialOf, platformOf } from "@/lib/format";
import { countGroups } from "@/lib/live";
import { colorOfGroup, groupNames, groupOfCategory, layoutCategories, lineOfGroup } from "@/lib/map";
import { loadJob } from "@/lib/server-api";

export const size = { width: 1200, height: 630 };
export const contentType = "image/png";
export const alt = "一张公开的应用地图";

const mapWidth = 520;
const maxDots = 20;
const paper = "#F6F5F1";
const ink = "#111111";

function Legend({ color, text }: { color: string; text: string }) {
  return (
    <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
      <div style={{ width: 10, height: 10, borderRadius: 5, background: color }} />
      <span>{text}</span>
    </div>
  );
}

export default async function Image({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const job = await loadJob(id, false);
  const name = job?.overview?.app_name ?? "rea anything";
  const headline = job?.overview?.headline ?? "每个应用，都是一张地图。";
  const platform = job ? `${platformOf(job.upload.kind)} · 一张公开的应用地图` : "静态逆向 · 仅供学习";
  const findings = job?.findings.slice(0, maxDots) ?? [];
  const points = layoutCategories(findings.map((item) => item.category));
  const counts = countGroups(job?.findings ?? []);

  return new ImageResponse(
    (
      <div style={{ width: "100%", height: "100%", display: "flex", background: paper, color: ink }}>
        <div style={{ flex: 1, padding: 64, display: "flex", flexDirection: "column", justifyContent: "space-between" }}>
          <div style={{ display: "flex", alignItems: "center", gap: 6, fontSize: 28, fontWeight: 700 }}>
            <span>rea</span>
            <div style={{ width: 10, height: 10, borderRadius: 5, background: "#FF5B1F" }} />
          </div>
          <div style={{ display: "flex", flexDirection: "column", gap: 20 }}>
            <span style={{ fontSize: 18, color: "#6B6A66" }}>{platform}</span>
            <span style={{ fontSize: name.length > 8 ? 52 : 72, fontWeight: 700, lineHeight: 1.05 }}>{name}</span>
            <span style={{ fontSize: 26, lineHeight: 1.45, color: "#2B2B29" }}>{headline.length > 64 ? `${headline.slice(0, 63)}…` : headline}</span>
          </div>
          <div style={{ display: "flex", gap: 24, fontSize: 18, color: "#4A4A48" }}>
            <Legend color={ink} text={`${counts.own} ${groupNames.own}`} />
            <Legend color="#FF5B1F" text={`${counts.third} ${groupNames.third}`} />
            <Legend color="#8E8C85" text={`${counts.perm} ${groupNames.perm}`} />
            <Legend color="#B83A0E" text={`${counts.risk} 值得注意`} />
          </div>
        </div>
        <div style={{ width: mapWidth, height: size.height, display: "flex", position: "relative", background: "#FFFFFF", borderLeft: "1px solid #E6E4DC" }}>
          <svg width={mapWidth} height={size.height} viewBox={`0 0 ${mapWidth} ${size.height}`} style={{ position: "absolute", left: 0, top: 0 }}>
            {findings.map((item, index) => {
              const point = points[index];
              if (!point) return null;
              const group = groupOfCategory(item.category);
              const x = (point.x / 100) * mapWidth;
              const y = (point.y / 100) * size.height;
              return (
                <g key={item.seq}>
                  <line x1={mapWidth / 2} y1={size.height / 2} x2={x} y2={y} stroke={lineOfGroup(group)} strokeWidth="2" />
                  <circle cx={x} cy={y} r="9" fill={colorOfGroup(group)} />
                </g>
              );
            })}
          </svg>
          <div
            style={{
              position: "absolute",
              left: mapWidth / 2 - 60,
              top: size.height / 2 - 60,
              width: 120,
              height: 120,
              borderRadius: 32,
              background: ink,
              color: paper,
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              fontSize: 44,
              fontWeight: 700,
            }}
          >
            {initialOf(name)}
          </div>
        </div>
      </div>
    ),
    size,
  );
}
