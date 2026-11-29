"use client";

import { useEffect, useRef, useState } from "react";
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
  view?: "map" | "list";
  legend?: boolean;
  selection: MapSelection | undefined;
  onSelect: (selection: MapSelection | undefined) => void;
}

const narrowBelow = 760;

export function FindingsView(props: Props) {
  const box = useRef<HTMLDivElement>(null);
  const [narrow, setNarrow] = useState<boolean>();

  useEffect(() => {
    const element = box.current;
    if (!element || typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver((entries) => {
      const width = entries[0]?.contentRect.width;
      if (width) setNarrow(width < narrowBelow);
    });
    observer.observe(element);
    return () => observer.disconnect();
  }, []);

  const shared = { findings: props.findings, label: props.label, selection: props.selection, onSelect: props.onSelect, ...(props.muted ? { muted: props.muted } : {}) };
  const mode = props.view === "list" ? styles.asList : narrow === undefined ? styles.byViewport : narrow ? styles.asList : styles.asMap;
  return (
    <div className={`${styles.switch} ${mode}`} ref={box}>
      <div className={styles.wide}>
        <EvidenceMap {...shared} name={props.name} initial={props.initial} phase={props.phase} ahead={props.ahead} settled={props.settled} legend={props.legend !== false} />
      </div>
      <div className={styles.narrow}>
        <FindingTree {...shared} name={props.name} collapsible={props.view !== "list" && narrow === true} following={props.phase === "running"} />
      </div>
    </div>
  );
}
