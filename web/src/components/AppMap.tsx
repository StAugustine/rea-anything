"use client";

import type { CSSProperties } from "react";
import { colorOfGroup, lineOfGroup, regionNames, type Group, type Point } from "@/lib/map";
import styles from "./map.module.css";

export interface MapNode {
  id: number;
  label: string;
  group: Group;
  point: Point;
  shown: boolean;
  dimmed: boolean;
  active: boolean;
  emphasized: boolean;
  compact: boolean;
}

export type MapPhase = "queue" | "running" | "idle";

interface Props {
  nodes: readonly MapNode[];
  initial: string;
  name: string;
  phase: MapPhase;
  ahead: number;
  height: number;
  label: string;
  onSelect?: (id: number) => void;
}

const orbitAngles = [0, 2.1, 4.2] as const;

function transformOf(node: MapNode): string {
  if (!node.shown) return "translate(-50%, -50%) scale(0.6)";
  if (node.active) return "translate(-50%, -50%) scale(1.08)";
  if (node.emphasized) return "translate(-50%, -50%) scale(1.06)";
  return "translate(-50%, -50%) scale(1)";
}

function opacityOf(node: MapNode): number {
  if (!node.shown) return 0;
  return node.dimmed ? 0.16 : 1;
}

function classOf(node: MapNode, interactive: boolean): string {
  const names = [styles.node];
  if (!interactive) names.push(styles.nodeStatic);
  if (node.group === "risk") names.push(styles.nodeWarn);
  if (node.active) names.push(styles.nodeActive);
  if (node.compact && !node.active) names.push(styles.nodeCompact);
  return names.join(" ");
}

export function AppMap({ nodes, initial, name, phase, ahead, height, label, onSelect }: Props) {
  const interactive = onSelect !== undefined;
  return (
    <div className={styles.canvas} style={{ "--map-height": `${height}px` } as CSSProperties} role="group" aria-label={label} data-map={interactive ? "interactive" : "static"}>
      <span className={`${styles.region} ${styles.regionOwn}`}>{regionNames.own}</span>
      <span className={`${styles.region} ${styles.regionThird}`}>{regionNames.third}</span>
      <span className={`${styles.region} ${styles.regionPerm}`}>{regionNames.perm}</span>
      <svg className={styles.lines} aria-hidden="true" viewBox="0 0 100 100" preserveAspectRatio="none">
        {nodes.map((node) => (
          <line
            key={node.id}
            className={styles.line}
            x1="50"
            y1="50"
            x2={node.point.x}
            y2={node.point.y}
            stroke={lineOfGroup(node.group)}
            strokeWidth={node.active || node.emphasized ? 2.5 : 1.5}
            vectorEffect="non-scaling-stroke"
            style={{ opacity: node.shown ? (node.dimmed ? 0.14 : 1) : 0 }}
          />
        ))}
      </svg>
      {phase === "queue" ? (
        <div className={styles.orbit} aria-hidden="true">
          {orbitAngles.slice(0, Math.min(ahead, orbitAngles.length)).map((angle) => (
            <span
              key={angle}
              className={styles.orbitDot}
              style={{ left: `${50 + 50 * Math.cos(angle)}%`, top: `${50 + 50 * Math.sin(angle)}%` }}
            />
          ))}
        </div>
      ) : null}
      {phase === "running" ? <span className={styles.ring} aria-hidden="true" /> : null}
      <div className={phase === "queue" ? `${styles.core} ${styles.coreQueued}` : styles.core} data-map-center="">
        <span className={styles.coreInitial}>{initial}</span>
        <span className={styles.coreName}>{name}</span>
      </div>
      {nodes.map((node) => (
        <button
          key={node.id}
          type="button"
          data-map-node={node.shown ? "shown" : "hidden"}
          className={classOf(node, interactive)}
          aria-pressed={interactive ? node.active : undefined}
          aria-label={node.label}
          tabIndex={node.shown && interactive ? 0 : -1}
          onClick={interactive ? () => onSelect(node.id) : undefined}
          style={{
            left: `${node.point.x}%`,
            top: `${node.point.y}%`,
            transform: transformOf(node),
            opacity: opacityOf(node),
            pointerEvents: node.shown && interactive ? "auto" : "none",
          }}
        >
          <span className={styles.dot} style={{ background: colorOfGroup(node.group) }} />
          <span className={styles.nodeLabel}>{node.label}</span>
        </button>
      ))}
    </div>
  );
}
