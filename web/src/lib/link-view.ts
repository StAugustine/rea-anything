export interface LinkView {
  host: string;
  name: string;
}

const fallbackName = "下载链接";

export function linkView(value: string): LinkView {
  let parsed: URL;
  try {
    parsed = new URL(value.trim());
  } catch {
    return { host: "", name: fallbackName };
  }
  return { host: parsed.hostname, name: lastSegment(parsed.pathname) || fallbackName };
}

function lastSegment(pathname: string): string {
  const last = pathname.split("/").pop() ?? "";
  try {
    return decodeURIComponent(last);
  } catch {
    return last;
  }
}

export function elapsedText(seconds: number): string {
  const whole = Math.max(0, Math.floor(seconds));
  const minutes = Math.floor(whole / 60);
  return `${String(minutes).padStart(2, "0")}:${String(whole % 60).padStart(2, "0")}`;
}
