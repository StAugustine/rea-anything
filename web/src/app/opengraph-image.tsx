import { ImageResponse } from "next/og";
import { brandColors } from "@/lib/brand-mark";
import { cardFamilies, cardFonts } from "@/lib/og-fonts";
import { XrayFigure, siteCallouts, siteStructure, xrayTexts } from "@/lib/og-xray";

export const size = { width: 1200, height: 630 };
export const contentType = "image/png";
export const alt = "rea · 应用 X 光机：拖进一个安装包，看穿它由什么组成、连到哪里、要了哪些权限";

const brand = "rea";
const eyebrow = "rea + dsh · 静态逆向";
const headline = "应用 X 光机";
const tagline = "拖进一个安装包，看穿它由什么组成、连到哪里、要了哪些权限。";
const promise = "只读，不运行";
const kinds = "APK  IPA  EXE  DMG  DEB  JAR  ASAR";

export default async function Image() {
  const figure = xrayTexts(siteStructure, siteCallouts);
  const fonts = await cardFonts({ sans: [brand, eyebrow, headline, tagline, promise, ...figure.sans], mono: [kinds, ...figure.mono] });
  return new ImageResponse(
    (
      <div style={{ position: "relative", width: "100%", height: "100%", display: "flex", background: brandColors.background, color: brandColors.text, fontFamily: cardFamilies.sans }}>
        <XrayFigure structure={siteStructure} callouts={siteCallouts} left={600} />
        <div style={{ position: "absolute", left: 0, top: 0, width: 620, height: size.height, padding: "64px 0 64px 72px", display: "flex", flexDirection: "column", justifyContent: "space-between" }}>
          <div style={{ display: "flex", alignItems: "center", gap: 12, fontSize: 20, color: brandColors.accent, letterSpacing: 1 }}>
            <div style={{ width: 24, height: 2, background: brandColors.accent }} />
            <span>{eyebrow}</span>
          </div>
          <div style={{ display: "flex", flexDirection: "column" }}>
            <div style={{ display: "flex", alignItems: "flex-end", gap: 10 }}>
              <span style={{ fontSize: 184, fontWeight: 500, lineHeight: 0.86, letterSpacing: -10 }}>{brand}</span>
              <div style={{ width: 26, height: 26, borderRadius: 13, background: brandColors.accent, marginBottom: 6 }} />
            </div>
            <span style={{ marginTop: 34, fontSize: 56, fontWeight: 500, lineHeight: 1.1, letterSpacing: -1 }}>{headline}</span>
            <span style={{ marginTop: 18, maxWidth: 470, fontSize: 22, lineHeight: 1.5, color: brandColors.note }}>{tagline}</span>
          </div>
          <div style={{ display: "flex", alignItems: "center", gap: 20, fontSize: 16, color: brandColors.note }}>
            <span style={{ color: brandColors.text }}>{promise}</span>
            <div style={{ width: 1, height: 14, background: "#333331" }} />
            <span style={{ fontFamily: cardFamilies.mono, whiteSpace: "pre" }}>{kinds}</span>
          </div>
        </div>
      </div>
    ),
    { ...size, fonts },
  );
}
