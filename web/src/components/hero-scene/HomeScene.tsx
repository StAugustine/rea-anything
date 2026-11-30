"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";
import styles from "./hero.module.css";

function webglAvailable(): boolean {
  try {
    return document.createElement("canvas").getContext("webgl2") !== null;
  } catch {
    return false;
  }
}

function watchReveals(root: HTMLElement): () => void {
  const targets = Array.from(root.querySelectorAll<HTMLElement>("[data-reveal]"));
  const observer = new IntersectionObserver(
    (entries) => {
      for (const entry of entries) {
        if (entry.isIntersecting && entry.target instanceof HTMLElement) {
          entry.target.dataset.shown = "true";
          observer.unobserve(entry.target);
        }
      }
    },
    { rootMargin: "0px 0px -6% 0px" },
  );
  targets.forEach((target) => observer.observe(target));
  root.dataset.motion = "on";
  return () => {
    observer.disconnect();
    delete root.dataset.motion;
  };
}

function watchSpotlights(root: HTMLElement): () => void {
  const onMove = (event: PointerEvent) => {
    if (!(event.target instanceof Element)) {
      return;
    }
    const card = event.target.closest<HTMLElement>("[data-spotlight]");
    if (!card) {
      return;
    }
    const rect = card.getBoundingClientRect();
    card.style.setProperty("--mx", `${event.clientX - rect.left}px`);
    card.style.setProperty("--my", `${event.clientY - rect.top}px`);
  };
  root.addEventListener("pointermove", onMove, { passive: true });
  return () => root.removeEventListener("pointermove", onMove);
}

export function HomeScene({ className, children }: { className: string; children: ReactNode }) {
  const rootRef = useRef<HTMLDivElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const labelsRef = useRef<HTMLDivElement>(null);
  const [live, setLive] = useState(false);

  useEffect(() => {
    const root = rootRef.current;
    if (!root) {
      return;
    }
    const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    return reducedMotion ? undefined : watchReveals(root);
  }, []);

  useEffect(() => {
    const root = rootRef.current;
    return root ? watchSpotlights(root) : undefined;
  }, []);

  useEffect(() => {
    const root = rootRef.current;
    const canvas = canvasRef.current;
    const labelLayer = labelsRef.current;
    if (!root || !canvas || !labelLayer || !webglAvailable()) {
      return;
    }
    const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    let stop: (() => void) | undefined;
    let cancelled = false;
    void import("./scene")
      .then(({ startHeroScene }) => {
        if (cancelled) {
          return;
        }
        stop = startHeroScene({ canvas, root, labelLayer, labelClass: styles.label ?? "", reducedMotion });
        setLive(true);
      })
      .catch(() => {
        setLive(false);
      });
    return () => {
      cancelled = true;
      stop?.();
    };
  }, []);

  return (
    <div ref={rootRef} className={`${className} ${styles.root}`} data-live={live ? "true" : undefined}>
      <canvas ref={canvasRef} className={styles.canvas} aria-hidden="true" />
      <div className={styles.shade} aria-hidden="true" />
      <div ref={labelsRef} className={styles.labels} aria-hidden="true" />
      {children}
    </div>
  );
}
