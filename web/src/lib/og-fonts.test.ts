import { describe, expect, it } from "vitest";
import { cssUrl, fontUrlIn, glyphsOf } from "./og-fonts";

describe("glyphsOf", () => {
  it("keeps each visible rune once, in a stable order", () => {
    expect(glyphsOf(["地图 map", "图 a"])).toBe([..."地图mapa"].filter((rune, index, all) => all.indexOf(rune) === index).sort().join(""));
  });

  it("is empty when there is nothing to draw", () => {
    expect(glyphsOf(["  ", ""])).toBe("");
  });
});

describe("cssUrl", () => {
  it("asks Google Fonts for only the given glyphs at one weight", () => {
    const url = new URL(cssUrl("Noto Sans SC", 500, "地图"));
    expect(url.origin).toBe("https://fonts.googleapis.com");
    expect(url.searchParams.get("family")).toBe("Noto Sans SC:wght@500");
    expect(url.searchParams.get("text")).toBe("地图");
  });
});

describe("fontUrlIn", () => {
  it("takes a TrueType source from gstatic", () => {
    const css = "@font-face { src: url(https://fonts.gstatic.com/l/font?kit=abc&v=v41) format('truetype'); }";
    expect(fontUrlIn(css)).toBe("https://fonts.gstatic.com/l/font?kit=abc&v=v41");
  });

  it("ignores woff2 and other hosts", () => {
    expect(fontUrlIn("src: url(https://fonts.gstatic.com/a.woff2) format('woff2');")).toBeUndefined();
    expect(fontUrlIn("src: url(https://example.com/a.ttf) format('truetype');")).toBeUndefined();
  });
});
