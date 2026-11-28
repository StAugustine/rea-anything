"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { fetchMine } from "@/lib/api";
import { formatDate, platformOf, stoppedReason } from "@/lib/format";
import { isTerminal, type Listing } from "@/lib/types";
import { DeleteJob } from "./DeleteJob";
import styles from "./report.module.css";

function statusText(item: Listing): string {
  if (item.status === "queued") return "排队中";
  if (item.status === "running") return "分析中";
  if (item.status === "completed") return item.visibility === "public" ? "已公开" : "仅自己";
  return stoppedReason(item.status) ?? "已结束";
}

export function MineList() {
  const [items, setItems] = useState<Listing[]>();
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let cancelled = false;
    fetchMine()
      .then((list) => {
        if (!cancelled) setItems(list);
      })
      .catch(() => {
        if (!cancelled) setFailed(true);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  return (
    <main className={styles.list}>
      <h1 className={styles.listTitle}>我的地图</h1>
      {failed ? <p className={styles.formNote}>列表没有加载出来，刷新再试。</p> : null}
      {items && items.length === 0 ? (
        <p className={styles.formNote}>
          这台设备上还没有分析过应用。<Link href="/">去首页拖一个安装包进来</Link>。
        </p>
      ) : null}
      {items?.map((item) => (
        <div key={item.id} className={styles.rowWrap}>
          <Link href={isTerminal(item.status) ? `/jobs/${item.id}/report` : `/jobs/${item.id}`} className={styles.row}>
            <span className={styles.rowText}>
              <span className={styles.rowName}>{item.app_name ?? "还没有名字"}</span>
              <span className={styles.rowLine}>{item.headline ?? `${item.categories.length} 个发现`}</span>
            </span>
            <span className={styles.rowMeta}>
              {platformOf(item.kind)} · {formatDate(item.created_at)} · {statusText(item)}
            </span>
          </Link>
          {item.status === "running" ? null : (
            <DeleteJob
              jobId={item.id}
              name={item.app_name ?? "还没有名字"}
              onDeleted={() => setItems((current) => current?.filter((other) => other.id !== item.id))}
            />
          )}
        </div>
      ))}
    </main>
  );
}
