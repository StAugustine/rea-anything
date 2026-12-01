"use client";

import { useEffect, useState, type CSSProperties } from "react";
import { formatBytes } from "@/lib/format";
import { hexRows, litSegments, segmentCount, windowBytes, windowStart } from "@/lib/hexdump";
import { remainingText, speedText, type UploadView } from "@/lib/upload-rate";
import styles from "./upload-meter.module.css";

interface Props {
  name: string;
  file: Blob;
  progress: UploadView | undefined;
}

type Phase = "connecting" | "sending" | "checking";

function phaseOf(progress: UploadView | undefined): Phase {
  if (!progress) return "connecting";
  return progress.sentBytes >= progress.totalBytes ? "checking" : "sending";
}

const phaseLabel: Record<Phase, string> = {
  connecting: "正在连接",
  sending: "上传中",
  checking: "正在校验文件",
};

function useWindowBytes(file: Blob, start: number): Uint8Array {
  const [bytes, setBytes] = useState<Uint8Array>(() => new Uint8Array(0));
  useEffect(() => {
    let cancelled = false;
    file
      .slice(start, start + windowBytes)
      .arrayBuffer()
      .then((buffer) => {
        if (!cancelled) setBytes(new Uint8Array(buffer));
      })
      .catch(() => {
        if (!cancelled) setBytes(new Uint8Array(0));
      });
    return () => {
      cancelled = true;
    };
  }, [file, start]);
  return bytes;
}

export function UploadMeter({ name, file, progress }: Props) {
  const phase = phaseOf(progress);
  const total = progress?.totalBytes ?? file.size;
  const sent = progress?.sentBytes ?? 0;
  const start = windowStart(sent, total);
  const bytes = useWindowBytes(file, start);
  const lit = litSegments(progress?.percent ?? 0);
  const indeterminate = phase === "connecting";
  const remaining = phase === "sending" ? remainingText(progress?.remainingSeconds) : "";

  return (
    <div className={styles.meter} data-phase={phase}>
      <div className={styles.head}>
        <span className={styles.name} title={name}>
          {name}
        </span>
        <span className={styles.phase}>
          <span className={styles.dot} aria-hidden="true" />
          {phaseLabel[phase]}
        </span>
      </div>

      <div className={styles.figures}>
        <span className={styles.percent}>
          {indeterminate ? "··" : (progress?.percent ?? 0)}
          <span className={styles.unit}>%</span>
        </span>
        <span className={styles.rate}>
          {phase === "sending" ? <span className={styles.speed}>{speedText(progress?.bytesPerSecond)}</span> : null}
          <span className={styles.bytes}>
            {`${formatBytes(sent)} / ${formatBytes(total)}${remaining ? ` · ${remaining}` : ""}`}
          </span>
        </span>
      </div>

      <div
        className={styles.segments}
        data-indeterminate={indeterminate || undefined}
        role="progressbar"
        aria-label="上传进度"
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={indeterminate ? undefined : (progress?.percent ?? 0)}
        aria-valuetext={indeterminate ? phaseLabel[phase] : `${progress?.percent ?? 0}%`}
      >
        {Array.from({ length: segmentCount }, (_, index) => (
          <span key={index} className={styles.segment} data-lit={!indeterminate && index < lit ? "" : undefined} data-head={!indeterminate && phase === "sending" && index === lit ? "" : undefined} style={{ "--i": index } as CSSProperties} />
        ))}
      </div>

      <div className={styles.hex} aria-hidden="true">
        {hexRows(bytes, start, sent, total).map((row) => (
          <div key={row.offset} className={styles.row}>
            <span className={styles.offset}>{row.offset}</span>
            <span className={styles.cells}>
              {row.cells.map((cell, index) => (
                <span key={index} className={styles.cell} data-state={cell.state}>
                  {cell.text}
                </span>
              ))}
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}
