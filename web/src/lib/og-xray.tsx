import { brandColors } from "@/lib/brand-mark";
import { clusterOf, isCategory } from "@/lib/clusters";
import { cardFamilies } from "@/lib/og-fonts";
import type { Endpoint, Finding } from "@/lib/types";

export const xrayWidth = 600;
export const xrayHeight = 630;
export const notableColor = "#F5B83D";

export type Structure = { header: string; code: string; side: string; wide: string; small: readonly [string, string, string] };
export type Slot = "permission" | "outbound" | "notable" | "native" | "signature";
export type Callout = { slot: Slot; text: string };

type Box = { x: number; y: number; width: number; height: number };
type Point = { x: number; y: number };

const icon = { x: 50, y: 165, size: 300, radius: 70 };
const header: Box = { x: 78, y: 193, width: 244, height: 40 };
const code: Box = { x: 78, y: 245, width: 150, height: 92 };
const side: Box = { x: 240, y: 245, width: 82, height: 92 };
const wide: Box = { x: 78, y: 349, width: 244, height: 40 };
const small: readonly Box[] = [78, 163, 248].map((x) => ({ x, y: 401, width: 74, height: 36 }));
const scanY = 300;
const leaderEnd = 392;
const labelX = 402;
const codeLines = [112, 84, 104, 68];
const sideSquares: readonly Point[] = [
  { x: 0, y: 0 },
  { x: 22, y: 0 },
  { x: 44, y: 0 },
];
const brackets = "M30 165V145H50M350 145H370V165M370 465V485H350M50 485H30V465";
const mostCalloutRunes = 12;

const anchors: Record<Slot, Point> = {
  permission: { x: 300, y: 213 },
  outbound: { x: 204, y: 280 },
  notable: { x: 176, y: 321 },
  native: { x: 300, y: 369 },
  signature: { x: 312, y: 419 },
};

const tones: Record<Slot, string> = {
  permission: brandColors.text,
  outbound: brandColors.accent,
  notable: notableColor,
  native: brandColors.note,
  signature: brandColors.note,
};

const android: Structure = { header: "AndroidManifest.xml", code: "classes.dex", side: "res/", wide: "lib/arm64-v8a", small: ["assets", "META-INF", "certs"] };
const appleBundle: Structure = { header: "Info.plist", code: "Mach-O", side: "Frameworks", wide: "PlugIns", small: ["_CodeSig", "Assets", "lproj"] };
const macho: Structure = { header: "mach_header", code: "__TEXT", side: "__DATA", wide: "__LINKEDIT", small: ["LC_*", "symtab", "codesig"] };
const elf: Structure = { header: "ELF header", code: ".text", side: ".rodata", wide: ".dynamic", small: [".data", ".bss", ".symtab"] };
const linuxPackage: Structure = { header: "control", code: "data.tar", side: "usr/", wide: "scripts", small: ["md5sums", "conffile", "docs"] };
const windows: Structure = { header: "PE header", code: ".text", side: ".rdata", wide: ".rsrc", small: [".data", "imports", "certs"] };
const dotnet: Structure = { header: "CLI header", code: "IL", side: "#Strings", wide: "resources", small: ["#Blob", "#GUID", "certs"] };
const java: Structure = { header: "MANIFEST.MF", code: "classes/", side: "META-INF", wide: "resources", small: ["lib/", "services", "certs"] };
const electron: Structure = { header: "package.json", code: "main.js", side: "renderer", wide: "node_modules", small: ["preload", "assets", "app.asar"] };
const generic: Structure = { header: "header", code: "code", side: "data", wide: "resources", small: ["assets", "meta", "certs"] };

const structures: Record<string, Structure> = {
  apk: android,
  aab: android,
  xapk: android,
  apks: android,
  ipa: appleBundle,
  dmg: appleBundle,
  pkg: appleBundle,
  macho,
  elf,
  appimage: elf,
  deb: linuxPackage,
  rpm: linuxPackage,
  pe: windows,
  msi: windows,
  nsis: windows,
  inno: windows,
  dotnet,
  netbundle: dotnet,
  jar: java,
  war: java,
  electron,
  asar: electron,
};

export const siteStructure = android;

export const siteCallouts: readonly Callout[] = [
  { slot: "permission", text: "权限声明" },
  { slot: "outbound", text: "出网地址" },
  { slot: "native", text: "原生代码" },
  { slot: "signature", text: "签名证书" },
];

export function structureOf(kind: string): Structure {
  return structures[kind] ?? generic;
}

export function shortened(value: string, most: number): string {
  const runes = [...value];
  return runes.length > most ? `${runes.slice(0, most - 1).join("")}…` : value;
}

type Labeled = Pick<Finding, "category" | "label">;

function firstLabel(findings: readonly Labeled[], matches: (category: string) => boolean): string | undefined {
  return findings.find((finding) => matches(finding.category))?.label;
}

function isOutbound(category: string): boolean {
  return isCategory(category) && clusterOf(category).trio === "out";
}

function isNotable(category: string): boolean {
  return isCategory(category) && clusterOf(category).notable;
}

export function calloutsOf(findings: readonly Labeled[], endpoints: readonly Pick<Endpoint, "host">[]): Callout[] {
  const outbound = endpoints.length > 0 ? `${endpoints.length} 个出网地址` : firstLabel(findings, isOutbound);
  const picked: [Slot, string | undefined][] = [
    ["permission", firstLabel(findings, (category) => category === "permission")],
    ["outbound", outbound],
    ["notable", firstLabel(findings, isNotable)],
    ["signature", firstLabel(findings, (category) => category === "signature")],
  ];
  return picked.flatMap(([slot, text]) => (text ? [{ slot, text: shortened(text, mostCalloutRunes) }] : []));
}

