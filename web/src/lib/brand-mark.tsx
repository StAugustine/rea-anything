export const brandColors = {
  background: "#070707",
  panel: "#0E0E0D",
  border: "#262624",
  text: "#F2F2F0",
  soft: "#B4B4B0",
  note: "#9A9A96",
  accent: "#FF5B1F",
};

export function BrandMark({ size }: { size: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 32 32">
      <rect width="32" height="32" rx="7" fill={brandColors.background} />
      <path d="M10.5 24V12.5M10.5 17c1.3-3 3.7-4.5 7-4.5" fill="none" stroke={brandColors.text} strokeWidth="3.6" strokeLinecap="round" strokeLinejoin="round" />
      <circle cx="22.5" cy="22" r="2.8" fill={brandColors.accent} />
    </svg>
  );
}
