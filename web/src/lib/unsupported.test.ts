import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, retryErrorText, retryJob, uploadErrorText, uploadFile } from "./api";
import { kindName, unsupportedText } from "./format";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("unsupportedText", () => {
  it("names a recognized type and what is accepted", () => {
    expect(unsupportedText("pe", ["apk"])).toBe("这是Windows 可执行文件（EXE / DLL），认出来了，但目前还不能分析。目前支持：Android 安装包（APK）。");
  });

  it("tells the uploader what to bring instead of an app bundle", () => {
    const text = unsupportedText("aab", ["apk", "xapk"]);
    expect(text).toContain("Android App Bundle（AAB）");
    expect(text).toContain("请上传由它生成的 APK");
    expect(text).toContain("目前支持：Android 安装包（APK）、Android 拆分包（XAPK）。");
  });

  it("tells the uploader how to get a 7z archive analyzed", () => {
    const text = unsupportedText("7z", ["apk", "zip"]);
    expect(text).toContain("7z 压缩包");
    expect(text).toContain("重新打包成 zip 或 tar.gz");
  });

  it("tells the uploader what to upload instead of a disk image", () => {
    const text = unsupportedText("dmg", ["macho", "zip", "pkg"]);
    expect(text).toContain("macOS 磁盘映像（DMG）");
    expect(text).toContain("把里面的 .app 压成 zip 上传");
    expect(text).toContain("macOS 安装包（PKG）");
  });

  it("explains that an installer has to be unpacked before its program can be analyzed", () => {
    for (const kind of ["nsis", "inno"]) {
      const text = unsupportedText(kind, ["pe", "zip"]);
      expect(text).toContain("Windows 安装程序");
      expect(text).toContain("只能看到安装器的外壳");
      expect(text).toContain("主程序 exe 单独上传");
    }
    const msi = unsupportedText("msi", ["pe", "zip"]);
    expect(msi).toContain("Windows 安装包（MSI）");
    expect(msi).toContain("msiexec /a");
  });

  it("tells the uploader when the server has no room, without blaming the file", () => {
    const text = uploadErrorText(new ApiError(507, "storage is nearly full; try again later"));
    expect(text).toContain("存储空间快满了");
    expect(text).not.toContain("文件太大");
  });

  it("retries a job and explains why a retry was refused", async () => {
    vi.stubGlobal("fetch", vi.fn(async (input: string, init?: RequestInit) => Response.json({ job_id: `${init?.method} ${input}` }, { status: 201 })));
    expect(await retryJob("a/b")).toBe("POST /api/jobs/a%2Fb/retry");
    expect(retryErrorText(new ApiError(410, "the original file has been deleted; upload it again"))).toContain("需要重新上传");
    expect(retryErrorText(new ApiError(429, "daily limit reached"))).toContain("额度用完了");
    expect(retryErrorText(new TypeError("offline"))).toContain("检查网络");
  });

  it("says so when the type is unknown", () => {
    expect(unsupportedText(undefined, ["apk", "elf"])).toBe("认不出这是什么文件。目前支持：Android 安装包（APK）、Linux 可执行文件（ELF）。");
  });

  it("falls back to the raw kind for a type the page does not know yet", () => {
    expect(kindName("wasm")).toBe("WASM");
  });
});

describe("upload rejection", () => {
  it("carries the server's verdict into the message", async () => {
    const body = { error: "pe files are recognized", kind: "pe", supported: ["apk", 7] };
    vi.stubGlobal("fetch", vi.fn(async () => Response.json(body, { status: 415 })));
    const failure = await uploadFile(new File(["MZ"], "setup.exe"), "").catch((error: unknown) => error);
    expect(uploadErrorText(failure)).toContain("Windows 可执行文件");
    expect(uploadErrorText(failure)).toContain("目前支持：Android 安装包（APK）。");
  });
});
