import { describe, expect, it } from "vitest";
import { hexRows, litSegments, segmentCount, windowStart } from "./hexdump";

describe("hex window", () => {
  it("keeps the cursor on the middle row", () => {
    expect(windowStart(0, 1000)).toBe(0);
    expect(windowStart(20, 1000)).toBe(0);
    expect(windowStart(40, 1000)).toBe(16);
    expect(windowStart(500, 1000)).toBe(480);
  });

  it("stops at the end of the file", () => {
    expect(windowStart(1000, 1000)).toBe(960);
    expect(windowStart(10, 20)).toBe(0);
  });

  it("marks sent, cursor, pending and past-the-end bytes", () => {
    const bytes = Uint8Array.from([0x50, 0x4b, 0x03, 0x04, 0xff]);
    const [first] = hexRows(bytes, 0, 2, 5);
    expect(first?.offset).toBe("00000000");
    expect(first?.cells.slice(0, 6)).toEqual([
      { text: "50", state: "sent" },
      { text: "4B", state: "sent" },
      { text: "03", state: "cursor" },
      { text: "04", state: "pending" },
      { text: "FF", state: "pending" },
      { text: "··", state: "empty" },
    ]);
  });

  it("labels each row with its offset", () => {
    expect(hexRows(new Uint8Array(48), 0x1230, 0, 0x2000).map((row) => row.offset)).toEqual(["00001230", "00001240", "00001250"]);
  });

  it("lights segments by percent", () => {
    expect(litSegments(0)).toBe(0);
    expect(litSegments(50)).toBe(segmentCount / 2);
    expect(litSegments(100)).toBe(segmentCount);
    expect(litSegments(140)).toBe(segmentCount);
  });
});
