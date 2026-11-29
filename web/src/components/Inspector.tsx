import { clusterOf, isCategory, trioOf } from "@/lib/clusters";
import { originId, originLabel, originTitle } from "@/lib/origin-names";
import { confidenceName } from "@/lib/progress";
import type { Finding, Origin } from "@/lib/types";
import type { MapSelection } from "./EvidenceMap";
import styles from "./workbench.module.css";

type OriginSelection = Extract<MapSelection, { kind: "origin" }>;

const fallbackOrigin: Origin = { kind: "other", key: "其他" };

function CloseButton({ onClose }: { onClose: () => void }) {
  return (
    <button type="button" className={styles.close} onClick={onClose} aria-label="关闭详情">
      <svg aria-hidden="true" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
        <path d="M6 6l12 12M18 6L6 18" />
      </svg>
    </button>
  );
}

export function FindingInspector({ finding, citing, onOrigin, onClose }: { finding: Finding; citing: (id: string) => number[]; onOrigin: (origin: OriginSelection) => void; onClose: () => void }) {
  const cluster = isCategory(finding.category) ? clusterOf(finding.category) : undefined;
  const trio = isCategory(finding.category) ? trioOf(finding.category) : "own";
  const observed = finding.confidence === "observed";
  return (
    <div className={styles.inspect}>
      <div className={styles.inspectHead}>
        <span className={styles.inspectKind}>
          <span className={`${styles.swatch} ${styles[`swatch_${trio}`]}`} aria-hidden="true" />
          {cluster?.name ?? finding.category} · #{finding.seq}
        </span>
        <span className={styles.inspectTools}>
          <span className={`${styles.confidence} ${observed ? styles.confidenceObserved : styles.confidenceInferred}`}>{confidenceName(finding.confidence)}</span>
          <CloseButton onClose={onClose} />
        </span>
      </div>
      <h2 className={styles.inspectTitle}>{finding.label}</h2>
      <p className={styles.inspectBody}>{finding.summary}</p>
      <span className={styles.eyebrow}>证据 · {finding.evidence.length}</span>
      {finding.evidence.map((item, index) => {
        const origin = item.origin ?? fallbackOrigin;
        const id = originId(origin);
        return (
          <div key={index} className={styles.evidence}>
            <button
              type="button"
              className={styles.evidenceSource}
              title={`看「${originLabel(origin)}」撑起了哪些发现`}
              onClick={() => onOrigin({ kind: "origin", id, label: originLabel(origin), title: originTitle(origin), seqs: citing(id) })}
            >
              <span>{item.source}</span>
              <span className={styles.evidenceGo} aria-hidden="true">
                →
              </span>
            </button>
            {item.detail ? <pre className={styles.evidenceDetail}>{item.detail}</pre> : null}
          </div>
        );
      })}
    </div>
  );
}

export function OriginInspector({ origin, seqs, findings, onPick, onClose }: { origin: OriginSelection; seqs: readonly number[]; findings: readonly Finding[]; onPick: (seq: number) => void; onClose: () => void }) {
  const cited = findings.filter((finding) => seqs.includes(finding.seq));
  return (
    <div className={styles.inspect}>
      <div className={styles.inspectHead}>
        <span className={styles.inspectKind}>出处</span>
        <CloseButton onClose={onClose} />
      </div>
      <h2 className={`${styles.inspectTitle} ${styles.inspectMono}`}>{origin.label}</h2>
      <p className={styles.inspectBody}>
        {origin.title}。这里撑起了 {cited.length} 个发现：
      </p>
      <div className={styles.cited}>
        {cited.map((finding) => (
          <button key={finding.seq} type="button" className={styles.citedRow} onClick={() => onPick(finding.seq)}>
            <span className={styles.citedSeq}>#{finding.seq}</span>
            <span className={`${styles.swatch} ${styles[`swatch_${isCategory(finding.category) ? trioOf(finding.category) : "own"}`]}`} aria-hidden="true" />
            <span className={styles.citedLabel}>{finding.label}</span>
            <span className={styles.citedCluster}>{isCategory(finding.category) ? clusterOf(finding.category).name : finding.category}</span>
          </button>
        ))}
      </div>
    </div>
  );
}
