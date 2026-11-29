import { buildTree } from "@/lib/tree";
import type { Finding } from "@/lib/types";
import type { MapSelection } from "./EvidenceMap";
import styles from "./evidence.module.css";

interface Props {
  findings: readonly Finding[];
  name: string;
  label: string;
  muted?: ReadonlySet<number>;
  selection: MapSelection | undefined;
  onSelect: (selection: MapSelection | undefined) => void;
}

export function FindingTree({ findings, name, label, muted, selection, onSelect }: Props) {
  const tree = buildTree(findings);
  if (tree.total === 0) return <p className={styles.treeEmpty}>还没有发现。</p>;
  const citing = new Map<string, number[]>();
  for (const group of tree.groups) {
    for (const cluster of group.clusters) {
      for (const finding of cluster.findings) {
        for (const source of finding.sources) citing.set(source.id, [...(citing.get(source.id) ?? []), finding.seq]);
      }
    }
  }
  return (
    <div className={styles.tree} role="group" aria-label={label} data-map="interactive">
      <p className={styles.treeRoot}>
        <span className={styles.treeRootName}>{name}</span>
        <span className={styles.treeCount}>
          {tree.total} 条发现{tree.notable > 0 ? ` · ${tree.notable} 条值得注意` : ""}
        </span>
      </p>
      {tree.groups.map((group) => (
        <section key={group.trio} className={styles.treeGroup}>
          <h3 className={styles.treeGroupName}>
            <span className={`${styles.dot} ${styles[`dot_${group.trio}`]}`} aria-hidden="true" />
            {group.name}
            <span className={styles.treeCount}>{group.count}</span>
          </h3>
          {group.clusters.map((cluster) => (
            <div key={cluster.category} className={styles.treeCluster}>
              <h4 className={styles.treeClusterName}>
                {cluster.name}
                <span className={styles.treeCount}>{cluster.count}</span>
              </h4>
              <ul className={styles.treeRows}>
                {cluster.findings.map((finding) => {
                  const active = selection?.kind === "finding" && selection.seq === finding.seq;
                  return (
                    <li key={finding.seq} className={`${styles.treeItem} ${muted?.has(finding.seq) ? styles.quiet : ""}`}>
                      <button
                        type="button"
                        className={`${styles.treeRow} ${active ? styles.treeRowActive : ""}`}
                        aria-pressed={active}
                        data-map-node="shown"
                        data-map-kind="finding"
                        onClick={() => onSelect(active ? undefined : { kind: "finding", seq: finding.seq })}
                      >
                        <span className={styles.treeLabel}>
                          {finding.label}
                          {finding.observed ? null : <span className={styles.treeTag}>推断</span>}
                          {finding.notable ? <span className={`${styles.treeTag} ${styles.treeTagNotable}`}>值得注意</span> : null}
                        </span>
                      </button>
                      <span className={styles.treeSources}>
                        {finding.sources.map((source) => {
                          const chosen = selection?.kind === "origin" && selection.id === source.id;
                          return (
                            <button
                              key={source.id}
                              type="button"
                              className={`${styles.treeSource} ${chosen ? styles.treeSourceActive : ""}`}
                              aria-pressed={chosen}
                              aria-label={`${source.title}，撑起 ${citing.get(source.id)?.length ?? 0} 条发现`}
                              data-map-node="shown"
                              data-map-kind="origin"
                              onClick={() => onSelect(chosen ? undefined : { kind: "origin", id: source.id, label: source.label, title: source.title, seqs: citing.get(source.id) ?? [] })}
                            >
                              {source.label}
                            </button>
                          );
                        })}
                      </span>
                    </li>
                  );
                })}
              </ul>
            </div>
          ))}
        </section>
      ))}
    </div>
  );
}
