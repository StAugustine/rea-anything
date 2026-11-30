"use client";

import { useState } from "react";
import { endpointAddress, endpointLines, endpointTally, endpointVia } from "@/lib/endpoints";
import type { Endpoint, Finding } from "@/lib/types";
import styles from "./endpoints.module.css";
import { siteStyles } from "./Site";

export function EndpointList({ endpoints, findings, onPick }: { endpoints: Endpoint[]; findings: Finding[]; onPick: (seq: number) => void }) {
  const [copied, setCopied] = useState("");
  const tally = endpointTally(endpoints);
  const labels = new Map(findings.map((finding) => [finding.seq, finding.label]));

  async function copy() {
    try {
      await navigator.clipboard.writeText(`${endpointLines(endpoints)}\n`);
      setCopied("已复制，每行一个地址。");
    } catch {
      setCopied("复制没有成功，请手动选中下面的地址。");
    }
  }

  return (
    <section className={styles.section} id="endpoints" aria-labelledby="endpoints-title">
      <div className={styles.card}>
        <div className={styles.head}>
          <h2 className={styles.eyebrow}>它连向哪里</h2>
          <span className={styles.title} id="endpoints-title">
            {tally.total === 0 ? "发现里没有写到网络地址" : `${tally.total} 个地址，${tally.called} 个看到了发出请求的代码`}
            {tally.internal > 0 ? `，${tally.internal} 个是内网或本机地址` : ""}
          </span>
          <span className={styles.note}>
            地址取自上面各条发现的原文，内网地址也照原样列出。「看到请求」是读到了发请求的代码，「只在字符串里」是程序里有这个地址、没有确认会连。静态分析看不到域名实际解析到哪个 IP，也看不到运行时才拼出或下发的地址。
          </span>
        </div>
        {tally.total > 0 ? (
          <>
            <ul className={styles.list}>
              {endpoints.map((item) => (
                <li key={item.host} className={styles.row}>
                  <span className={styles.address}>
                    <code className={styles.host}>{endpointAddress(item)}</code>
                    {item.private ? <span className={styles.internal}>内网</span> : null}
                    <span className={item.confidence === "observed" ? styles.seen : styles.string}>{item.confidence === "observed" ? "看到请求" : "只在字符串里"}</span>
                  </span>
                  {endpointVia(item) !== "" ? <span className={styles.via}>{endpointVia(item)}</span> : null}
                  <span className={styles.cited}>
                    {item.findings.map((seq) => (
                      <button key={seq} type="button" className={styles.cite} onClick={() => onPick(seq)} aria-label={`看第 ${seq} 条发现：${labels.get(seq) ?? ""}`}>
                        {labels.get(seq) ?? `#${seq}`}
                      </button>
                    ))}
                  </span>
                </li>
              ))}
            </ul>
            <div className={styles.actions}>
              <button type="button" className={siteStyles.buttonQuiet} onClick={() => void copy()}>
                复制地址清单
              </button>
              {copied ? (
                <span className={styles.note} role="status">
                  {copied}
                </span>
              ) : null}
            </div>
          </>
        ) : null}
      </div>
    </section>
  );
}
