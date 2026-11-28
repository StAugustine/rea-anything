import { categoryName, confidenceText } from "@/lib/format";
import type { Finding } from "@/lib/types";
import styles from "./job.module.css";

export function FindingDetail({ finding, dark, onClose }: { finding: Finding; dark: boolean; onClose: () => void }) {
  return (
    <div className={`${styles.card} ${dark ? styles.cardDark : ""}`}>
      <div className={styles.cardHead}>
        <span className={styles.kind}>{categoryName(finding.category)}</span>
        <button type="button" className={styles.close} onClick={onClose} aria-label="关闭详情">
          <svg aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke={dark ? "#F6F5F1" : "#111111"} strokeWidth="2" strokeLinecap="round">
            <path d="M6 6l12 12M18 6L6 18" />
          </svg>
        </button>
      </div>
      <span className={styles.detailTitle}>{finding.label}</span>
      <p className={styles.detailBody}>{finding.summary}</p>
      <div className={styles.evidenceList}>
        <span className={styles.evidenceLabel}>证据</span>
        {finding.evidence.map((item, index) => (
          <code key={index} className={styles.evidence}>
            {item.source}
            {item.detail ? <span className={styles.evidenceDetail}>{item.detail}</span> : null}
          </code>
        ))}
      </div>
      <span className={styles.confidence}>可信度：{confidenceText(finding.confidence)}</span>
    </div>
  );
}
