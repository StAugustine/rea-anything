import { ImageResponse } from "next/og";
import { brandColors } from "@/lib/brand-mark";
import { platformOf } from "@/lib/format";
import { cardFamilies, cardFonts } from "@/lib/og-fonts";
import { XrayFigure, calloutsOf, shortened, structureOf, xrayTexts } from "@/lib/og-xray";
import { loadJob } from "@/lib/server-api";
import { storyOf } from "@/lib/story";

export const size = { width: 1200, height: 630 };
export const contentType = "image/png";
export const alt = "一张公开的应用 X 光片";

const mostHeadlineRunes = 50;
const mostNameRunes = 24;
const nameColumn = 520;
const brand = "rea";
const film = "X 光片";
const fallbackName = "rea anything";
const fallbackHeadline = "应用 X 光机：拖进一个安装包，看穿它由什么组成。";
const promise = "静态逆向 · 只读，不运行";

function nameSize(name: string): number {
  const units = [...name].reduce((sum, rune) => sum + (/[\u0000-ɏ]/.test(rune) ? 0.58 : 1), 0);
  return Math.max(40, Math.min(120, Math.floor(nameColumn / Math.max(units, 1))));
}

export default async function Image({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const job = await loadJob(id, false);
  const name = shortened(job?.overview?.app_name ?? fallbackName, mostNameRunes);
  const story = job ? storyOf(job) : undefined;
  const headline = shortened(story?.headline ?? job?.overview?.headline ?? fallbackHeadline, mostHeadlineRunes);
  const secrets = story?.secrets?.length ?? 0;
  const findings = job?.findings ?? [];
  const kind = job?.upload.kind ?? "";
  const platform = kind ? platformOf(kind) : "";
  const kindLabel = kind.toUpperCase();
  const tally = secrets > 0 ? `${secrets} 件它没告诉你的事` : findings.length > 0 ? `${findings.length} 处发现` : "";
  const structure = structureOf(kind);
  const callouts = calloutsOf(findings, job?.endpoints ?? []);
  const figure = xrayTexts(structure, callouts);
  const fonts = await cardFonts({ sans: [brand, film, name, headline, platform, tally, promise, ...figure.sans], mono: [kindLabel, ...figure.mono] });
  const named = nameSize(name);

  return new ImageResponse(
    (
      <div style={{ position: "relative", width: "100%", height: "100%", display: "flex", background: brandColors.background, color: brandColors.text, fontFamily: cardFamilies.sans }}>
        <XrayFigure structure={structure} callouts={callouts} left={600} />
        <div style={{ position: "absolute", left: 0, top: 0, width: 620, height: size.height, padding: "60px 0 64px 72px", display: "flex", flexDirection: "column", justifyContent: "space-between" }}>
          <div style={{ display: "flex", alignItems: "center", gap: 18 }}>
            <div style={{ display: "flex", alignItems: "flex-end", gap: 5 }}>
              <span style={{ fontSize: 52, fontWeight: 500, lineHeight: 0.9, letterSpacing: -2.5 }}>{brand}</span>
              <div style={{ width: 10, height: 10, borderRadius: 5, background: brandColors.accent, marginBottom: 3 }} />
            </div>
            <div style={{ width: 1, height: 26, background: "#333331" }} />
            <span style={{ fontSize: 20, color: brandColors.accent, letterSpacing: 1 }}>{film}</span>
          </div>
          <div style={{ display: "flex", flexDirection: "column", gap: 18 }}>
            {platform ? (
              <div style={{ display: "flex", alignItems: "center", gap: 10, fontSize: 17, color: brandColors.note }}>
                <span>{platform}</span>
                <span style={{ fontFamily: cardFamilies.mono, fontSize: 15 }}>{kindLabel}</span>
              </div>
            ) : null}
            <span style={{ maxWidth: nameColumn, fontSize: named, fontWeight: 500, lineHeight: named >= 80 ? 1.3 : 1.15, letterSpacing: -named * 0.03 }}>{name}</span>
            <span style={{ maxWidth: 480, fontSize: 23, lineHeight: 1.5, color: brandColors.note }}>{headline}</span>
          </div>
          <div style={{ display: "flex", alignItems: "center", gap: 20, fontSize: 16, color: brandColors.note, minHeight: 22 }}>
            {tally ? <span style={{ color: secrets > 0 ? brandColors.accent : brandColors.text }}>{tally}</span> : null}
            {tally ? <div style={{ width: 1, height: 14, background: "#333331" }} /> : null}
            <span>{promise}</span>
          </div>
        </div>
      </div>
    ),
    { ...size, fonts },
  );
}
