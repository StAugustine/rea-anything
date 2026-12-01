"use client";

import { useState, type ReactNode } from "react";
import { arcPath, pingOf, pointAt, remember, sectors, type Ping } from "@/lib/scan";
import type { ActivityEvent } from "@/lib/types";
import styles from "./scan-stage.module.css";

const keptPings = 7;
const rings = [0.3, 0.55, 0.8];

function usePings(activity: ActivityEvent | undefined): Ping[] {
  const [seen, setSeen] = useState<{ last: string; pings: Ping[] }>({ last: "", pings: [] });
  const next = activity ? pingOf(activity) : undefined;
  if (next && next.key !== seen.last) setSeen({ last: next.key, pings: remember(seen.pings, next, keptPings) });
  return seen.pings;
}

function percentStyle(angle: number, radius: number) {
  const point = pointAt(angle, radius);
  return { left: `${point.x}%`, top: `${point.y}%` };
}

function labelStyle(angle: number, radius: number) {
  const point = pointAt(angle, radius);
  return { left: `clamp(56px, ${point.x}%, calc(100% - 56px))`, top: `${point.y}%` };
}

export function ScanStage({
  initial,
  name,
  activity,
  headline,
  detail,
  progress,
  facts,
  aside,
}: {
  initial: string;
  name: string;
  activity: ActivityEvent | undefined;
  headline: string;
  detail: string;
  progress: number | undefined;
  facts: readonly string[];
  aside?: ReactNode;
}) {
  const pings = usePings(activity);
  const share = progress === undefined ? undefined : Math.max(0, Math.min(1, progress));
  return (
    <section className={styles.scan} aria-label="分析进行中" data-scan="">
      <div className={styles.radar}>
        <svg className={styles.art} viewBox="0 0 100 100" aria-hidden="true">
          <defs>
            <radialGradient id="scan-floor" cx="50%" cy="50%" r="50%">
              <stop offset="0%" stopColor="var(--accent)" stopOpacity="0.16" />
              <stop offset="60%" stopColor="var(--accent)" stopOpacity="0.03" />
              <stop offset="100%" stopColor="var(--accent)" stopOpacity="0" />
            </radialGradient>
            <linearGradient id="scan-beam" x1="0" y1="0" x2="1" y2="0">
              <stop offset="0%" stopColor="var(--accent)" stopOpacity="0" />
              <stop offset="100%" stopColor="var(--accent)" stopOpacity="0.34" />
            </linearGradient>
          </defs>
          <circle cx="50" cy="50" r="49" fill="url(#scan-floor)" />
          {rings.map((ring) => (
            <circle key={ring} cx="50" cy="50" r={ring * 50} className={styles.ring} />
          ))}
          <path d="M 50 8 V 92 M 8 50 H 92" className={styles.cross} />
          {sectors.map((sector) => (
            <path key={sector.id} d={arcPath(sector.from + 3, sector.to - 3, 0.9)} className={`${styles.sector} ${styles[`sector_${sector.id}`]}`} />
          ))}
          <circle cx="50" cy="50" r="48.5" className={styles.track} />
          {share === undefined ? (
            <g className={styles.comet}>
              <path d={arcPath(-90, -30, 0.97)} className={styles.cometTail} />
            </g>
          ) : (
            <circle cx="50" cy="50" r="48.5" className={styles.fill} pathLength={100} style={{ strokeDasharray: `${share * 100} 100` }} />
          )}
          <g className={styles.sweep}>
            <path d="M 50 50 L 98 50 A 48 48 0 0 0 86.77 19.15 Z" fill="url(#scan-beam)" />
            <line x1="50" y1="50" x2="98" y2="50" className={styles.beamEdge} />
          </g>
          {pings.map((ping, index) => {
            const point = pointAt(ping.angle, ping.radius);
            const fresh = index === pings.length - 1;
            return (
              <g key={ping.key} className={fresh ? styles.pingFresh : styles.ping}>
                <circle cx={point.x} cy={point.y} r="3.2" className={styles.pingWave} />
                <circle cx={point.x} cy={point.y} r="0.9" className={styles.pingDot} />
              </g>
            );
          })}
        </svg>
        {sectors.map((sector) => (
          <span key={sector.id} className={`${styles.sectorName} ${styles[`name_${sector.id}`]}`} style={labelStyle((sector.from + sector.to) / 2, 0.9)}>
            {sector.name}
          </span>
        ))}
        {pings.map((ping, index) => (
          <span key={ping.key} className={index === pings.length - 1 ? styles.pingNameFresh : styles.pingName} style={percentStyle(ping.angle, ping.radius)}>
            {ping.label}
          </span>
        ))}
        <span className={styles.core} title={name}>
          <span className={styles.coreHalo} aria-hidden="true" />
          <span className={styles.coreLetter}>{initial}</span>
        </span>
      </div>
      <div className={styles.side}>
      {aside}
      <div className={styles.caption} aria-live="polite">
        <p className={styles.headline}>{headline}</p>
        {detail ? <p className={styles.detail}>{detail}</p> : null}
        {facts.length > 0 ? (
          <p className={styles.facts}>
            {facts.map((fact) => (
              <span key={fact} data-live-clock={fact.startsWith("已用") ? "" : undefined}>
                {fact}
              </span>
            ))}
          </p>
        ) : null}
      </div>
      </div>
    </section>
  );
}
