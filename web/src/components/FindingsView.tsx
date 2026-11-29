"use client";

import type { Finding } from "@/lib/types";
import { EvidenceMap, type MapSelection } from "./EvidenceMap";
import { FindingTree } from "./FindingTree";
import styles from "./evidence.module.css";

interface Props {
  findings: readonly Finding[];
  name: string;
  initial: string;
  phase: "queue" | "running" | "idle";
  ahead: number;
  settled: boolean;
  label: string;
  muted?: ReadonlySet<number>;
  selection: MapSelection | undefined;
  onSelect: (selection: MapSelection | undefined) => void;
}

export function FindingsView(props: Props) {
  const shared = { findings: props.findings, label: props.label, selection: props.selection, onSelect: props.onSelect, ...(props.muted ? { muted: props.muted } : {}) };
  return (
    <div className={styles.switch}>
      <div className={styles.wide}>
        <EvidenceMap {...shared} name={props.name} initial={props.initial} phase={props.phase} ahead={props.ahead} settled={props.settled} />
      </div>
      <div className={styles.narrow}>
        <FindingTree {...shared} name={props.name} />
      </div>
    </div>
  );
}
