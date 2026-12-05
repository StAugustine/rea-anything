"use client";

import { useEffect, useMemo, useReducer, useRef, useState } from "react";
import { fetchJob } from "@/lib/api";
import { formatBytes, initialOf, platformOf, reportLimitations } from "@/lib/format";
import { applyLive, initialLive, parseEvent, type LiveEvent, type LiveKind, type LiveState } from "@/lib/live";
import { otherOriginId } from "@/lib/evidence-layout";
import { originId } from "@/lib/origin-names";
import { clockText, eyebrowText, filterOptions, headlineOf, matchesView, readingText, spendText, statusName, toneOf, type ViewFilter } from "@/lib/progress";
import { rangeText } from "@/lib/queue-view";
import { elapsedSeconds, isFirstLoad, quietText, remaining, stages, tabTitle } from "@/lib/stage";
import { shortHash } from "@/lib/queue-view";
import { stateCard } from "@/lib/state-card";
import { retryOffer } from "@/lib/retry-offer";
import { PrepScene } from "./PrepScene";
import { buildLenses } from "@/lib/lenses";
import { isTerminal, type Finding, type Job } from "@/lib/types";
import { DossierHead, DossierTail } from "./Dossier";
import { EndpointList } from "./EndpointList";
import type { MapSelection } from "./EvidenceMap";
import { FindingsView } from "./FindingsView";
import { FindingInspector, OriginInspector } from "./Inspector";
import { QueuedJob } from "./QueuedJob";
import { Header, SiteNav, WorkspaceMenu } from "./Site";
import { NotifyToggle, useArmed, useNotices } from "./NotifyToggle";
import { RetryHero } from "./RetryHero";
import { ScanStage } from "./ScanStage";
import { StateCard } from "./StateCard";
import styles from "./workbench.module.css";
import { isPublished } from "@/lib/publication";
import { flowsOf, readingSearch, storyOf, techParam, type Reading } from "@/lib/story";
import { PlainReport, ReadingToggle } from "./PlainReport";

const feedSize = 4;
const tickMs = 1000;

function reduce(state: LiveState, event: LiveEvent | { kind: "reset"; job: Job }): LiveState {
  return event.kind === "reset" ? initialLive(event.job) : applyLive(state, event);
}

