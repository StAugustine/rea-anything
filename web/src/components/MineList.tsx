"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { fetchMine } from "@/lib/api";
import { compareLink } from "@/lib/compare";
import { formatDate, initialOf, platformOf } from "@/lib/format";
import { stateCard, type StateCard } from "@/lib/state-card";
import { isTerminal, type Listing } from "@/lib/types";
import { DeleteJob } from "./DeleteJob";
import { OrbitMap } from "./OrbitMap";
import mine from "./mine.module.css";
import styles from "./pages.module.css";

function cardOf(item: Listing): StateCard {
  return stateCard({ status: item.status, error: item.error, findings: item.categories.length, takenDown: item.taken_down, limited: item.limited, mine: true, visibility: item.visibility, live: false });
}

function statusText(item: Listing, card: StateCard): string {
  if (item.status === "completed" && !item.taken_down) return `${item.limited ? "结果有限 · " : ""}${item.visibility === "public" ? "已公开" : "仅自己"}`;
  return card.label;
}

export function MineList() {
  const [items, setItems] = useState<Listing[]>();
  const [failed, setFailed] = useState(false);
  const [picked, setPicked] = useState<string[]>([]);

  function toggle(id: string) {
    setPicked((current) => (current.includes(id) ? current.filter((other) => other !== id) : [...current, id].slice(-2)));
  }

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

  const finished = items?.filter((item) => isTerminal(item.status)).length ?? 0;
  const [first, second] = picked;
  return (
    <main className={mine.main}>
      <section className={mine.intro}>
        <span className={mine.eyebrow}>这台设备</span>
        <h1 className={mine.title}>我的地图</h1>
        <p className={mine.lede}>{items && items.length > 0 ? `共 ${items.length} 次分析，${finished} 次已结束。点开查看报告，勾选两次可以对比差异。` : "在这台设备上做过的分析都会列在这里。"}</p>
      </section>
      {failed ? <p className={styles.formNote}>列表加载失败，请刷新重试。</p> : null}
      {items && items.length === 0 ? (
        <div className={mine.empty}>
          <span className={mine.emptyTitle}>还没有分析记录</span>
          <span className={mine.emptyText}>拖入一个安装包，几分钟后就能在这里看到它的地图。</span>
          <Link className={mine.cta} href="/#upload">
            分析一个应用
          </Link>
        </div>
      ) : null}
      {items && items.length > 0 ? (
        <ul className={mine.cards}>
          {items.map((item) => ({ item, card: cardOf(item) })).map(({ item, card }) => (
            <li key={item.id} className={`${mine.card} ${picked.includes(item.id) ? mine.cardPicked : ""}`}>
              <Link href={isTerminal(item.status) ? `/jobs/${item.id}/report` : `/jobs/${item.id}`} className={mine.open}>
                <span className={mine.thumb} aria-hidden="true">
                  <OrbitMap items={item.categories.map((category) => ({ category }))} initial={initialOf(item.app_name ?? "?")} label="" whole />
                </span>
                <span className={mine.body}>
                  <span className={mine.head}>
                    <span className={mine.name}>{item.app_name ?? "未命名应用"}</span>
                    <span className={`${mine.status} ${mine[`status_${card.tone}`]}`}>
                      <span className={mine.statusDot} aria-hidden="true" />
                      {statusText(item, card)}
                    </span>
                  </span>
                  <span className={mine.line}>{item.status === "completed" && !item.taken_down && item.headline ? item.headline : card.title}</span>
                  <span className={mine.meta}>
                    {platformOf(item.kind)} · {formatDate(item.created_at)}
                  </span>
                </span>
              </Link>
              <span className={mine.actions}>
                {isTerminal(item.status) ? (
                  <label className={mine.pick}>
                    <input type="checkbox" checked={picked.includes(item.id)} onChange={() => toggle(item.id)} />
                    对比
                  </label>
                ) : (
                  <span />
                )}
                {item.status === "running" || item.status === "completed" ? null : (
                  <DeleteJob
                    jobId={item.id}
                    name={item.app_name ?? "未命名应用"}
                    onDeleted={() => {
                      setItems((current) => current?.filter((other) => other.id !== item.id));
                      setPicked((current) => current.filter((other) => other !== item.id));
                    }}
                  />
                )}
              </span>
            </li>
          ))}
        </ul>
      ) : null}
      {picked.length > 0 ? (
        <div className={mine.tray} role="status">
          <span className={mine.trayText}>{picked.length === 2 ? "已选 2 / 2" : "已选 1 / 2，再选一次"}</span>
          {first && second ? (
            <Link className={mine.trayGo} href={compareLink(first, second)}>
              对比 →
            </Link>
          ) : null}
          <button type="button" className={mine.trayClear} onClick={() => setPicked([])}>
            清除
          </button>
        </div>
      ) : null}
    </main>
  );
}
