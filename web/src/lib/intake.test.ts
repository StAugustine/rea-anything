import { afterEach, describe, expect, it, vi } from "vitest";
import { defaultMaxUploadBytes, fetchIntake } from "./api";
import { acceptedText, platformOf } from "./format";
import { isNotable, trioOf } from "./clusters";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("acceptedText", () => {
  it("lists exactly what the server accepts and its size limit", () => {
    expect(acceptedText(["apk", "elf", "pe", "macho"], 100 * 1024 * 1024)).toBe(
      "支持 Android 安装包（APK）、Linux 程序（ELF）、Windows 程序（EXE、DLL）、macOS 程序（Mach-O），最大 100 MB",
    );
    expect(acceptedText(["apk"], 500 * 1024 * 1024)).toBe("支持 Android 安装包（APK），最大 500 MB");
  });

  it("names a kind it has no short label for rather than hiding it", () => {
    expect(acceptedText(["jar"], 1024 * 1024)).toContain("Java 归档（JAR）");
  });
});

describe("fetchIntake", () => {
  it("reads the queue, accepted kinds and size limit", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => Response.json({ queued: 3, running: 1, wait_seconds: 420, own_key_wait_seconds: 0, accepted: ["apk", "pe", 5], max_upload_bytes: 2048, links: true })),
    );
    expect(await fetchIntake()).toEqual({ queued: 3, running: 1, waitSeconds: 420, ownKeyWaitSeconds: 0, accepted: ["apk", "pe"], maxUploadBytes: 2048, links: true });
  });

  it("falls back safely when an older server answers", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Response.json({ queued: 1 })));
    expect(await fetchIntake()).toEqual({ queued: 1, accepted: [], maxUploadBytes: defaultMaxUploadBytes, links: false });
  });
});

describe("native programs on the map", () => {
  it("shows a platform name instead of a raw kind", () => {
    expect(platformOf("elf")).toBe("Linux 程序");
    expect(platformOf("pe")).toBe("Windows 程序");
    expect(platformOf("macho")).toBe("macOS 程序");
    expect(platformOf("apk")).toBe("Android");
  });

  it("puts signatures beside permissions and system interfaces beside third parties", () => {
    expect(trioOf("signature")).toBe("perm");
    expect(trioOf("system_api")).toBe("own");
    expect(isNotable("packer")).toBe(true);
    expect(trioOf("persistence")).toBe("own");
  });
});
