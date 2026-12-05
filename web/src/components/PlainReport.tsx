"use client";

import { useState } from "react";
import { certaintyName, type Flow, flowsHeadline } from "@/lib/story";
import type { Confidence, Story, StoryCitation, StoryItem } from "@/lib/types";
import styles from "./plain.module.css";

type Cite = (seq: number) => void;

function Certainty({ confidence }: { confidence: Confidence }) {
  return (
    <span className={styles.certainty}>
      <span className={`${styles.dot} ${confidence === "observed" ? "" : styles.dotInferred}`} aria-hidden="true" />
      {certaintyName(confidence)}
    </span>
  );
}

function Sources({ citation, onCite, certainty = true }: { citation: StoryCitation; onCite: Cite; certainty?: boolean }) {
  return (
    <span className={styles.sources}>
      {certainty ? <Certainty confidence={citation.confidence} /> : <span />}
      <span className={styles.sourceLinks}>
        {citation.findings.map((seq) => (
          <button key={seq} type="button" className={styles.source} onClick={() => onCite(seq)} aria-label={`查看第 ${seq} 条发现的证据`}>
            #{seq}
          </button>
        ))}
      </span>
    </span>
  );
}

function Heading({ eyebrow, title, hot }: { eyebrow: string; title: string; hot?: boolean }) {
  return (
    <div className={styles.heading}>
      <span className={`${styles.eyebrow} ${hot ? styles.eyebrowHot : ""}`}>{eyebrow}</span>
      <h2 className={styles.title}>{title}</h2>
    </div>
  );
}

function Steps({ steps, onCite }: { steps: StoryItem[]; onCite: Cite }) {
  return (
    <section className={styles.section} aria-labelledby="plain-steps">
      <Heading eyebrow="一步步看它干了啥" title={`它在你设备上依次做的 ${steps.length} 件事`} hot />
      <ol className={styles.steps} id="plain-steps">
        {steps.map((step, index) => (
          <li key={index} className={`${styles.step} ${step.undisclosed ? styles.hidden : ""}`}>
            <span className={styles.stepTop}>
              <span className={styles.stepNo}>{index + 1}</span>
              {step.undisclosed ? <span className={styles.untold}>没告诉你</span> : null}
            </span>
            <h3 className={styles.itemTitle}>{step.title}</h3>
            <p className={styles.itemBody}>{step.body}</p>
            <Sources citation={step} onCite={onCite} />
          </li>
        ))}
      </ol>
    </section>
  );
}

function Knows({ story, onCite }: { story: Story; onCite: Cite }) {
  const knows = story.knows ?? [];
  return (
    <section className={styles.section}>
      <Heading eyebrow="关于你" title={`关于你，它可能知道 ${knows.length} 件事`} hot />
      <div className={styles.cards}>
        {knows.map((know, index) => (
          <article key={index} className={styles.card}>
            <span className={styles.cardEyebrow}>{know.data}</span>
            <h3 className={styles.knowTitle}>{know.subject}</h3>
            <span className={styles.route}>
              <span className={styles.routeFrom}>你的设备</span>
              <span className={styles.routeLine} aria-hidden="true" />
              <span className={styles.routeTo}>{know.holder}</span>
            </span>
            <Sources citation={know} onCite={onCite} />
          </article>
        ))}
      </div>
    </section>
  );
}

function Secrets({ secrets, onCite }: { secrets: StoryItem[]; onCite: Cite }) {
  const [open, setOpen] = useState<ReadonlySet<number>>(new Set());
  const reveal = (index: number) => setOpen((current) => new Set([...current, index]));
  return (
    <section className={styles.section} id="secrets">
      <div className={styles.headingRow}>
        <Heading eyebrow="说明书没写的" title={`这 ${secrets.length} 件事，它没告诉你`} hot />
        {open.size < secrets.length ? (
          <button type="button" className={styles.quiet} onClick={() => setOpen(new Set(secrets.map((_, index) => index)))}>
            全部揭开
          </button>
        ) : null}
      </div>
      <div className={styles.cards}>
        {secrets.map((secret, index) => {
          const shown = open.has(index);
          return (
            <article key={index} className={`${styles.card} ${styles.secret} ${shown ? "" : styles.sealed}`} data-secret={shown ? "open" : "sealed"}>
              <span className={styles.secretTop}>
                <span className={styles.secretNo}>0{index + 1}</span>
                <Certainty confidence={secret.confidence} />
              </span>
              <h3 className={styles.secretTitle}>{secret.title}</h3>
              {shown ? (
                <>
                  <p className={styles.itemBody}>{secret.body}</p>
                  <Sources citation={secret} onCite={onCite} certainty={false} />
                </>
              ) : (
                <>
                  <span className={styles.bars} aria-hidden="true">
                    <span />
                    <span />
                    <span />
                  </span>
                  <button type="button" className={styles.reveal} onClick={() => reveal(index)}>
                    掀开看看
                  </button>
                </>
              )}
            </article>
          );
        })}
      </div>
    </section>
  );
}

