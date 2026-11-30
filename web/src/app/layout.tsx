import type { Metadata, Viewport } from "next";
import { Inter, JetBrains_Mono, Noto_Sans_SC } from "next/font/google";
import type { ReactNode } from "react";
import { SiteNotice, noticeBootScript } from "@/components/SiteNotice";
import "./globals.css";

const inter = Inter({ subsets: ["latin"], variable: "--font-inter", display: "swap" });
const mono = JetBrains_Mono({ subsets: ["latin"], variable: "--font-mono-face", display: "swap", weight: ["400", "500"] });
const noto = Noto_Sans_SC({ variable: "--font-noto", display: "swap", weight: ["400", "500", "700"], preload: false });

const siteUrl = process.env.SITE_URL ?? "http://localhost:3000";

export const metadata: Metadata = {
  metadataBase: new URL(siteUrl),
  title: { default: "rea anything · 在线跑 rea，给 App 照 X 光", template: "%s · rea anything" },
  description: "拖入安装包，DeepSeek Harness + Ghidra + JADX 断网静态分析，外联、权限、源码一眼看穿。",
};

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  themeColor: "#070707",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="zh-CN" className={`${inter.variable} ${mono.variable} ${noto.variable}`} suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: noticeBootScript }} />
      </head>
      <body>
        <SiteNotice />
        {children}
      </body>
    </html>
  );
}
