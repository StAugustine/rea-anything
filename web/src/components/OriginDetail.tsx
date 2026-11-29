import type { Finding } from "@/lib/types";
import type { MapSelection } from "./EvidenceMap";
import styles from "./job.module.css";

type OriginSelection = Extract<MapSelection, { kind: "origin" }>;

export function OriginDetail({ origin, findings, onPick, onClose }: { origin: OriginSelection; findings: readonly Finding[]; onPick: (seq: number) => void; onClose: () => void }) {
  const cited = findings.filter((finding) => origin.seqs.includes(finding.seq));
  return (
    <div className={`${styles.card} ${styles.cardDark}`}>
      <div className={styles.cardHead}>
        <span className={styles.kind}>出处</span>
        <button type="button" className={styles.close} onClick={onClose} aria-label="关闭详情">
          <svg aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
            <path d="M6 6l12 12M18 6L6 18" />
          </svg>
        </button>
      </div>
      <span className={styles.detailTitle}>{origin.label}</span>
      <p className={styles.detailBody}>
        {origin.title}。这里撑起了 {cited.length} 条发现：
      </p>
      <div className={styles.evidenceList}>
        {cited.map((finding) => (
          <button key={finding.seq} type="button" className={styles.feedItem} onClick={() => onPick(finding.seq)}>
            <span className={styles.feedText}>
              <span className={styles.feedName}>{finding.label}</span>
            </span>
          </button>
        ))}
      </div>
    </div>
  );
}
