"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { fetchMine } from "@/lib/api";
import { activeIds, dockView } from "@/lib/dock";
import type { Listing } from "@/lib/types";
import styles from "./active-dock.module.css";

const busyPollMs = 6_000;
const idlePollMs = 30_000;

interface Mine {
  items: Listing[];
  watched: ReadonlySet<string>;
}

function withActive(watched: ReadonlySet<string>, items: readonly Listing[]): ReadonlySet<string> {
  const fresh = activeIds(items).filter((id) => !watched.has(id));
  return fresh.length === 0 ? watched : new Set([...watched, ...fresh]);
}

function useMine(pathname: string): Mine {
  const [mine, setMine] = useState<Mine>({ items: [], watched: new Set() });
  useEffect(() => {
    let cancelled = false;
    let timer = 0;
    const load = () => {
      window.clearTimeout(timer);
      fetchMine()
        .then((list) => {
          if (cancelled) return;
          setMine((current) => ({ items: list, watched: withActive(current.watched, list) }));
          timer = window.setTimeout(load, activeIds(list).length > 0 ? busyPollMs : idlePollMs);
        })
        .catch(() => {
          if (!cancelled) timer = window.setTimeout(load, idlePollMs);
        });
    };
    const onVisible = () => {
      if (document.visibilityState === "visible") load();
    };
    load();
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, [pathname]);
  return mine;
}

export function ActiveDock() {
  const pathname = usePathname();
  const { items, watched } = useMine(pathname);
  const [dismissed, setDismissed] = useState<ReadonlySet<string>>(new Set());

  const view = dockView(items, watched, dismissed, pathname);
  if (view === undefined) return null;

  const dismiss = () => setDismissed((current) => new Set(current).add(view.id));
  const live = view.tone === "running" || view.tone === "queued";

  return (
    <div className={styles.dock} data-tone={view.tone} key={`${view.id}-${view.tone}`}>
      <Link className={styles.pill} href={`/jobs/${view.id}`} onClick={() => (live ? undefined : dismiss())} aria-label={`${view.title}：${view.name}，${view.detail}`}>
        <span className={styles.border} aria-hidden="true" />
        <span className={styles.radar} aria-hidden="true">
          <span className={styles.beam} />
          <span className={styles.orbit} />
          <span className={styles.blip} />
          <span className={styles.blip} />
          <span className={styles.blip} />
          <span className={styles.core} />
        </span>
        <span className={styles.text}>
          <span className={styles.title}>
            {view.title}
            {view.more > 0 ? <span className={styles.more}>+{view.more}</span> : null}
          </span>
          <span className={styles.name}>{view.name}</span>
          <span className={styles.detail}>{view.detail}</span>
        </span>
        <svg className={styles.arrow} aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
          <path d="M5 12h14" />
          <path d="M13 6l6 6-6 6" />
        </svg>
      </Link>
      {live ? null : (
        <button type="button" className={styles.close} onClick={dismiss} aria-label="关闭提示">
          ×
        </button>
      )}
    </div>
  );
}
