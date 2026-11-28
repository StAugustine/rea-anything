import { colorOfGroup, groupOfCategory, layoutCategories, lineOfGroup } from "@/lib/map";
import type { Category } from "@/lib/types";
import styles from "./map.module.css";

const maxDots = 14;

export function MiniMap({ categories, initial }: { categories: readonly Category[]; initial: string }) {
  const shown = categories.slice(0, maxDots);
  const points = layoutCategories(shown);
  return (
    <span className={styles.mini} aria-hidden="true">
      <svg className={styles.lines} viewBox="0 0 100 100" preserveAspectRatio="none">
        {shown.map((category, index) => {
          const point = points[index];
          if (!point) return null;
          return (
            <line
              key={index}
              x1="50"
              y1="50"
              x2={point.x}
              y2={point.y}
              stroke={lineOfGroup(groupOfCategory(category))}
              strokeWidth="1"
              vectorEffect="non-scaling-stroke"
            />
          );
        })}
      </svg>
      {shown.map((category, index) => {
        const point = points[index];
        if (!point) return null;
        return (
          <span
            key={index}
            className={styles.miniDot}
            style={{ left: `${point.x}%`, top: `${point.y}%`, background: colorOfGroup(groupOfCategory(category)) }}
          />
        );
      })}
      <span className={styles.miniCore}>{initial}</span>
    </span>
  );
}
