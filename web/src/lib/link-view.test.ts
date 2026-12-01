import { describe, expect, it } from "vitest";
import { elapsedText, linkView } from "./link-view";

describe("linkView", () => {
  it("shows the host and the decoded file name, never the query", () => {
    expect(linkView(" https://dl.example.org/v1/My%20App.apk?token=secret ")).toEqual({ host: "dl.example.org", name: "My App.apk" });
  });

  it("falls back when there is no file name or the link is unreadable", () => {
    expect(linkView("https://example.org/")).toEqual({ host: "example.org", name: "下载链接" });
    expect(linkView("not a link")).toEqual({ host: "", name: "下载链接" });
    expect(linkView("https://example.org/%E0%A4%A")).toEqual({ host: "example.org", name: "%E0%A4%A" });
  });
});

describe("elapsedText", () => {
  it("formats minutes and seconds", () => {
    expect(elapsedText(0)).toBe("00:00");
    expect(elapsedText(7.9)).toBe("00:07");
    expect(elapsedText(125)).toBe("02:05");
    expect(elapsedText(-3)).toBe("00:00");
  });
});