function useLiveJob(initial: Job) {
  const [job, setJob] = useState(initial);
  const [live, dispatch] = useReducer(reduce, initial, initialLive);
  const active = !isTerminal(live.status);

  useEffect(() => {
    if (!isTerminal(initial.status) || initial.mine) return;
    let cancelled = false;
    fetchJob(initial.id)
      .then((owned) => {
        if (!cancelled && owned.mine) setJob(owned);
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [initial.id, initial.status, initial.mine]);

  useEffect(() => {
    if (!active) return;
    const source = new EventSource(`/api/jobs/${encodeURIComponent(initial.id)}/events`);
    const listen = (kind: LiveKind) => (event: MessageEvent<string>) => {
      const parsed = parseEvent(kind, event.data);
      if (parsed) dispatch(parsed);
    };
    const onStatus = listen("status");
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
    source.addEventListener("finding", listen("finding"));
    source.addEventListener("activity", listen("activity"));
    source.addEventListener("prep", listen("prep"));
    source.addEventListener("done", onDone);
    return () => source.close();
  }, [active, initial.id]);

  return { job, live };
}

function narrationOf(live: LiveState): string {
  const latest = live.findings.at(-1);
  return latest ? headlineOf(latest) : live.prep ? "样本核对无误、沙箱就位之后，才会开始读代码。" : "正在初始化专属分析沙箱。";
}

function citingMap(findings: readonly Finding[]): Map<string, number[]> {
  const map = new Map<string, number[]>();
  for (const finding of findings) {
    const seen = new Set<string>();
    for (const evidence of finding.evidence) {
      const id = originId(evidence.origin ?? { kind: "other", key: "其他" });
      if (seen.has(id)) continue;
      seen.add(id);
      map.set(id, [...(map.get(id) ?? []), finding.seq]);
    }
  }
  return map;
}

export function LiveJob({ initial, reportHref, view: requestedView }: { initial: Job; reportHref?: string | undefined; view?: string | undefined }) {
  const { job, live } = useLiveJob(initial);
  const [readingMode, setReadingMode] = useState<Reading>(requestedView === techParam ? "tech" : "plain");
  const [filter, setFilter] = useState<ViewFilter>("all");
  const [view, setView] = useState<"map" | "list">("map");
  const [selection, setSelection] = useState<MapSelection>();
  const opener = useRef<Element | null>(null);
  const panel = useRef<HTMLElement>(null);
  const stage = useRef<HTMLElement>(null);
  const [copied, setCopied] = useState<"" | "done" | "failed">("");
  const [shared, setShared] = useState("");
  const [now, setNow] = useState<number>();
  const [armed, setArmed] = useArmed(job.id);
  const [quietAt, setQuietAt] = useState<number>();
  const titleName = job.upload.filename ?? job.overview?.app_name ?? "应用";
  useNotices(armed, live.status, titleName);
  const title = tabTitle(live.status, live.queuePosition, live.findings.length, titleName);
  const titleBefore = useRef<string | undefined>(undefined);
  useEffect(() => {
    titleBefore.current ??= document.title;
    document.title = title;
  }, [title]);
  useEffect(
    () => () => {
      if (titleBefore.current !== undefined) document.title = titleBefore.current;
    },
    [],
  );

  const finished = isTerminal(live.status);
  useEffect(() => {
    const update = () => setNow(Date.now());
    update();
    if (finished) return;
    const timer = window.setInterval(update, tickMs);
    return () => window.clearInterval(timer);
  }, [finished]);

  const options = useMemo(() => filterOptions(live.findings), [live.findings]);
  const muted = useMemo(() => new Set(live.findings.filter((item) => !matchesView(item, filter)).map((item) => item.seq)), [live.findings, filter]);
  const citing = useMemo(() => citingMap(live.findings), [live.findings]);

  function select(next: MapSelection | undefined) {
    if (next !== undefined && selection === undefined) opener.current = document.activeElement;
    setSelection(next);
  }

  function returnFocus() {
    const back = opener.current;
    if (back instanceof HTMLElement && back.isConnected) back.focus();
    else stage.current?.focus({ preventScroll: true });
  }

  function closeInspector() {
    setSelection(undefined);
    returnFocus();
  }

  const selectionKey = selection === undefined ? "" : selection.kind === "finding" ? `f${selection.seq}` : `o${selection.id}`;
  useEffect(() => {
    if (selectionKey !== "") panel.current?.focus({ preventScroll: true });
  }, [selectionKey]);

  useEffect(() => {
    if (selection === undefined) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || event.defaultPrevented) return;
      setSelection(undefined);
      const back = opener.current;
      if (back instanceof HTMLElement && back.isConnected) back.focus();
      else stage.current?.focus({ preventScroll: true });
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [selection]);

  const story = finished ? storyOf(job) : undefined;
  const flows = useMemo(() => flowsOf(job.endpoints), [job.endpoints]);
  const plain = story !== undefined && readingMode === "plain";

  function changeReading(next: Reading) {
    setReadingMode(next);
    window.history.replaceState(window.history.state, "", `${window.location.pathname}${readingSearch(window.location.search, next)}${window.location.hash}`);
  }

  function cite(seq: number) {
    opener.current = document.activeElement;
    changeReading("tech");
    setFilter("all");
    setSelection({ kind: "finding", seq });
    window.requestAnimationFrame(() => stage.current?.scrollIntoView({ block: "start" }));
  }

  if (live.status === "queued") return <QueuedJob job={job} live={live} armed={armed} onArm={setArmed} />;

  const total = live.findings.length;
  const name = job.overview?.app_name ?? job.upload.filename ?? "应用";
  const fileLabel = job.upload.filename ?? name;
  const tone = toneOf(live.status, total);
  const selectedFinding = selection?.kind === "finding" ? live.findings.find((item) => item.seq === selection.seq) : undefined;
  const feed = live.findings.slice(-feedSize).reverse();
  const until = finished ? Date.parse(job.finished_at ?? "") : now;
  const elapsed = until === undefined || Number.isNaN(until) ? "" : clockText(live.startedAt ?? job.started_at, until);
  const originCount = citing.size;
  const reading = readingText(live.status, live.activity, live.findings.at(-1), live.prep);
  const preparing = live.status === "running" && live.stage === 0 && total === 0 && (live.activity === undefined || live.activity.calls === 0) && live.activity?.in_flight !== true;
  const lastAt = Date.parse(live.findings.at(-1)?.time ?? live.startedAt ?? job.started_at ?? "");
  const quietSeconds = now === undefined || Number.isNaN(lastAt) ? 0 : Math.max(0, Math.floor((now - lastAt) / 1000));
  const stageNow = live.status === "running" ? live.stage : -1;
  const left = finished ? undefined : remaining(live.expected, elapsedSeconds(live.startedAt ?? job.started_at, now));
  const card = stateCard({
    status: live.status,
    error: job.error,
    findings: total,
    origins: originCount,
    limitations: job.overview?.limitations,
    takenDown: job.taken_down,
    activity: live.activity,
    prep: live.prep,
    quietSeconds,
    mine: job.mine,
    spentUsd: live.spentUsd,
    keySource: job.key_source,
  });
  const offer = finished ? retryOffer(card, job.mine, total, job.upload.expires_at) : undefined;
  const barTone = finished ? card.tone : tone;
  const barReading = finished && card.label === "未启动" ? "本次分析未启动" : reading;
  if (card.key === "indexing" && quietAt !== total) setQuietAt(total);
  const scanning = live.status === "running" && total === 0 && view === "map";
  const showIndexing = !scanning && (card.key === "indexing" || (card.key === "reading" && quietAt === total));
  const transferShare = preparing && live.prep && live.prep.phase !== "unpack" && live.prep.phase !== "sandbox" && live.prep.total > 0 ? live.prep.done / live.prep.total : undefined;
  const scanFacts = [elapsed ? `已用 ${elapsed}` : "", live.activity && live.activity.calls > 0 ? `工具调用 ${live.activity.calls} 次` : "", left && left.text !== "" ? left.text : ""].filter((fact) => fact !== "");

  async function copyLink() {
    try {
      await navigator.clipboard.writeText(window.location.href);
      setCopied("done");
    } catch {
      setCopied("failed");
    }
  }

  async function shareLink() {
    try {
      await navigator.clipboard.writeText(`${window.location.origin}/jobs/${job.id}`);
      setShared("链接已复制");
    } catch {
      setShared("复制失败，请手动复制地址栏链接");
    }
  }

  function pickFromList(seq: number) {
    setFilter("all");
    select({ kind: "finding", seq });
    stage.current?.scrollIntoView({ block: "start" });
  }


  const lenses = finished ? buildLenses(job.findings, job.overview, name) : [];
  const lens = lenses.find((item) => (item.shows ?? "all") === filter) ?? lenses[0];

  return (
    <div className={`${styles.page} ${finished ? styles.pageDone : ""}`}>
      <Header>
        <SiteNav />
      </Header>

      {finished ? null : (
        <div className={styles.top}>
          <div className={styles.identity}>
            <h1 className={styles.fileName}>{fileLabel}</h1>
            <span className={styles.fileMeta}>
              {platformOf(job.upload.kind)} · {formatBytes(job.upload.size)} · {shortHash(job.upload.sha256)}
            </span>
          </div>
          <div className={styles.topRight}>
            {job.mine ? (
              <span className={styles.chip}>
                <svg aria-hidden="true" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                  <circle cx="12" cy="12" r="9" />
                  <path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18" />
                </svg>
                完成后公开
              </span>
            ) : null}
            <WorkspaceMenu />
          </div>
        </div>
      )}

      {finished ? (
        <DossierHead
          job={job}
          options={options}
          filter={filter}
          onFilter={setFilter}
          plain={plain && story ? { story, flows } : undefined}
          retry={offer ? <RetryHero jobId={job.id} card={card} offer={offer} gapsHref={reportLimitations(job.status, job.overview?.limitations).length > 0 ? "#gaps" : undefined} /> : undefined}
          tools={
            <>
              <span className={styles.note} role="status">
                {shared}
              </span>
              {story ? <ReadingToggle reading={plain ? "plain" : "tech"} onChange={changeReading} /> : null}
              <button type="button" className={offer ? styles.outline : styles.primary} onClick={() => void shareLink()}>
                {isPublished(job) ? "复制分享链接" : "复制链接"}
              </button>
              <WorkspaceMenu reportHref={isPublished(job) ? reportHref : undefined} />
            </>
          }
        />
      ) : null}

      {plain && story ? <PlainReport story={story} flows={flows} onCite={cite} /> : (
      <div className={`${styles.grid} ${finished ? styles.gridDone : ""}`}>
        <nav className={styles.rail} aria-label="筛选">
          <span className={styles.eyebrow}>筛选</span>
          {options.map((option) => (
            <button key={option.id} type="button" className={styles.filter} aria-pressed={filter === option.id} onClick={() => setFilter(option.id)}>
              <span className={styles.filterName}>
                <span className={`${styles.swatch} ${styles[`swatch_${option.id}`]}`} aria-hidden="true" />
                {option.name}
              </span>
              <span className={styles.filterCount}>{option.count}</span>
            </button>
          ))}
          <span className={`${styles.eyebrow} ${styles.eyebrowSpaced}`}>图例</span>
          <ul className={styles.legend}>
            <li>
              <span className={styles.legendChip} aria-hidden="true" />
              出处：类、文件、函数
            </li>
            <li>
              <span className={`${styles.legendChip} ${styles.legendChipCheck}`} aria-hidden="true" />
              出处：一项检查
            </li>
            <li>
              <span className={styles.legendDot} aria-hidden="true" />
              实证发现
            </li>
            <li>
              <span className={`${styles.legendDot} ${styles.legendDotInferred}`} aria-hidden="true" />
              推断发现，可能有误
            </li>
            <li>
              <span className={`${styles.legendDot} ${styles.legendDotNotable}`} aria-hidden="true" />
              值得注意
            </li>
            <li>
              <span className={styles.legendLine} aria-hidden="true" />
              引用了该处证据
            </li>
          </ul>
          {finished ? null : (
            <section className={styles.railCard}>
              <h2 className={styles.railCardTitle}>可随时关闭页面</h2>
              <p className={styles.railCardText}>
                分析在云端运行，关闭页面不影响进度。{live.expected ? `同类文件${live.expected.measured ? "近期通常" : "一般"}耗时 ${rangeText(live.expected.low, live.expected.high)}。` : ""}稍后可通过当前链接或「我的地图」查看结果。
              </p>
              <button type="button" className={styles.outline} onClick={() => void copyLink()}>
                复制链接
              </button>
              <span className={styles.note} role="status">
                {copied === "done" ? "已复制" : copied === "failed" ? "复制失败，请手动复制地址栏链接" : ""}
              </span>
              <NotifyToggle armed={armed} onChange={setArmed} label="完成时通知我" />
            </section>
          )}
        </nav>

        <main className={styles.main} ref={stage} tabIndex={-1}>
          {preparing && !scanning ? <PrepScene prep={live.prep} samples={live.prepSamples} sawUnpack={live.sawUnpack} sha256={job.upload.sha256} elapsed={elapsed} /> : null}
          {showIndexing ? (
            <section className={styles.indexing} aria-label="正在索引">
              <span className={styles.eyebrowMono}>正在索引</span>
              <h2 className={styles.indexingTitle}>分析仍在进行，并非卡死</h2>
              <p className={styles.indexingText}>
                {isFirstLoad(live.activity)
                  ? `${reading}。正在首次加载代码（通常耗时最长），期间暂不会生成新节点。`
                  : `${reading}。${quietText(quietSeconds)}未产生新发现，分析仍在继续。`}
              </p>
              {live.expected && left && left.text !== "" ? (
                <div className={styles.indexingMeter}>
                  <span className={styles.indexingTrack} aria-hidden="true">
                    <span className={`${styles.indexingFill} ${left.overdue ? styles.indexingOver : ""}`} style={{ width: `${Math.round(left.share * 100)}%` }} />
                  </span>
                  <span className={styles.indexingFacts}>
                    {elapsed ? (
                      <span className={styles.clock} data-live-clock="">
                        已用 {elapsed}
                      </span>
                    ) : null}
                    <span>同类文件{live.expected.measured ? "最近通常" : "一般"}要 {rangeText(live.expected.low, live.expected.high)}</span>
                    <span data-live-clock="">{left.text}</span>
                  </span>
                </div>
              ) : null}
              <p className={styles.indexingNote}>若触达时间上限，分析将提前结束并保留已有发现。{total > 0 ? "已有发现如下。" : ""}</p>
            </section>
          ) : null}
          <div className={`${styles.mainHead} ${scanning ? styles.mainHeadOff : ""}`}>
            <div className={styles.narrate}>
              <span className={styles.eyebrowMono}>{finished ? (lens && lens.shows !== undefined ? lens.eyebrow : `全貌 · ${total} 个发现`) : eyebrowText(live.status, total, live.findings.at(-1))}</span>
              {finished || !elapsed ? null : (
                <span className={`${styles.eyebrowMono} ${styles.narrowFacts}`}>
                  <span data-live-clock="">用时 {elapsed}</span> · 第 {live.steps} 步 · {total} 个发现
                </span>
              )}
              <p className={styles.narration} aria-live="polite">
                {finished ? (lens && lens.shows !== undefined ? lens.title : total > 0 ? "选一个节点，看它的证据与出处。" : card.title) : narrationOf(live)}
              </p>
            </div>
            <div className={styles.chips} role="group" aria-label="筛选">
              {options.map((option) => (
                <button key={option.id} type="button" className={styles.chipFilter} aria-pressed={filter === option.id} onClick={() => setFilter(option.id)}>
                  <span className={`${styles.swatch} ${styles[`swatch_${option.id}`]}`} aria-hidden="true" />
                  {option.name}
                  <span className={styles.filterCount}>{option.count}</span>
                </button>
              ))}
            </div>
            <div className={styles.views} role="group" aria-label="视图">
              <button type="button" className={styles.view} aria-pressed={view === "map"} onClick={() => setView("map")}>
                地图
              </button>
              <button type="button" className={styles.view} aria-pressed={view === "list"} onClick={() => setView("list")}>
                列表
              </button>
            </div>
          </div>
          <div className={styles.stage}>
            {scanning ? (
              <ScanStage
                initial={initialOf(name)}
                name={fileLabel}
                activity={live.activity}
                headline={preparing ? "沙箱就位后，发现会逐条落在这张图上" : card.title}
                detail={preparing ? "自有代码与数据、网络与第三方、权限与签名，各占一个方向；每个光点是引擎刚做的一次真实读取。" : reading}
                progress={transferShare ?? (left && left.text !== "" ? left.share : undefined)}
                facts={scanFacts}
                aside={preparing ? <PrepScene prep={live.prep} samples={live.prepSamples} sawUnpack={live.sawUnpack} sha256={job.upload.sha256} elapsed={elapsed} /> : undefined}
              />
            ) : (
              <FindingsView
                findings={live.findings}
                initial={initialOf(name)}
                name={fileLabel}
                phase={live.status === "running" ? "running" : "idle"}
                ahead={0}
                settled={finished}
                label={`证据图，已出现 ${total} 条发现`}
                muted={muted}
                view={view}
                legend={false}
                selection={selection}
                onSelect={select}
              />
            )}
          </div>
        </main>

        <aside className={`${styles.inspector} ${selection ? styles.sheet : ""}`} aria-label="检查器" ref={panel} tabIndex={-1}>
          {selection ? <span className={styles.sheetHandle} aria-hidden="true" /> : null}
          {selectedFinding ? (
            <FindingInspector key={selectedFinding.seq} finding={selectedFinding} citing={(id) => citing.get(id) ?? []} onOrigin={select} onClose={closeInspector} />
          ) : selection?.kind === "origin" ? (
            <OriginInspector
              key={selection.id}
              origin={selection}
              seqs={selection.id === otherOriginId ? [...new Set([...selection.seqs, ...(citing.get(selection.id) ?? [])])] : (citing.get(selection.id) ?? selection.seqs)}
              findings={live.findings}
              onPick={(seq) => select({ kind: "finding", seq })}
              onClose={closeInspector}
            />
          ) : (
            <>
              {finished && lens ? (
                <article className={styles.lensCard} key={lens.id}>
                  <span className={styles.eyebrow}>{lens.eyebrow}</span>
                  <h2 className={styles.lensTitle}>{lens.title}</h2>
                  <p className={styles.lensBody}>{lens.body}</p>
                </article>
              ) : null}
              {finished && (card.key === "completed" || card.key === "limited" || offer) ? null : <StateCard card={card} jobId={job.id} mine={job.mine} inPlace={finished} />}
              {finished ? null : (
                <div className={styles.narrowOnly}>
                  <NotifyToggle armed={armed} onChange={setArmed} label="完成时通知我" />
                </div>
              )}
              {finished ? (
                total > 0 ? <p className={styles.hint}>点击地图上任意节点，查看它的证据与出处。</p> : null
              ) : (
              <section className={styles.feed}>
                <span className={styles.eyebrow}>最新发现</span>
                {feed.map((item) => (
                  <button key={item.seq} type="button" className={styles.feedItem} onClick={() => select({ kind: "finding", seq: item.seq })}>
                    <span className={styles.feedLabel}>{item.label}</span>
                    <span className={styles.feedShort}>{item.summary}</span>
                  </button>
                ))}
                <p className={styles.hint}>{feed.length === 0 ? "发现将在此实时显示。" : "点击任意发现查看证据。"}</p>
              </section>
              )}
            </>
          )}
          {selection ? (
            <span className={styles.sheetFoot}>
              花费 {spendText(live.spentUsd)} · {reading}
            </span>
          ) : null}
        </aside>
      </div>

      )}

      {finished ? (
        <>
          {!plain && job.endpoints ? <EndpointList endpoints={job.endpoints} findings={job.findings} onPick={pickFromList} /> : null}
          <DossierTail job={job} reportHref={reportHref} />
        </>
      ) : null}

      {finished ? null : (
      <section className={styles.bar} aria-label="进度">
        {finished ? null : (
          <span className={styles.sweepTrack} aria-hidden="true">
            <span className={styles.sweep} />
          </span>
        )}
        <span className={styles.barState}>
          <span className={`${styles.stateDot} ${styles[`dot_${barTone}`]} ${finished ? "" : styles.live}`} aria-hidden="true" />
          {finished ? card.label : statusName(live.status)}
        </span>
        {stageNow >= 0 && !finished ? (
          <ol className={styles.phases} aria-label="阶段">
            {stages.map((stageName, index) => (
              <li key={stageName} className={`${styles.phase} ${index < stageNow ? styles.phaseDone : ""} ${index === stageNow ? styles.phaseNow : ""}`} aria-current={index === stageNow ? "step" : undefined}>
                {stageName}
              </li>
            ))}
          </ol>
        ) : null}
        <span className={styles.barRule} aria-hidden="true" />
        <span className={styles.barReading}>{barReading}</span>
        <span className={styles.barFacts}>
          <span>{total} 个发现</span>
          <span>{live.steps} 步</span>
          {elapsed ? (
            <span className={styles.clock} data-live-clock={finished ? undefined : ""}>
              用时 {elapsed}
            </span>
          ) : null}
          {left && left.text !== "" ? (
            <span className={styles.barLeft} data-live-clock="">
              {left.text}
            </span>
          ) : null}
          <span>花费 {spendText(live.spentUsd)}</span>
        </span>
      </section>
      )}
    </div>
  );
}
