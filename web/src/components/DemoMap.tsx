"use client";

import { useEffect, useState } from "react";
import { layout, type Group } from "@/lib/map";
import { AppMap, type MapNode } from "./AppMap";

const sample: ReadonlyArray<{ label: string; group: Group }> = [
  { label: "单 Activity", group: "own" },
  { label: "WAKE_LOCK", group: "perm" },
  { label: "加速度计", group: "own" },
  { label: "SharedPreferences", group: "own" },
  { label: "GitHub 外链", group: "third" },
  { label: "SurfaceView", group: "own" },
  { label: "FreeDroidWarn", group: "third" },
  { label: "没有原生库", group: "own" },
  { label: "WAKE_LOCK 多余", group: "risk" },
];

const points = layout(sample.map((item) => item.group));
const stepMs = 600;
const holdSteps = 5;

export function DemoMap() {
  const [step, setStep] = useState(sample.length);

  useEffect(() => {
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const timer = window.setInterval(() => {
      setStep((current) => (current >= sample.length + holdSteps ? 0 : current + 1));
    }, stepMs);
    return () => window.clearInterval(timer);
  }, []);

  const nodes: MapNode[] = sample.map((item, index) => ({
    id: index,
    label: item.label,
    group: item.group,
    point: points[index] ?? { x: 50, y: 50 },
    shown: step > index,
    dimmed: false,
    active: false,
    emphasized: false,
    compact: true,
  }));

  return <AppMap nodes={nodes} initial="L" name="Level.apk" phase="running" ahead={0} height={540} label="示例地图正在生长" />;
}
