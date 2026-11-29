"use client";

import { useEffect, useMemo, useRef, useState, type CSSProperties } from "react";
import { designWidthFor, layoutEvidence, type PlacedFinding, type PlacedOrigin } from "@/lib/evidence-layout";
import type { Finding } from "@/lib/types";
import styles from "./evidence.module.css";

export type MapSelection = { kind: "finding"; seq: number } | { kind: "origin"; id: string; label: string; title: string; seqs: number[] };

interface Props {
  findings: readonly Finding[];
  name: string;
  initial: string;
  phase: "queue" | "running" | "idle";
  ahead: number;
  settled: boolean;
  label: string;
  muted?: ReadonlySet<number>;
  legend?: boolean;
  selection: MapSelection | undefined;
  onSelect: (selection: MapSelection | undefined) => void;
}

const dotReach = 7;
const dotGap = 12;
const queueRadius = 150;
const mostQueueDots = 8;

function unit(value: number): string {
  return `calc(var(--u) * ${Math.round(value * 100) / 100})`;
}

function findingStyle(finding: PlacedFinding): CSSProperties {
  const left = finding.side === 1 ? finding.x - dotReach : finding.box.x;
  return { left: unit(left), top: unit(finding.box.y), width: unit(finding.box.width + dotGap + dotReach), height: unit(finding.box.height) };
}

function originStyle(origin: PlacedOrigin): CSSProperties {
  return { left: unit(origin.box.x), top: unit(origin.box.y), width: unit(origin.box.width), height: unit(origin.box.height) };
}

function classes(...names: (string | false | undefined)[]): string {
  return names.filter(Boolean).join(" ");
}

