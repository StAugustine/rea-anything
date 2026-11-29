import { estimateWidth } from "@/lib/evidence-layout";
import { layoutOrbit, orbitBounds, type OrbitItem } from "@/lib/orbit-layout";
import styles from "./orbit.module.css";

interface Props {
  items: readonly OrbitItem[];
  initial: string;
  label: string;
  labels?: boolean;
  selectedSeq?: number | undefined;
  whole?: boolean;
}

const margin = 12;
const wholeInset = 240;
const labelFont = 12.5;

function fitted(text: string, width: number): string {
  if (estimateWidth(text, labelFont) <= width) return text;
  const runes = [...text];
  while (runes.length > 1 && estimateWidth(`${runes.join("")}…`, labelFont) > width) runes.pop();
  return `${runes.join("")}…`;
}

export function OrbitMap({ items, initial, label, labels, selectedSeq, whole }: Props) {
  const layout = layoutOrbit(items, { labels: labels === true });
  const view = whole ? { x: wholeInset, y: wholeInset * 0.4, width: layout.width - wholeInset * 2, height: layout.height - wholeInset * 0.8 } : orbitBounds(layout, margin);
  return (
    <svg className={styles.orbit} viewBox={`${view.x} ${view.y} ${view.width} ${view.height}`} role="img" aria-label={label} data-map="static">
      <ellipse className={styles.ring} cx={layout.width / 2} cy={layout.height / 2} rx={layout.hubRing.rx} ry={layout.hubRing.ry} />
      {layout.hubs.map((hub) => (
        <path key={hub.category} className={`${styles.spoke} ${styles[`line_${hub.trio}`]}`} d={hub.path} />
      ))}
      {layout.nodes.map((node) => (
        <path key={node.index} className={`${styles.link} ${styles[`line_${node.trio}`]} ${node.observed ? "" : styles.linkInferred}`} d={node.path} />
      ))}
      {layout.hubs.map((hub) => (
        <g key={hub.category}>
          <circle className={`${styles.hub} ${styles[`fill_${hub.trio}`]}`} cx={hub.x} cy={hub.y} r={5} />
          {labels ? (
            <text className={styles.hubName} x={hub.x} y={hub.y - 12} textAnchor="middle">
              {hub.name}
            </text>
          ) : null}
        </g>
      ))}
      {layout.nodes
        .filter((node) => node.seq !== undefined && node.seq === selectedSeq)
        .map((node) => (
          <circle key={node.index} className={styles.halo} cx={node.x} cy={node.y} r={11} />
        ))}
      {layout.nodes.map((node) => (
        <g key={node.index} data-map-node="shown">
          {node.notable ? <circle className={styles.notable} cx={node.x} cy={node.y} r={11} /> : null}
          <circle className={`${styles.dot} ${styles[`fill_${node.trio}`]} ${node.observed ? "" : styles.dotInferred}`} cx={node.x} cy={node.y} r={6.5} />
          {node.box && node.label ? (
            <text className={styles.label} x={node.side === 1 ? node.box.x : node.box.x + node.box.width} y={node.box.y + node.box.height / 2} textAnchor={node.side === 1 ? "start" : "end"} dominantBaseline="central">
              {fitted(node.label, node.box.width)}
            </text>
          ) : null}
        </g>
      ))}
      <g data-map-center="">
        <rect className={styles.center} x={layout.center.x} y={layout.center.y} width={layout.center.width} height={layout.center.height} rx={26} />
        <text className={styles.initial} x={layout.width / 2} y={layout.height / 2} textAnchor="middle" dominantBaseline="central">
          {initial}
        </text>
      </g>
    </svg>
  );
}