export function xrayTexts(structure: Structure, callouts: readonly Callout[]): { sans: string[]; mono: string[] } {
  return {
    sans: callouts.map((callout) => callout.text),
    mono: [structure.header, structure.code, structure.side, structure.wide, ...structure.small],
  };
}

function boxPath(box: Box): string {
  const r = 8;
  const { x, y, width, height } = box;
  return `M${x + r} ${y}H${x + width - r}Q${x + width} ${y} ${x + width} ${y + r}V${y + height - r}Q${x + width} ${y + height} ${x + width - r} ${y + height}H${x + r}Q${x} ${y + height} ${x} ${y + height - r}V${y + r}Q${x} ${y} ${x + r} ${y}Z`;
}

function BoxLabel({ box, text, opacity }: { box: Box; text: string; opacity: number }) {
  return (
    <div
      style={{
        position: "absolute",
        left: box.x + 12,
        top: box.y + (box.height > 60 ? 12 : box.height / 2 - 8),
        display: "flex",
        fontFamily: cardFamilies.mono,
        fontSize: 11,
        lineHeight: "16px",
        color: `rgba(242, 242, 240, ${opacity})`,
        whiteSpace: "nowrap",
      }}
    >
      {text}
    </div>
  );
}

export function XrayFigure({ structure, callouts, left }: { structure: Structure; callouts: readonly Callout[]; left: number }) {
  const smallLabels = structure.small;
  return (
    <div style={{ position: "absolute", left, top: 0, width: xrayWidth, height: xrayHeight, display: "flex" }}>
      <div
        style={{
          position: "absolute",
          left: 30,
          top: scanY - 60,
          width: 340,
          height: 60,
          backgroundImage: "linear-gradient(180deg, rgba(255, 91, 31, 0) 0%, rgba(255, 91, 31, 0.22) 100%)",
        }}
      />
      <svg width={xrayWidth} height={xrayHeight} viewBox={`0 0 ${xrayWidth} ${xrayHeight}`} style={{ position: "absolute", left: 0, top: 0 }}>
        <path d={brackets} fill="none" stroke={brandColors.text} strokeWidth="1.5" opacity="0.35" />
        <rect x={icon.x} y={icon.y} width={icon.size} height={icon.size} rx={icon.radius} fill="none" stroke={brandColors.text} strokeWidth="1.5" opacity="0.55" />
        <path d={boxPath(header)} fill={brandColors.text} fillOpacity="0.04" stroke={brandColors.text} strokeOpacity="0.9" strokeWidth="1" />
        <path d={`${boxPath(code)}${boxPath(side)}`} fill={brandColors.text} fillOpacity="0.03" stroke={brandColors.text} strokeOpacity="0.7" strokeWidth="1" />
        <path d={codeLines.map((length, index) => `M${code.x + 14} ${code.y + 37 + index * 13}H${code.x + 14 + length}`).join("")} stroke={brandColors.text} strokeOpacity="0.35" strokeWidth="1" />
        <path
          d={sideSquares.map((square) => `M${side.x + 12 + square.x} ${side.y + 44 + square.y}h16v16h-16Z`).join("")}
          fill="none"
          stroke={brandColors.text}
          strokeOpacity="0.45"
          strokeWidth="1"
        />
        <path d={[wide, ...small].map(boxPath).join("")} fill="none" stroke={brandColors.text} strokeOpacity="0.28" strokeWidth="1" />
        <path d={`M18 ${scanY}H382`} stroke={brandColors.accent} strokeWidth="1.5" />
        <path d={`M18 ${scanY - 6}L26 ${scanY}L18 ${scanY + 6}ZM382 ${scanY - 6}L374 ${scanY}L382 ${scanY + 6}Z`} fill={brandColors.accent} />
        {callouts.map((callout) => {
          const anchor = anchors[callout.slot];
          const quiet = anchor.y > scanY + 40;
          return (
            <g key={callout.slot}>
              <path d={`M${anchor.x} ${anchor.y}H${leaderEnd}`} stroke={tones[callout.slot]} strokeWidth="1" strokeDasharray="2 3" opacity={quiet ? "0.6" : "1"} />
              <circle cx={anchor.x} cy={anchor.y} r="3" fill={tones[callout.slot]} />
              {callout.slot === "notable" ? <circle cx={anchor.x} cy={anchor.y} r="9" fill="none" stroke={notableColor} strokeWidth="1.5" /> : null}
            </g>
          );
        })}
      </svg>
      <BoxLabel box={header} text={structure.header} opacity={0.9} />
      <BoxLabel box={code} text={structure.code} opacity={0.75} />
      <BoxLabel box={side} text={structure.side} opacity={0.75} />
      <BoxLabel box={wide} text={structure.wide} opacity={0.35} />
      {small.map((box, index) => (
        <BoxLabel key={box.x} box={{ ...box, x: box.x - 2 }} text={smallLabels[index] ?? ""} opacity={0.35} />
      ))}
      {callouts.map((callout) => (
        <div
          key={callout.slot}
          style={{
            position: "absolute",
            left: labelX,
            top: anchors[callout.slot].y - 10,
            display: "flex",
            fontSize: 14,
            lineHeight: "20px",
            color: tones[callout.slot],
            whiteSpace: "nowrap",
          }}
        >
          {callout.text}
        </div>
      ))}
    </div>
  );
}
