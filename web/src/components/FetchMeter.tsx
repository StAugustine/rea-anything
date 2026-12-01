"use client";

import { useEffect, useState, type CSSProperties } from "react";
import { elapsedText } from "@/lib/link-view";
import styles from "./fetch-meter.module.css";

interface Props {
  name: string;
  host: string;
}

const packetsPerLane = 4;
const sweepSegments = 32;

const rules = ["仅 https", "仅 443 端口", "每一跳都核对", "拒绝内网地址", "不带任何凭证"];

function useElapsedSeconds(): number {
  const [seconds, setSeconds] = useState(0);
  useEffect(() => {
    const startedAt = performance.now();
    const timer = window.setInterval(() => setSeconds((performance.now() - startedAt) / 1000), 250);
    return () => window.clearInterval(timer);
  }, []);
  return seconds;
}

export function FetchMeter({ name, host }: Props) {
  const seconds = useElapsedSeconds();

  return (
    <div className={styles.meter}>
      <div className={styles.head}>
        <span className={styles.name} title={name}>
          {name}
        </span>
        <span className={styles.phase}>
          <span className={styles.dot} aria-hidden="true" />
          服务端拉取中
        </span>
      </div>

      <div className={styles.figures}>
        <span className={styles.clock} aria-label={`已用时 ${elapsedText(seconds)}`}>
          {elapsedText(seconds)}
        </span>
        <span className={styles.note}>完成后自动开始分析</span>
      </div>

      <div className={styles.route} aria-hidden="true">
        <Node kind="source" label={host || "源站"} caption="源站" />
        <Lane />
        <Node kind="gate" label="安全网关" caption="核对地址" />
        <Lane />
        <Node kind="vault" label="私有存储" caption="仅你可见" />
      </div>

      <div className={styles.sweep} role="progressbar" aria-label="拉取进度" aria-valuetext="服务端拉取中">
        {Array.from({ length: sweepSegments }, (_, index) => (
          <span key={index} className={styles.segment} style={{ "--i": index } as CSSProperties} />
        ))}
      </div>

      <ul className={styles.rules} aria-label="拉取规则">
        {rules.map((rule, index) => (
          <li key={rule} className={styles.rule} style={{ "--i": index } as CSSProperties}>
            {rule}
          </li>
        ))}
      </ul>
    </div>
  );
}

function Lane() {
  return (
    <span className={styles.lane}>
      {Array.from({ length: packetsPerLane }, (_, index) => (
        <span key={index} className={styles.packet} style={{ "--p": index } as CSSProperties} />
      ))}
    </span>
  );
}

function Node({ kind, label, caption }: { kind: "source" | "gate" | "vault"; label: string; caption: string }) {
  return (
    <span className={styles.node} data-kind={kind}>
      <span className={styles.badge}>
        <span className={styles.ring} />
        <NodeIcon kind={kind} />
      </span>
      <span className={styles.label} title={label}>
        {label}
      </span>
      <span className={styles.caption}>{caption}</span>
    </span>
  );
}

function NodeIcon({ kind }: { kind: "source" | "gate" | "vault" }) {
  const common = { width: 18, height: 18, viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", strokeWidth: 1.6, strokeLinecap: "round" as const, strokeLinejoin: "round" as const };
  if (kind === "source")
    return (
      <svg {...common}>
        <circle cx="12" cy="12" r="9" />
        <path d="M3 12h18" />
        <path d="M12 3c2.5 2.6 3.8 5.6 3.8 9s-1.3 6.4-3.8 9c-2.5-2.6-3.8-5.6-3.8-9S9.5 5.6 12 3z" />
      </svg>
    );
  if (kind === "gate")
    return (
      <svg {...common}>
        <path d="M12 3l7 3v5c0 4.5-3 8.2-7 10-4-1.8-7-5.5-7-10V6l7-3z" />
        <path d="M9 12l2 2 4-4" />
      </svg>
    );
  return (
    <svg {...common}>
      <rect x="5" y="10" width="14" height="10" rx="2" />
      <path d="M8 10V7a4 4 0 0 1 8 0v3" />
    </svg>
  );
}