export function EvidenceMap({ findings, name, initial, phase, ahead, settled, label, muted, legend, selection, onSelect }: Props) {
  const frame = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(designWidthFor(0));
  const [measured, setMeasured] = useState<number>();

  useEffect(() => {
    const element = frame.current;
    if (!element || typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver((entries) => {
      const measured = entries[0]?.contentRect.width;
      if (!measured) return;
      setWidth(designWidthFor(measured));
      setMeasured(measured);
    });
    observer.observe(element);
    return () => observer.disconnect();
  }, []);

  const layout = useMemo(() => layoutEvidence(findings, { settled, width }), [findings, settled, width]);
  const citing = useMemo(() => {
    const map = new Map<string, number[]>();
    for (const finding of layout.findings) {
      for (const id of finding.origins) map.set(id, [...(map.get(id) ?? []), finding.seq]);
    }
    return map;
  }, [layout]);

  const litFindings = new Set<number>();
  const litOrigins = new Set<string>();
  if (selection?.kind === "finding") {
    litFindings.add(selection.seq);
    for (const id of layout.findings.find((finding) => finding.seq === selection.seq)?.origins ?? []) litOrigins.add(id);
  } else if (selection?.kind === "origin") {
    litOrigins.add(selection.id);
    for (const seq of citing.get(selection.id) ?? []) litFindings.add(seq);
  }
  const focused = selection !== undefined;
  const ordered = [...layout.findings].sort((a, b) => a.side - b.side || a.y - b.y);
  const centerX = layout.center.x + layout.center.width / 2;
  const centerY = layout.center.y + layout.center.height / 2;
  const waiting = Array.from({ length: Math.min(Math.max(ahead, 0), mostQueueDots) }, (_, index) => index);

  const variables: Record<string, string | number> = { "--w": layout.width };
  if (measured !== undefined) variables["--u"] = `${measured / layout.width}px`;
  const size: CSSProperties = measured === undefined ? { aspectRatio: `${layout.width} / ${layout.height}` } : { height: `${Math.round((measured * layout.height) / layout.width)}px` };
  const canvasStyle: CSSProperties = { ...variables, ...size };

  return (
    <div className={measured === undefined ? `${styles.frame} ${styles.frameFluid}` : styles.frame} ref={frame}>
      <div
        className={styles.canvas}
        style={canvasStyle}
        role="group"
        aria-label={label}
        data-map="interactive"
      >
        <svg className={styles.lines} viewBox={`0 0 ${layout.width} ${layout.height}`} aria-hidden="true">
          {phase === "queue" ? (
            <g className={styles.queue}>
              <circle cx={centerX} cy={centerY} r={queueRadius} className={styles.queueRing} />
              {waiting.map((index) => {
                const angle = (index / Math.max(waiting.length, 1)) * 2 * Math.PI - Math.PI / 2;
                return <circle key={index} cx={centerX + Math.cos(angle) * queueRadius} cy={centerY + Math.sin(angle) * queueRadius} r="6" className={styles.queueDot} />;
              })}
            </g>
          ) : null}
          {layout.spokes.map((spoke) => (
            <path key={spoke.origin} d={spoke.path} className={classes(styles.spoke, litOrigins.has(spoke.origin) && styles.spokeLit, focused && !litOrigins.has(spoke.origin) && styles.faint)} />
          ))}
          {layout.links.map((link) => {
            const lit = litFindings.has(link.seq) && litOrigins.has(link.origin);
            const quiet = (focused && !lit) || muted?.has(link.seq) === true;
            return <path key={`${link.seq}:${link.origin}`} d={link.path} className={classes(styles.link, link.trio === "out" && styles.linkOut, lit && styles.linkLit, quiet && styles.faint)} />;
          })}
        </svg>

        {phase === "running" ? <span className={styles.pulse} style={{ left: unit(centerX), top: unit(centerY) }} aria-hidden="true" /> : null}
        <div
          className={classes(styles.center, phase === "queue" && styles.centerQueued)}
          style={{ left: unit(layout.center.x), top: unit(layout.center.y), width: unit(layout.center.width), height: unit(layout.center.height) }}
          data-map-center=""
        >
          <span className={styles.centerInitial}>{initial}</span>
          <span className={styles.centerName}>{name}</span>
        </div>

        {ordered.map((finding) => {
          const active = selection?.kind === "finding" && selection.seq === finding.seq;
          const lit = litFindings.has(finding.seq);
          const quiet = (focused && !lit) || muted?.has(finding.seq) === true;
          return (
            <button
              key={finding.seq}
              type="button"
              className={classes(styles.finding, finding.side === -1 && styles.findingLeft, active && styles.findingActive, lit && styles.lit, quiet && styles.quiet)}
              style={findingStyle(finding)}
              aria-pressed={active}
              aria-label={`${finding.label}${finding.observed ? "" : "（推断）"}`}
              data-map-node="shown"
              data-map-kind="finding"
              onClick={() => onSelect(active ? undefined : { kind: "finding", seq: finding.seq })}
            >
              <span className={styles.dotBox} aria-hidden="true">
                <span className={classes(styles.dot, styles[`dot_${finding.trio}`], !finding.observed && styles.dotInferred, finding.notable && styles.dotNotable)} />
              </span>
              <span className={styles.findingLabel}>{finding.label}</span>
            </button>
          );
        })}

        {layout.origins.map((origin) => {
          const active = selection?.kind === "origin" && selection.id === origin.id;
          const lit = litOrigins.has(origin.id);
          return (
            <button
              key={origin.id}
              type="button"
              className={classes(styles.origin, styles[`origin_${origin.kind}`], active && styles.originActive, lit && styles.lit, focused && !lit && styles.quiet)}
              style={originStyle(origin)}
              aria-pressed={active}
              aria-label={`${origin.title}，撑起 ${origin.count} 条发现`}
              title={origin.title}
              data-map-node="shown"
              data-map-kind="origin"
              onClick={() => onSelect(active ? undefined : { kind: "origin", id: origin.id, label: origin.label, title: origin.title, seqs: citing.get(origin.id) ?? [] })}
            >
              <span className={styles.originLabel}>{origin.label}</span>
              <span className={styles.originCount} aria-hidden="true">
                {origin.count}
              </span>
            </button>
          );
        })}
      </div>
      {legend === false ? null : (
      <ul className={styles.legend} aria-label="图例">
        <li>
          <span className={classes(styles.legendDot, styles.dot_own)} aria-hidden="true" />
          看到的
        </li>
        <li>
          <span className={classes(styles.legendDot, styles.dot_own, styles.dotInferred)} aria-hidden="true" />
          推断的
        </li>
        <li>
          <span className={classes(styles.legendDot, styles.dot_own, styles.dotNotable)} aria-hidden="true" />
          值得注意
        </li>
        <li>
          <span className={styles.legendChip} aria-hidden="true" />
          出处：类、文件、函数
        </li>
        <li>
          <span className={classes(styles.legendChip, styles.legendChipCheck)} aria-hidden="true" />
          出处：一项检查
        </li>
        <li>
          <span className={styles.legendLine} aria-hidden="true" />
          证据来自这里
        </li>
      </ul>
      )}
    </div>
  );
}
