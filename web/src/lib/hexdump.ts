export const rowBytes = 16;
export const visibleRows = 3;
export const windowBytes = rowBytes * visibleRows;

export type ByteState = "sent" | "cursor" | "pending" | "empty";

export interface HexCell {
  text: string;
  state: ByteState;
}

export interface HexRow {
  offset: string;
  cells: HexCell[];
}

export function windowStart(sentBytes: number, totalBytes: number): number {
  const lastRow = Math.max(0, Math.ceil(totalBytes / rowBytes) - visibleRows) * rowBytes;
  const cursorRow = Math.floor(Math.max(0, sentBytes) / rowBytes) * rowBytes;
  return Math.min(Math.max(0, cursorRow - rowBytes), lastRow);
}

function byteState(position: number, sentBytes: number, totalBytes: number): ByteState {
  if (position >= totalBytes) return "empty";
  if (position < sentBytes) return "sent";
  if (position === sentBytes) return "cursor";
  return "pending";
}

export function hexRows(bytes: Uint8Array, start: number, sentBytes: number, totalBytes: number): HexRow[] {
  return Array.from({ length: visibleRows }, (_, row) => {
    const rowStart = start + row * rowBytes;
    const cells = Array.from({ length: rowBytes }, (_, column): HexCell => {
      const index = row * rowBytes + column;
      const value = bytes[index];
      const state = byteState(rowStart + column, sentBytes, totalBytes);
      return { text: value === undefined || state === "empty" ? "··" : value.toString(16).padStart(2, "0").toUpperCase(), state };
    });
    return { offset: rowStart.toString(16).padStart(8, "0").toUpperCase(), cells };
  });
}

export const segmentCount = 32;

export function litSegments(percent: number): number {
  return Math.min(segmentCount, Math.max(0, Math.floor((percent / 100) * segmentCount)));
}
