"use client";

import { useEffect, useState, useSyncExternalStore, type CSSProperties } from "react";
import { compactCount, constellation, parseStarInfo, type StarInfo } from "@/lib/stars";
import styles from "./stars.module.css";

const clickedKey = "rea-star-clicked";
const spotCap = 160;

let shared: Promise<StarInfo | undefined> | undefined;

function loadStars(): Promise<StarInfo | undefined> {
  shared ??= fetch("/stars", { headers: { Accept: "application/json" } })
    .then(async (response) => (response.ok ? parseStarInfo(await response.json()) : undefined))
    .catch(() => undefined);
  return shared;
}

type Loaded = { state: "loading" } | { state: "none" } | { state: "ready"; info: StarInfo };

function useStars(): Loaded {
  const [loaded, setLoaded] = useState<Loaded>({ state: "loading" });
  useEffect(() => {
    let live = true;
    void loadStars().then((info) => {
      if (live) setLoaded(info ? { state: "ready", info } : { state: "none" });
    });
    return () => {
      live = false;
    };
  }, []);
  return loaded;
}

function readClicked(): boolean {
  try {
    return window.localStorage.getItem(clickedKey) === "1";
  } catch {
    return false;
  }
}

const listeners = new Set<() => void>();
let clickedThisVisit = false;

function subscribeClicked(listener: () => void): () => void {
  listeners.add(listener);
  window.addEventListener("storage", listener);
  return () => {
    listeners.delete(listener);
    window.removeEventListener("storage", listener);
  };
}

function storeClicked(): boolean {
  try {
    window.localStorage.setItem(clickedKey, "1");
    return true;
  } catch {
    return false;
  }
}

function rememberClicked() {
  clickedThisVisit = true;
  storeClicked();
  for (const listener of listeners) listener();
}

function useClicked(): [boolean, () => void] {
  const clicked = useSyncExternalStore(
    subscribeClicked,
    () => clickedThisVisit || readClicked(),
    () => false,
  );
  return [clicked, rememberClicked];
}

function GitHubMark({ size }: { size: number }) {
  return (
    <svg aria-hidden="true" width={size} height={size} viewBox="0 0 16 16" fill="currentColor">
      <path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.013 8.013 0 0016 8c0-4.42-3.58-8-8-8z" />
    </svg>
  );
}

function StarGlyph({ className }: { className?: string | undefined }) {
  return (
    <svg aria-hidden="true" className={className} width="14" height="14" viewBox="0 0 24 24">
      <path d="M12 2.8l2.75 5.95 6.5.72-4.85 4.42 1.36 6.4L12 17.02l-5.76 3.27 1.36-6.4-4.85-4.42 6.5-.72z" />
    </svg>
  );
}

function starsText(stars: number | null): string {
  return stars === null ? "" : `，已有 ${stars} 颗`;
}

export function StarPill() {
  const loaded = useStars();
  const [clicked, click] = useClicked();
  if (loaded.state === "none") return null;
  if (loaded.state === "loading") return <span className={styles.pillSlot} aria-hidden="true" />;
  const { repository, stars } = loaded.info;
  return (
    <a
      className={`${styles.pill} ${clicked ? styles.pillLit : ""}`}
      href={repository}
      target="_blank"
      rel="noopener noreferrer"
      aria-label={`在 GitHub 上给 rea anything 点 Star${starsText(stars)}`}
      onClick={click}
    >
      <GitHubMark size={16} />
      <span className={styles.pillLabel}>Star</span>
      {stars === null ? null : (
        <span className={styles.pillCount}>
          <StarGlyph className={styles.pillStar} />
          {compactCount(stars)}
        </span>
      )}
    </a>
  );
}

function Sky({ stars, lit }: { stars: number; lit: boolean }) {
  const spots = constellation(stars, spotCap);
  const visitor = spots.at(-1);
  return (
    <svg className={styles.sky} viewBox="0 0 100 100" aria-hidden="true">
      <defs>
        <radialGradient id="rea-sky-glow">
          <stop offset="0" stopColor="var(--accent)" stopOpacity="0.22" />
          <stop offset="1" stopColor="var(--accent)" stopOpacity="0" />
        </radialGradient>
      </defs>
      <circle cx="50" cy="50" r="48" fill="url(#rea-sky-glow)" />
      <circle className={styles.skyRing} cx="50" cy="50" r="46" />
      <circle className={styles.skyRing} cx="50" cy="50" r="30" />
      {spots.slice(0, -1).map((spot, index) => (
        <circle key={index} className={styles.spot} cx={spot.x * 100} cy={spot.y * 100} r={spot.r * 100} style={{ "--delay": `${spot.delay}s` } as CSSProperties} />
      ))}
      {visitor ? (
        <g className={`${styles.visitor} ${lit ? styles.visitorLit : ""}`} transform={`translate(${visitor.x * 100} ${visitor.y * 100})`}>
          <circle className={styles.visitorPulse} r="4.2" />
          <circle className={styles.visitorRing} r="2.6" />
          <circle className={styles.visitorCore} r="1.3" />
        </g>
      ) : null}
    </svg>
  );
}

const words = {
  report: {
    eyebrow: "开源",
    title: "这张地图，是开源引擎画出来的",
    body: "沙箱、脱敏、解包，再到这张地图，rea anything 的每一行代码都在 GitHub 上公开：它怎么对待你的文件，可以逐行核对。",
  },
  queue: {
    eyebrow: "顺手",
    title: "等的这会儿，点一颗星？",
    body: "这个平台完全开源。一颗星能让更多做安全研究的人找到它。",
  },
} as const;

export function StarCard({ variant }: { variant: keyof typeof words }) {
  const loaded = useStars();
  const [clicked, click] = useClicked();
  if (loaded.state !== "ready") return null;
  const { repository, stars } = loaded.info;
  const text = words[variant];
  const invite =
    clicked ? "谢谢，星图里那颗橙色的是你。" : stars === null ? "第一颗亮起来的星，可以是你。" : `已有 ${stars} 位研究者点亮，第 ${stars + 1} 颗留给你。`;
  return (
    <section className={`${styles.card} ${styles[`card_${variant}`]}`} aria-label="开源项目">
      <div className={styles.copy}>
        <span className={styles.eyebrow}>
          <GitHubMark size={12} />
          {text.eyebrow}
        </span>
        <h2 className={styles.title}>{text.title}</h2>
        <p className={styles.body}>{text.body}</p>
        <p className={styles.invite}>{invite}</p>
        <a className={styles.cta} href={repository} target="_blank" rel="noopener noreferrer" onClick={click}>
          <StarGlyph className={styles.ctaStar} />
          {clicked ? "再去看看仓库" : "在 GitHub 上点亮"}
          {stars === null ? null : <span className={styles.ctaCount}>{compactCount(stars)}</span>}
        </a>
      </div>
      <Sky stars={stars ?? 0} lit={clicked} />
    </section>
  );
}
