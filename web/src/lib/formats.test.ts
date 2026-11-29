import { describe, expect, it } from "vitest";
import { acceptedText, advisedKinds, describedKinds, kindName, supportLabel, supportNote, waitText } from "./format";
import { apiQuery, pageLink, parseFormats, platformGroups, readMapSearch } from "./formats";

const published: Record<string, "full" | "metadata" | "unsupported"> = {
  apk: "full", xapk: "full", apks: "full", ipa: "full", jar: "full", war: "full", electron: "full", asar: "full",
  zip: "full", tar: "full", gzip: "full", xz: "full", elf: "full", appimage: "full", deb: "full", rpm: "full",
  pe: "full", macho: "full", pkg: "full",
  dotnet: "metadata", netbundle: "metadata",
  aab: "unsupported", "7z": "unsupported", dmg: "unsupported", msi: "unsupported", nsis: "unsupported", inno: "unsupported",
};

describe("the formats page", () => {
  it("has a name and something specific to say about every kind at its published level", () => {
    for (const [kind, support] of Object.entries(published)) {
      expect(kindName(kind), kind).not.toBe(kind.toUpperCase());
      const note = supportNote(kind, support);
      expect(note.length, kind).toBeGreaterThan(8);
      expect(note, kind).not.toBe("认得出这种文件，但目前还不能分析");
    }
  });

  it("describes exactly the kinds that can be analyzed and advises on exactly those that cannot", () => {
    const analyzed = Object.keys(published).filter((kind) => published[kind] !== "unsupported").sort();
    const declined = Object.keys(published).filter((kind) => published[kind] === "unsupported").sort();
    expect(describedKinds().sort()).toEqual(analyzed);
    expect(advisedKinds().sort()).toEqual(declined);
  });

  it("is honest about the limits of each level", () => {
    expect(supportLabel("metadata")).toBe("仅元数据");
    expect(supportNote("dotnet", "metadata")).toContain("不会反编译");
    expect(supportNote("ipa", "full")).toContain("加密包只能看元数据");
    expect(supportNote("pkg", "full")).toContain("不验证签名");
    expect(supportNote("apk", "unsupported")).toBe("认得出这种文件，但目前还不能分析");
  });
});

describe("parseFormats", () => {
  it("keeps well-formed rows and drops everything else", () => {
    const parsed = parseFormats({
      formats: [{ kind: "apk", support: "full" }, { kind: "dotnet", support: "metadata" }, { kind: "x", support: "magic" }, { kind: 5, support: "full" }, null, "apk"],
      max_upload_bytes: 1024,
    });
    expect(parsed).toEqual({ formats: [{ kind: "apk", support: "full" }, { kind: "dotnet", support: "metadata" }], maxUploadBytes: 1024, uploadTtlSeconds: 0 });
    expect(parseFormats(undefined)).toEqual({ formats: [], maxUploadBytes: 0, uploadTtlSeconds: 0 });
    expect(parseFormats({ formats: "all", upload_ttl_seconds: -5 })).toEqual({ formats: [], maxUploadBytes: 0, uploadTtlSeconds: 0 });
    expect(parseFormats({ upload_ttl_seconds: 21600 }).uploadTtlSeconds).toBe(21600);
  });
});

describe("acceptedText with many kinds", () => {
  it("summarizes by platform instead of listing twenty names", () => {
    const text = acceptedText(["apk", "elf", "pe", "macho", "zip", "deb", "ipa", "jar", "dotnet", "pkg"], 100 * 1024 * 1024);
    expect(text).toBe("支持 Android、iOS、Windows 程序、macOS 程序、Linux 程序 等 10 种格式，最大 100 MB");
  });
});

describe("waitText", () => {
  it("rounds to something a person would say and says nothing when there is no estimate", () => {
    expect(waitText(0)).toBe("");
    expect(waitText(-30)).toBe("");
    expect(waitText(Number.NaN)).toBe("");
    expect(waitText(30)).toBe("大约还要等 1 分钟");
    expect(waitText(120)).toBe("大约还要等 2 分钟");
    expect(waitText(1500)).toBe("大约还要等 25 分钟");
    expect(waitText(5400)).toBe("大约还要等 1.5 小时");
  });
});

describe("public map search", () => {
  it("accepts only what the page offers and trims the rest", () => {
    expect(readMapSearch({})).toEqual({ q: "", platform: "", after: "" });
    expect(readMapSearch({ q: "  level  ", platform: "android", after: `1700000000000.${"a".repeat(32)}` })).toEqual({
      q: "level",
      platform: "android",
      after: `1700000000000.${"a".repeat(32)}`,
    });
    expect(readMapSearch({ q: ["a", "b"], platform: "plan9", after: "../etc" })).toEqual({ q: "a", platform: "", after: "" });
    expect(Array.from(readMapSearch({ q: "字".repeat(200) }).q)).toHaveLength(64);
  });

  it("turns a platform into the kinds the API filters by", () => {
    expect(apiQuery({ q: "", platform: "", after: "" }, 24)).toBe("limit=24");
    expect(apiQuery({ q: "org.example", platform: "windows", after: "" }, 24)).toBe("limit=24&q=org.example&kind=pe%2Cdotnet%2Cnetbundle");
    expect(apiQuery({ q: "100%", platform: "", after: `5.${"b".repeat(32)}` }, 2)).toBe(`limit=2&q=100%25&after=5.${"b".repeat(32)}`);
  });

  it("keeps the search when moving between pages", () => {
    expect(pageLink({ q: "", platform: "", after: "x" }, "")).toBe("/maps");
    expect(pageLink({ q: "计算", platform: "android", after: "" }, `9.${"c".repeat(32)}`)).toBe(`/maps?q=%E8%AE%A1%E7%AE%97&platform=android&after=9.${"c".repeat(32)}`);
  });

  it("offers every kind that can be analyzed under exactly one platform", () => {
    const grouped = platformGroups.flatMap((group) => group.kinds);
    expect(new Set(grouped).size).toBe(grouped.length);
    const analyzable = Object.keys(published).filter((kind) => published[kind] !== "unsupported");
    expect([...grouped].sort()).toEqual(analyzable.sort());
  });
});
