"use client";

import Link from "next/link";
import { useEffect, useMemo, useReducer, useState } from "react";
import { fetchJob } from "@/lib/api";
import { formatBytes, initialOf, platformOf, stoppedReason, waitText } from "@/lib/format";
import { applyLive, countGroups, initialLive, matchesFilter, parseEvent, type Filter, type LiveEvent, type LiveState } from "@/lib/live";
import { colorOfGroup, colors, groupNames, groupOfCategory } from "@/lib/map";
import { isTerminal, type Job } from "@/lib/types";
import type { MapSelection } from "./EvidenceMap";
import { FindingDetail } from "./FindingDetail";
import { FindingsView } from "./FindingsView";
import { OriginDetail } from "./OriginDetail";
import { RetryJob } from "./RetryJob";
import styles from "./job.module.css";
import { Header, WorkspaceMenu, siteStyles } from "./Site";

const replayStepMs = 700;
const feedSize = 4;

const filters: ReadonlyArray<{ id: Filter; label: string; dot: string }> = [
  { id: "all", label: "全部", dot: colors.all },
  { id: "own", label: groupNames.own, dot: colors.ink },
  { id: "third", label: groupNames.third, dot: colors.third },
  { id: "perm", label: groupNames.perm, dot: colors.perm },
  { id: "risk", label: "值得注意", dot: colors.warn },
];

function reduce(state: LiveState, event: LiveEvent | { kind: "reset"; job: Job }): LiveState {
  return event.kind === "reset" ? initialLive(event.job) : applyLive(state, event);
}

function useLiveJob(initial: Job) {
  const [job, setJob] = useState(initial);
  const [live, dispatch] = useReducer(reduce, initial, initialLive);
  const active = !isTerminal(live.status);

  useEffect(() => {
    if (!active) return;
    const source = new EventSource(`/api/jobs/${encodeURIComponent(initial.id)}/events`);
    const onStatus = (event: MessageEvent<string>) => {
      const parsed = parseEvent("status", event.data);
      if (parsed) dispatch(parsed);
    };
    const onFinding = (event: MessageEvent<string>) => {
      const parsed = parseEvent("finding", event.data);
      if (parsed) dispatch(parsed);
    };
    const onDone = (event: MessageEvent<string>) => {
      onStatus(event);
      source.close();
      fetchJob(initial.id)
        .then((fresh) => {
          setJob(fresh);
          dispatch({ kind: "reset", job: fresh });
        })
        .catch(() => undefined);
    };
    source.addEventListener("status", onStatus);
    source.addEventListener("finding", onFinding);
    source.addEventListener("done", onDone);
    return () => source.close();
  }, [active, initial.id]);

  return { job, live };
}

function narrationOf(live: LiveState, shownCount: number): string {
  if (live.status === "queued") {
    const wait = waitText(live.waitSeconds);
    if (live.queuePosition <= 1) return wait ? `前面那个分析完就轮到你，${wait}。` : "马上轮到你。地图就要开始生长。";
    return `你前面还有 ${live.queuePosition - 1} 个${wait ? `，${wait}` : ""}。轮到你，地图就开始生长。`;
  }
  const stopped = stoppedReason(live.status);
  if (stopped) return `${stopped}。已经找到的 ${live.findings.length} 个发现都保留着。`;
  if (live.status === "completed" && shownCount >= live.findings.length) return "地图画完了。点任何一个节点，看它的证据。";
  const latest = live.findings[shownCount - 1];
  if (!latest) return "开始拆包，读清单文件…";
  return latest.summary;
}

function pillOf(live: LiveState, paused: boolean): { text: string; done: boolean; tone: "wait" | "run" | "done" | "early" | "none" } {
  if (live.status === "queued") {
    const wait = waitText(live.waitSeconds);
    return { text: `排队中 · 第 ${Math.max(live.queuePosition, 1)} 位${wait ? ` · ${wait}` : ""}`, done: false, tone: "wait" };
  }
  if (live.status === "running") return { text: paused ? "已暂停跟随" : "正在读", done: false, tone: "run" };
  if (live.status === "completed") return { text: "完成", done: true, tone: "done" };
  return { text: "提前结束", done: true, tone: live.status === "failed" ? "none" : "early" };
}