function Features({ features, onCite }: { features: StoryItem[]; onCite: Cite }) {
  return (
    <section className={styles.section}>
      <Heading eyebrow="产品功能" title="明面上能帮你干啥" />
      <div className={styles.cards}>
        {features.map((feature, index) => (
          <article key={index} className={`${styles.card} ${styles.feature}`}>
            <h3 className={styles.itemTitle}>{feature.title}</h3>
            <p className={styles.itemBody}>{feature.body}</p>
            <Sources citation={feature} onCite={onCite} />
          </article>
        ))}
      </div>
    </section>
  );
}

function Flows({ flows, onCite }: { flows: Flow[]; onCite: Cite }) {
  return (
    <section className={`${styles.section} ${styles.panel}`}>
      <Heading eyebrow="代码里的地址" title={flowsHeadline(flows)} hot />
      <p className={styles.note}>这些地址写在程序里，不代表它一定会连过去；要连不连，点 # 号看证据。</p>
      <ul className={styles.flows}>
        {flows.map((flow) => (
          <li key={flow.name} className={styles.flow}>
            <span className={styles.routeFrom}>你的设备</span>
            <span className={`${styles.routeLine} ${flow.named ? styles.routeHot : ""}`} aria-hidden="true" />
            <span className={styles.flowName}>{flow.name}</span>
            <span className={styles.flowHosts}>{flow.named || flow.internal ? flow.hosts.join("、") : ""}</span>
            <span className={styles.sourceLinks}>
              {flow.findings.slice(0, 4).map((seq) => (
                <button key={seq} type="button" className={styles.source} onClick={() => onCite(seq)} aria-label={`查看第 ${seq} 条发现的证据`}>
                  #{seq}
                </button>
              ))}
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}

export function PlainReport({ story, flows, onCite }: { story: Story; flows: Flow[]; onCite: Cite }) {
  return (
    <div className={styles.plain}>
      {story.steps && story.steps.length > 0 ? <Steps steps={story.steps} onCite={onCite} /> : null}
      {story.knows && story.knows.length > 0 ? <Knows story={story} onCite={onCite} /> : null}
      {story.secrets && story.secrets.length > 0 ? <Secrets secrets={story.secrets} onCite={onCite} /> : null}
      {story.features && story.features.length > 0 ? <Features features={story.features} onCite={onCite} /> : null}
      {flows.length > 0 ? <Flows flows={flows} onCite={onCite} /> : null}
      <p className={styles.legend}>
        <span className={styles.dot} aria-hidden="true" />
        亲眼看到：在代码里直接读到
        <span className={`${styles.dot} ${styles.dotInferred}`} aria-hidden="true" />
        推断：由看到的东西推出来，还没逐行核实。点 # 号可以看每一条的证据。
      </p>
    </div>
  );
}

export function ReadingToggle({ reading, onChange }: { reading: "plain" | "tech"; onChange: (next: "plain" | "tech") => void }) {
  return (
    <span className={styles.toggle} role="group" aria-label="阅读方式">
      <button type="button" className={styles.toggleOption} aria-pressed={reading === "plain"} onClick={() => onChange("plain")}>
        看得懂
      </button>
      <button type="button" className={styles.toggleOption} aria-pressed={reading === "tech"} onClick={() => onChange("tech")}>
        技术向
      </button>
    </span>
  );
}
