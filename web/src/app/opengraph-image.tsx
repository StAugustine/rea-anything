import { ImageResponse } from "next/og";
import { BrandMark, brandColors } from "@/lib/brand-mark";
import { cardFonts } from "@/lib/og-fonts";

export const size = { width: 1200, height: 630 };
export const contentType = "image/png";
export const alt = "rea anything：拖进来一个应用，看它由什么组成、连到哪里、要了哪些权限";

const facts = ["Android", "iOS", "Windows", "macOS", "Linux", "Java", "Electron"];
const brand = "rea anything";
const headline = "每个应用，都是一张地图。";
const tagline = "拖进来一个安装包，看它由什么组成、连到哪里、要了哪些权限。只读，不运行。";
const factLine = facts.join(" · ");

export default async function Image() {
  const fonts = await cardFonts([brand, headline, tagline, factLine]);
  return new ImageResponse(
    (
      <div style={{ width: "100%", height: "100%", display: "flex", flexDirection: "column", justifyContent: "space-between", padding: 72, background: brandColors.background, color: brandColors.text }}>
        <div style={{ display: "flex", alignItems: "center", gap: 18, fontSize: 34, fontWeight: 700 }}>
          <BrandMark size={56} />
          <span>{brand}</span>
        </div>
        <div style={{ display: "flex", flexDirection: "column", gap: 24 }}>
          <span style={{ fontSize: 76, fontWeight: 700, lineHeight: 1.1 }}>{headline}</span>
          <span style={{ fontSize: 30, lineHeight: 1.45, color: brandColors.soft }}>{tagline}</span>
        </div>
        <div style={{ display: "flex", alignItems: "center", gap: 14, fontSize: 22, color: brandColors.note }}>
          <div style={{ width: 12, height: 12, borderRadius: 6, background: brandColors.accent }} />
          <span>{factLine}</span>
        </div>
      </div>
    ),
    { ...size, fonts },
  );
}
