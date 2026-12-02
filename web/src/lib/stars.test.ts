import { describe, expect, it } from "vitest";
import { compactCount, constellation, githubRepoPath, parseStarInfo, parseStargazers } from "./stars";

describe("githubRepoPath", () => {
  it("takes owner and name from a GitHub repository address", () => {
    expect(githubRepoPath("https://github.com/wquguru/rea-anything")).toBe("wquguru/rea-anything");
    expect(githubRepoPath("https://github.com/wquguru/rea-anything/")).toBe("wquguru/rea-anything");
  });

  it("refuses other hosts, missing parts and odd addresses", () => {
    expect(githubRepoPath(undefined)).toBeUndefined();
    expect(githubRepoPath("https://gitlab.com/wquguru/rea-anything")).toBeUndefined();
    expect(githubRepoPath("http://github.com/wquguru/rea-anything")).toBeUndefined();
    expect(githubRepoPath("https://github.com/wquguru")).toBeUndefined();
    expect(githubRepoPath("https://user@github.com/wquguru/rea-anything")).toBeUndefined();
    expect(githubRepoPath("https://github.com/wquguru/rea-anything?tab=stars")).toBeUndefined();
  });
});

describe("parseStargazers", () => {
  it("accepts a non-negative whole count", () => {
    expect(parseStargazers({ stargazers_count: 46 })).toBe(46);
    expect(parseStargazers({ stargazers_count: 0 })).toBe(0);
  });

  it("rejects anything else", () => {
    expect(parseStargazers(null)).toBeUndefined();
    expect(parseStargazers({})).toBeUndefined();
    expect(parseStargazers({ stargazers_count: "46" })).toBeUndefined();
    expect(parseStargazers({ stargazers_count: -1 })).toBeUndefined();
    expect(parseStargazers({ stargazers_count: 4.5 })).toBeUndefined();
  });
});

describe("parseStarInfo", () => {
  it("accepts a GitHub repository with a count or without one", () => {
    expect(parseStarInfo({ repository: "https://github.com/a/b", stars: 3 })).toEqual({ repository: "https://github.com/a/b", stars: 3 });
    expect(parseStarInfo({ repository: "https://github.com/a/b", stars: null })).toEqual({ repository: "https://github.com/a/b", stars: null });
  });

  it("rejects links that are not a GitHub repository", () => {
    expect(parseStarInfo({ repository: "javascript:alert(1)", stars: 3 })).toBeUndefined();
    expect(parseStarInfo({ repository: "https://evil.example/a/b", stars: 3 })).toBeUndefined();
    expect(parseStarInfo({ repository: "https://github.com/a/b", stars: "3" })).toBeUndefined();
  });
});

describe("compactCount", () => {
  it("keeps small counts whole and shortens large ones without rounding up", () => {
    expect(compactCount(46)).toBe("46");
    expect(compactCount(999)).toBe("999");
    expect(compactCount(1000)).toBe("1k");
    expect(compactCount(1290)).toBe("1.2k");
    expect(compactCount(12900)).toBe("12k");
  });
});

describe("constellation", () => {
  it("places one spot per star plus one left for the visitor, inside the frame", () => {
    const spots = constellation(46, 120);
    expect(spots).toHaveLength(47);
    for (const spot of spots) {
      expect(spot.x).toBeGreaterThan(0);
      expect(spot.x).toBeLessThan(1);
      expect(spot.y).toBeGreaterThan(0);
      expect(spot.y).toBeLessThan(1);
    }
  });

  it("caps the number of spots", () => {
    expect(constellation(5000, 120)).toHaveLength(121);
    expect(constellation(0, 120)).toHaveLength(1);
  });
});
