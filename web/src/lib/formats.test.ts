import { describe, expect, it } from "vitest";
import { acceptedText, advisedKinds, describedKinds, kindName, supportLabel, supportNote, waitText } from "./format";
import { apiQuery, appsQuery, conditions, facetQuery, isFiltered, mapsLink, pageLink, parseFormats, platformCounts, platformGroups, readMapSearch, toggled, type MapSearch } from "./formats";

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
  const blank: MapSearch = { q: "", origin: "", platform: "", has: [], by: "job", after: "" };

  it("accepts only what the page offers and trims the rest", () => {
    expect(readMapSearch({})).toEqual(blank);
    expect(readMapSearch({ q: "  level  ", platform: "android", after: `1700000000000.${"a".repeat(32)}`, origin: " Level#onCreate ", has: "observed,network,nonsense" })).toEqual({
      q: "level",
      origin: "Level#onCreate",
      platform: "android",
      has: ["network", "observed"],
      by: "job",
      after: `1700000000000.${"a".repeat(32)}`,
    });
    expect(readMapSearch({ q: ["a", "b"], platform: "plan9", after: "../etc", by: "everything", has: "<script>" })).toEqual({ ...blank, q: "a" });
    expect(Array.from(readMapSearch({ q: "字".repeat(200) }).q)).toHaveLength(64);
    expect(Array.from(readMapSearch({ origin: "字".repeat(200) }).origin)).toHaveLength(64);
    expect(readMapSearch({ q: "a\u0001b\u007fc", origin: "\u0000x" })).toEqual({ ...blank, q: "abc", origin: "x" });
    expect(readMapSearch({ after: `0.${"a".repeat(32)}` }).after).toBe("");
    expect(readMapSearch({ by: "app", platform: "windows", after: `5.${"a".repeat(32)}` })).toEqual({ ...blank, by: "app" });
    expect(readMapSearch({ by: "app", platform: "ios" }).platform).toBe("ios");
  });

  it("turns a platform into the kinds the API filters by and passes the conditions on", () => {
    expect(apiQuery(blank, 24)).toBe("limit=24");
    expect(apiQuery({ ...blank, q: "org.example", platform: "windows" }, 24)).toBe("q=org.example&kind=pe%2Cdotnet%2Cnetbundle&limit=24");
    expect(apiQuery({ ...blank, q: "100%", after: `5.${"b".repeat(32)}` }, 2)).toBe(`q=100%25&limit=2&after=5.${"b".repeat(32)}`);
    expect(apiQuery({ ...blank, origin: "okhttp3", has: ["network", "inferred"] }, 5)).toBe("origin=okhttp3&has=network%2Cinferred&limit=5");
    expect(facetQuery({ ...blank, q: "a", has: ["network"], after: "ignored" })).toBe("q=a&has=network");
    expect(appsQuery({ ...blank, q: "org", platform: "android", has: ["network"] }, 9)).toBe("limit=9&q=org&platform=android");
    expect(appsQuery({ ...blank, platform: "windows" }, 9)).toBe("limit=9");
  });

  it("keeps the search when moving between pages and views", () => {
    expect(pageLink({ ...blank, after: "x" }, "")).toBe("/maps");
    expect(pageLink({ ...blank, q: "计算", platform: "android" }, `9.${"c".repeat(32)}`)).toBe(`/maps?q=%E8%AE%A1%E7%AE%97&platform=android&after=9.${"c".repeat(32)}`);
    expect(mapsLink({ ...blank, q: "a", has: ["network"], after: "x" }, { has: ["network", "inferred"] })).toBe("/maps?q=a&has=network%2Cinferred");
    expect(mapsLink({ ...blank, q: "a", origin: "Level", has: ["network"] }, { by: "app" })).toBe("/maps?by=app&q=a");
    expect(toggled(["network"], "observed")).toEqual(["network", "observed"]);
    expect(toggled(["network", "observed"], "network")).toEqual(["observed"]);
    expect(toggled([], "nonsense")).toEqual([]);
    expect(isFiltered(blank)).toBe(false);
    expect(isFiltered({ ...blank, by: "app" })).toBe(false);
    expect(isFiltered({ ...blank, origin: "x" })).toBe(true);
  });

  it("adds file kinds up into platforms for the counts", () => {
    const counts = platformCounts({ apk: 3, xapk: 1, ipa: 2, elf: 4, unknown: 9 });
    expect(counts.find((item) => item.id === "android")?.count).toBe(4);
    expect(counts.find((item) => item.id === "ios")?.count).toBe(2);
    expect(counts.find((item) => item.id === "windows")?.count).toBe(0);
    expect(conditions.map((item) => item.id)).toEqual(["network", "third_party", "permission", "notable", "inferred", "observed"]);
  });

  it("offers every kind that can be analyzed under exactly one platform", () => {
    const grouped = platformGroups.flatMap((group) => group.kinds);
    expect(new Set(grouped).size).toBe(grouped.length);
    const analyzable = Object.keys(published).filter((kind) => published[kind] !== "unsupported");
    expect([...grouped].sort()).toEqual(analyzable.sort());
  });
});
