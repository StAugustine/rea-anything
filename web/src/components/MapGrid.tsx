import Link from "next/link";
import type { ReactNode } from "react";
import styles from "@/app/home.module.css";
import { initialOf, platformOf } from "@/lib/format";
import type { Listing } from "@/lib/types";
import { OrbitMap } from "./OrbitMap";

export function MapGrid({ items, children }: { items: readonly Listing[]; children?: ReactNode }) {
  return (
    <div className={styles.grid}>
      {items.map((item) => {
        const name = item.app_name ?? "未命名应用";
        return (
          <Link key={item.id} href={`/jobs/${item.id}/report`} className={styles.card}>
            <span className={styles.thumb} aria-hidden="true">
              <OrbitMap items={item.categories.map((category) => ({ category }))} initial={initialOf(name)} label="" whole />
            </span>
            <span className={styles.cardBody}>
              <span className={styles.cardHead}>
                <span className={styles.cardName}>{name}</span>
                <span className={styles.cardMeta}>{platformOf(item.kind)}</span>
              </span>
              <span className={styles.cardLine}>{item.headline ?? ""}</span>
            </span>
          </Link>
        );
      })}
      {children}
    </div>
  );
}
