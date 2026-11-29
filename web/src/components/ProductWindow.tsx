import Link from "next/link";
import { clusterOf, isCategory } from "@/lib/clusters";
import { initialOf } from "@/lib/format";
import { clockText, confidenceName } from "@/lib/progress";
import { buildTree } from "@/lib/tree";
import type { Finding, Job } from "@/lib/types";
import { OrbitMap } from "./OrbitMap";
import styles from "@/app/home.module.css";

const mostEvidence = 2;

function featured(findings: readonly Finding[]): Finding | undefined {
  const cited = findings.filter((finding) => finding.evidence.length > 0);
  return cited.find((finding) => finding.confidence !== "observed" && finding.evidence.length >= mostEvidence) ?? cited.find((finding) => finding.confidence !== "observed") ?? cited[0];
}

export function ProductWindow({ job }: { job: Job }) {
  const name = job.overview?.app_name ?? "应用";
  const tree = buildTree(job.findings);
  const shown = featured(job.findings);
  const took = job.finished_at ? clockText(job.started_at, Date.parse(job.finished_at)) : "";
  const items = job.findings.map((finding) => ({ category: finding.category, seq: finding.seq, label: finding.label, observed: finding.confidence === "observed" }));
  return (
    <div className={styles.window}>
      <div className={styles.windowBar}>
        <span className={styles.windowLights} aria-hidden="true">
          <span />
          <span />
          <span />
        </span>
        <span className={styles.windowTitle}>{name} — rea</span>
        <Link className={styles.windowOpen} href={`/jobs/${job.id}/report`}>
          打开这张地图
        </Link>
      </div>
      <div className={styles.windowBody}>
        <div className={`${styles.windowSide} ${styles.windowClusters}`}>
          <span className={styles.windowEyebrow}>簇</span>
          <ul className={styles.clusterList}>
            {tree.groups.flatMap((group) =>
              group.clusters.map((cluster) => (
                <li key={cluster.category} className={styles.clusterRow}>
                  <span className={styles.clusterName}>
                    <span className={`${styles.clusterDot} ${styles[`dot_${cluster.trio}`]}`} aria-hidden="true" />
                    {cluster.name}
                  </span>
                  <span className={styles.clusterCount}>{cluster.count}</span>
                </li>
              )),
            )}
          </ul>
        </div>
        <div className={styles.windowMap}>
          <span className={styles.mapWide}>
            <OrbitMap items={items} initial={initialOf(name)} label={`${name} 的地图：${job.findings.length} 个发现`} labels selectedSeq={shown?.seq} />
          </span>
          <span className={styles.mapNarrow}>
            <OrbitMap items={items} initial={initialOf(name)} label={`${name} 的地图：${job.findings.length} 个发现`} selectedSeq={shown?.seq} />
          </span>
        </div>
        {shown ? (
          <div className={`${styles.windowSide} ${styles.windowInspector}`}>
            <span className={styles.windowEyebrow}>检查器</span>
            <div className={styles.inspectHead}>
              <span className={styles.inspectKind}>
                {isCategory(shown.category) ? clusterOf(shown.category).name : shown.category} · #{shown.seq}
              </span>
              <span className={`${styles.inspectChip} ${shown.confidence === "observed" ? "" : styles.inspectChipInferred}`}>{confidenceName(shown.confidence)}</span>
            </div>
            <span className={styles.inspectTitle}>{shown.label}</span>
            <span className={styles.inspectText}>{shown.summary}</span>
            {shown.evidence.slice(0, mostEvidence).map((evidence, index) => (
              <div key={index} className={styles.inspectEvidence}>
                <div className={styles.inspectSource}>{evidence.source}</div>
                {evidence.detail ? <div className={styles.inspectDetail}>{evidence.detail}</div> : null}
              </div>
            ))}
          </div>
        ) : null}
      </div>
      <div className={styles.windowFoot}>
        <span className={styles.windowState}>
          <span className={styles.windowStateDot} aria-hidden="true" />
          完成
        </span>
        <span className={styles.windowRule} aria-hidden="true" />
        <span className={styles.windowFacts}>一次真实分析的结果，由上传者公开</span>
        <span className={styles.windowFacts}>
          {job.findings.length} 个发现{took ? ` · ${took}` : ""}
        </span>
      </div>
    </div>
  );
}
