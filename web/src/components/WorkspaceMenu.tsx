"use client";

import Link from "next/link";
import { useEffect, useRef } from "react";
import styles from "./site.module.css";

export function WorkspaceMenu({ reportHref }: { reportHref?: string | undefined }) {
  const menu = useRef<HTMLDetailsElement>(null);

  useEffect(() => {
    function close(returnFocus: boolean) {
      const element = menu.current;
      if (!element?.open) return;
      element.open = false;
      if (returnFocus) element.querySelector("summary")?.focus();
    }
    function onKey(event: KeyboardEvent) {
      if (event.key === "Escape") close(true);
    }
    function onPointer(event: PointerEvent) {
      if (event.target instanceof Node && !menu.current?.contains(event.target)) close(false);
    }
    function onFocus(event: FocusEvent) {
      if (event.target instanceof Node && !menu.current?.contains(event.target)) close(false);
    }
    document.addEventListener("keydown", onKey);
    document.addEventListener("pointerdown", onPointer);
    document.addEventListener("focusin", onFocus);
    return () => {
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("pointerdown", onPointer);
      document.removeEventListener("focusin", onFocus);
    };
  }, []);

  return (
    <details className={styles.menu} ref={menu}>
      <summary className={styles.menuButton} aria-label="更多">
        <svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="currentColor">
          <circle cx="5" cy="12" r="1.8" />
          <circle cx="12" cy="12" r="1.8" />
          <circle cx="19" cy="12" r="1.8" />
        </svg>
      </summary>
      <div className={styles.menuList}>
        <Link className={styles.menuItem} href="/terms">
          使用条款
        </Link>
        <Link className={styles.menuItem} href="/formats">
          支持的格式
        </Link>
        <Link className={styles.menuItem} href="/mine">
          我的地图
        </Link>
        {reportHref ? (
          <a className={styles.menuItem} href={reportHref} target="_blank" rel="noopener noreferrer">
            去 GitHub 举报这份报告
            <span aria-hidden="true">&nbsp;↗</span>
          </a>
        ) : null}
      </div>
    </details>
  );
}
