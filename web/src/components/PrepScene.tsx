"use client";

import type { CSSProperties } from "react";
import { bytesText, currentStep, etaText, filledCells, prepTitle, rateOf, rateText, shareOf, stepNames, stepsOf, type PrepEvent, type PrepSample, type PrepStep } from "@/lib/prep";
import styles from "./prep-scene.module.css";

interface Props {
  prep: PrepEvent | undefined;
  samples: readonly PrepSample[];
  sawUnpack: boolean;
  sha256: string | undefined;
  elapsed: string;
}

const cells = 64;
const guards = ["断网，仅放行模型接口", "只读根文件系统", "非 root 运行", "丢弃全部特权", "结束即销毁"];

export function PrepScene({ prep, samples, sawUnpack, sha256, elapsed }: Props) {
  const step = currentStep(prep);
  const steps = stepsOf(sawUnpack);
  const at = step === undefined ? -1 : steps.indexOf(step);
  const filled = filledCells(prep, cells);
  const indeterminate = step === undefined || step === "unpack";
  const percent = Math.floor(shareOf(prep) * 100);
  const rate = rateOf(samples);

  return (
    <section className={styles.scene} aria-label="准备沙箱" data-step={step ?? "assign"}>
      <div className={styles.head}>
        <span className={styles.eyebrow}>
          <span className={styles.dot} aria-hidden="true" />
          准备{at >= 0 ? ` · ${at + 1}/${steps.length}` : ""}
        </span>
        {elapsed ? (
          <span className={styles.clock} data-live-clock="">
            已用 {elapsed}
          </span>
        ) : null}
      </div>
      <h2 className={styles.title} aria-live="polite">
        {prepTitle(prep)}
      </h2>

      <ol className={styles.rail} aria-label="准备步骤">
        {steps.map((name, index) => (
          <li key={name} className={styles.step} data-state={index < at ? "done" : index === at ? "now" : "next"} aria-current={index === at ? "step" : undefined}>
            <span className={styles.knot} aria-hidden="true">
              {index < at ? <Check /> : null}
            </span>
            {stepNames[name]}
          </li>
        ))}
      </ol>

      {step === "sandbox" ? (
        <ul className={styles.guards} aria-label="沙箱隔离">
          {guards.map((guard, index) => (
            <li key={guard} className={styles.guard} style={{ "--i": index } as CSSProperties}>
              <Check />
              {guard}
            </li>
          ))}
        </ul>
      ) : (
        <>
          {step === "transfer" || step === "verify" ? (
            <div className={styles.figures}>
              <span className={styles.percent}>
                {percent}
                <small>%</small>
              </span>
              <span className={styles.facts}>
                {prep ? <span>{bytesText(prep)}</span> : null}
                {step === "transfer" && rateText(rate) ? (
                  <span>
                    {rateText(rate)}
                    {etaText(prep, rate) ? ` · ${etaText(prep, rate)}` : ""}
                  </span>
                ) : null}
              </span>
            </div>
          ) : null}
          <div
            className={`${styles.blocks} ${indeterminate ? styles.scanning : ""}`}
            role="progressbar"
            aria-label="样本传输"
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={indeterminate ? undefined : percent}
            aria-valuetext={indeterminate ? prepTitle(prep) : `${percent}%`}
          >
            {Array.from({ length: cells }, (_, index) => (
              <span key={index} className={styles.block} data-state={indeterminate ? undefined : index < filled ? "in" : index === filled ? "head" : undefined} style={{ "--i": index } as CSSProperties} />
            ))}
          </div>
          {step === "verify" && sha256 ? <Fingerprint sha256={sha256} /> : <p className={styles.note}>{noteOf(step)}</p>}
        </>
      )}
    </section>
  );
}

function noteOf(step: PrepStep | undefined): string {
  if (step === "unpack") return "在断网、不带任何密钥的一次性容器里拆包，这一步不调用模型。";
  if (step === "transfer") return "每一格代表样本的 1/64，按沙箱实际收到的字节点亮；断线会从断点续传。";
  return "排到你了，正在为这次分析准备一台一次性的隔离沙箱。";
}

function Fingerprint({ sha256 }: { sha256: string }) {
  const head = sha256.slice(0, 16);
  const tail = sha256.slice(-8);
  return (
    <p className={styles.fingerprint}>
      <span className={styles.algo}>SHA-256</span>
      <span className={styles.hash} aria-label={`指纹 ${head}…${tail}`}>
        {[...`${head}…${tail}`].map((char, index) => (
          <span key={index} style={{ "--i": index } as CSSProperties}>
            {char}
          </span>
        ))}
      </span>
      <span className={styles.match}>与上传时一致才会开始分析</span>
    </p>
  );
}

function Check() {
  return (
    <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2.4} strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M5 12.5l4.5 4.5L19 7.5" />
    </svg>
  );
}
