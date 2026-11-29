"use client";

import { useEffect, useRef, useState } from "react";
import { buildTree } from "@/lib/tree";
import type { Finding } from "@/lib/types";
import type { MapSelection } from "./EvidenceMap";
import styles from "./evidence.module.css";

interface Props {
  findings: readonly Finding[];
  name: string;
  label: string;
  muted?: ReadonlySet<number>;
  collapsible?: boolean;
  following?: boolean;
  selection: MapSelection | undefined;
  onSelect: (selection: MapSelection | undefined) => void;
}

const mostPips = 10;

export function FindingTree({ findings, name, label, muted, collapsible, following, selection, onSelect }: Props) {
  const tree = buildTree(findings);
  const box = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState<ReadonlySet<string>>();
  const fallback = following ? findings.at(-1)?.category : tree.groups[0]?.clusters[0]?.category;
  const selectedSeq = selection?.kind === "finding" ? selection.seq : undefined;
  const selectedCategory = selectedSeq === undefined ? undefined : findings.find((finding) => finding.seq === selectedSeq)?.category;

  const isOpen = (category: string) => (open === undefined ? category === fallback : open.has(category)) || category === selectedCategory;

  useEffect(() => {
    if (!collapsible || selectedSeq === undefined) return;
    const row = box.current?.querySelector(`[data-seq="${selectedSeq}"]`);
    if (row instanceof HTMLElement && row.offsetParent !== null) row.scrollIntoView({ block: "start" });
  }, [collapsible, selectedSeq]);

  function toggle(category: string) {
    const wasOpen = isOpen(category);
    if (wasOpen && category === selectedCategory) onSelect(undefined);
    setOpen((current) => {
      const next = new Set(current ?? (fallback ? [fallback] : []));
      if (wasOpen) next.delete(category);
      else next.add(category);
      return next;
    });
  }

  if (tree.total === 0) return <p className={styles.treeEmpty}>{following === false ? "没有发现。" : "还没有发现。"}</p>;
  const citing = new Map<string, number[]>();
  for (const group of tree.groups) {
    for (const cluster of group.clusters) {
      for (const finding of cluster.findings) {
        for (const source of finding.sources) citing.set(source.id, [...(citing.get(source.id) ?? []), finding.seq]);
      }
    }
  }
  return (
    <div className={`${styles.tree} ${collapsible ? styles.treeFolded : ""}`} role="group" aria-label={label} data-map="interactive" ref={box}>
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
            <div key={cluster.category} className={`${styles.treeCluster} ${collapsible ? `${styles.treeClusterFold} ${styles[`fold_${cluster.trio}`] ?? ""}` : ""}`}>
              {collapsible ? (
                <h4 className={styles.treeFoldHeading}>
                  <button type="button" className={styles.treeFold} aria-expanded={isOpen(cluster.category)} onClick={() => toggle(cluster.category)}>
                    <span className={styles.treeFoldName}>
                      <span className={`${styles.dot} ${styles[`dot_${cluster.trio}`]}`} aria-hidden="true" />
                      {cluster.name}
                    </span>
                    <span className={styles.treeFoldMeta}>
                      <span className={styles.treeCount}>{cluster.count}</span>
                      <span className={styles.treePips} aria-hidden="true">
                        {cluster.findings.slice(0, mostPips).map((finding) => (
                          <span key={finding.seq} className={`${styles.treePip} ${styles[`dot_${cluster.trio}`]} ${finding.observed ? "" : styles.dotInferred}`} />
                        ))}
                      </span>
                    </span>
                  </button>
                </h4>
              ) : (
                <h4 className={styles.treeClusterName}>
                  {cluster.name}
                  <span className={styles.treeCount}>{cluster.count}</span>
                </h4>
              )}
              {collapsible && !isOpen(cluster.category) ? null : (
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
                        data-seq={finding.seq}
                        onClick={() => onSelect(active ? undefined : { kind: "finding", seq: finding.seq })}
                      >
                        <span className={styles.treeLabel}>
                          <span className={`${styles.treeRowDot} ${styles[`dot_${cluster.trio}`]} ${finding.observed ? "" : styles.dotInferred}`} aria-hidden="true" />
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
              )}
            </div>
          ))}
        </section>
      ))}
    </div>
  );
}