export function LiveJob({ initial, reportHref }: { initial: Job; reportHref?: string | undefined }) {
  const { job, live } = useLiveJob(initial);
  const [filter, setFilter] = useState<Filter>("all");
  const [selected, setSelected] = useState<number>();
  const [origin, setOrigin] = useState<Extract<MapSelection, { kind: "origin" }>>();
  const [paused, setPaused] = useState(false);
  const [cursor, setCursor] = useState(initial.findings.length);
  const [replay, setReplay] = useState(false);

  const total = live.findings.length;
  const replaying = replay && cursor < total;
  const following = !paused && !replay;
  const shownCount = following ? total : Math.min(cursor, total);
  const finished = isTerminal(live.status);

  useEffect(() => {
    if (!replaying) return;
    const timer = window.setTimeout(() => setCursor((value) => value + 1), replayStepMs);
    return () => window.clearTimeout(timer);
  }, [replaying, cursor]);

  const name = job.overview?.app_name ?? job.upload.filename ?? "应用";
  const fileLabel = job.upload.filename ?? name;
  const counts = useMemo(() => countGroups(live.findings), [live.findings]);
  const selectedFinding = live.findings.find((item) => item.seq === selected);
  const shown = useMemo(() => live.findings.slice(0, shownCount), [live.findings, shownCount]);
  const muted = useMemo(() => new Set(live.findings.filter((item) => !matchesFilter(item, filter)).map((item) => item.seq)), [live.findings, filter]);
  const selection: MapSelection | undefined = selected !== undefined ? { kind: "finding", seq: selected } : origin;

  function selectFinding(seq: number | undefined) {
    setOrigin(undefined);
    setSelected(seq);
  }

  function selectOnMap(next: MapSelection | undefined) {
    setSelected(next?.kind === "finding" ? next.seq : undefined);
    setOrigin(next?.kind === "origin" ? next : undefined);
  }

  const pill = pillOf(live, paused);
  const feed = live.findings.slice(0, shownCount).slice(-feedSize).reverse();

  function toggle() {
    if (finished) {
      selectFinding(undefined);
      setPaused(false);
      setCursor(0);
      setReplay(true);
      return;
    }
    if (paused) {
      setPaused(false);
      return;
    }
    setCursor(total);
    setPaused(true);
  }

  function jumpTo(index: number, seq: number) {
    setReplay(false);
    setPaused(!finished || index + 1 < total);
    setCursor(Math.max(index + 1, 1));
    selectFinding(seq);
  }

  const playing = finished ? replaying : !paused;
  const toggleLabel = finished ? "重播" : paused ? "继续跟随" : "暂停跟随";

  return (
    <div className={styles.page}>
      <Header>
        <span className={styles.divider} aria-hidden="true" />
        <span className={styles.identity}>
          <span className={styles.identityName}>{fileLabel}</span>
          <span className={styles.identityMeta}>
            {platformOf(job.upload.kind)} · {formatBytes(job.upload.size)}
          </span>
        </span>
        <span className={`${styles.pill} ${pill.done ? styles.pillDone : ""}`}>
          <span className={styles.pillDot} style={{ background: `var(--state-${pill.tone})` }} aria-hidden="true" />
          {pill.text}
        </span>
        <WorkspaceMenu reportHref={job.visibility === "public" ? reportHref : undefined} />
      </Header>

      <div className={styles.bar}>
        <p className={styles.narration} aria-live="polite">
          {narrationOf(live, shownCount)}
        </p>
        <div role="group" aria-label="只看某一类" className={siteStyles.segmented}>
          {filters
            .filter((item) => item.id !== "risk" || counts.risk > 0)
            .map((item) => (
              <button key={item.id} type="button" className={siteStyles.segment} aria-pressed={filter === item.id} onClick={() => setFilter(item.id)}>
                <span className={siteStyles.segmentDot} style={{ background: item.dot }} aria-hidden="true" />
                {item.label}
              </button>
            ))}
        </div>
      </div>

      <main className={styles.main}>
        <div className={styles.mapColumn}>
          <FindingsView
            findings={shown}
            initial={initialOf(name)}
            name={fileLabel}
            phase={live.status === "queued" ? "queue" : live.status === "running" ? "running" : "idle"}
            ahead={Math.max(live.queuePosition - 1, 0)}
            settled={finished}
            label={`证据图，已出现 ${shownCount} 条发现`}
            muted={muted}
            selection={selection}
            onSelect={selectOnMap}
          />
        </div>

        <aside className={styles.aside}>
          {selectedFinding ? (
            <FindingDetail key={selectedFinding.seq} finding={selectedFinding} dark={false} onClose={() => selectFinding(undefined)} />
          ) : origin ? (
            <OriginDetail key={origin.id} origin={origin} findings={shown} onPick={selectFinding} onClose={() => selectFinding(undefined)} />
          ) : (
            <div className={styles.card}>
              <span className={styles.feedTitle}>{live.status === "queued" ? "轮到你之前" : "刚刚发现"}</span>
              {feed.map((item) => (
                <button key={item.seq} type="button" className={styles.feedItem} onClick={() => selectFinding(item.seq)}>
                  <span className={styles.feedDot} style={{ background: colorOfGroup(groupOfCategory(item.category)) }} aria-hidden="true" />
                  <span className={styles.feedText}>
                    <span className={styles.feedLabel}>{item.label}</span>
                    <span className={styles.feedShort}>{item.summary}</span>
                  </span>
                </button>
              ))}
              <span className={styles.hint}>{feed.length === 0 ? "发现会一条一条出现在这里。" : "点地图上的任意节点，看它的证据。"}</span>
            </div>
          )}

          {live.status === "queued" ? (
            <div className={`${styles.card} ${styles.cardDark}`}>
              <span className={styles.darkText}>可以先关掉这个页面。之后从首页的「我的地图」回来，就能看到进度和结果。</span>
            </div>
          ) : null}

          {finished ? (
            <div className={`${styles.card} ${styles.cardDark}`}>
              <span className={styles.darkStrong}>
                {live.status === "completed" ? "地图画完了。" : "分析提前结束。"}
                {total} 个节点，{counts.third} 个{groupNames.third}，{counts.risk} 个值得注意
                {job.redactions > 0 ? `，${job.redactions} 处敏感信息已隐去` : ""}。
              </span>
              {total > 0 ? (
                <Link href={`/jobs/${job.id}/report`} className={siteStyles.buttonAccent} style={{ alignSelf: "flex-start" }}>
                  整理成报告 →
                </Link>
              ) : null}
              {live.status !== "completed" && job.mine ? <RetryJob jobId={job.id} /> : null}
            </div>
          ) : null}
        </aside>
      </main>

      <section aria-label="时间线" className={styles.timeline}>
        <button type="button" className={styles.play} onClick={toggle} aria-label={toggleLabel} disabled={total === 0}>
          {playing ? (
            <svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round">
              <path d="M8 5v14M16 5v14" />
            </svg>
          ) : (
            <svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="currentColor" stroke="none">
              <path d="M7 4.5v15l13-7.5z" />
            </svg>
          )}
        </button>
        <div className={styles.ticks} style={{ gridTemplateColumns: `repeat(${Math.max(total, 9)}, minmax(0, 1fr))` }}>
          {live.findings.map((item, index) => (
            <button
              key={item.seq}
              type="button"
              className={`${styles.tick} ${selected === item.seq ? styles.tickActive : ""}`}
              onClick={() => jumpTo(index, item.seq)}
              aria-label={`回看第 ${index + 1} 个发现：${item.label}`}
            >
              <span className={styles.tickBar} style={{ background: index < shownCount ? colorOfGroup(groupOfCategory(item.category)) : colors.idle }} />
            </button>
          ))}
          {Array.from({ length: Math.max(9 - total, 0) }, (_, index) => (
            <span key={`empty-${index}`} className={styles.tick} aria-hidden="true">
              <span className={styles.tickBar} style={{ background: colors.idle }} />
            </span>
          ))}
        </div>
        <span className={styles.counter}>
          {shownCount} / {total}
        </span>
      </section>
    </div>
  );
}
