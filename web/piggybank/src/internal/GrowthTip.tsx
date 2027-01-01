import type { CSSProperties } from "react";
import styles from "./GrowthTip.module.css";

export type GrowthTipProps = {
  heading: string;
  value?: string;
  invested: string;
  growth: string;
  side?: "left" | "right";
  style?: CSSProperties;
};

/**
 * Both growth charts' scrub tip, in Chart's tip style: the date or year, the value when there is
 * one, then growth and invested beside their swatches, in the order the chart stacks them.
 */
export function GrowthTip({
  heading,
  value,
  invested,
  growth,
  side,
  style,
}: GrowthTipProps) {
  return (
    <span className={styles.tip} data-side={side} style={style}>
      <span className={styles.muted}>{heading}</span>
      {value !== undefined && <span>{value}</span>}
      <span className={styles.row}>
        <span
          className={`${styles.swatch} ${styles.growth}`}
          aria-hidden="true"
        />
        <span className={styles.muted}>{growth}</span>
      </span>
      <span className={styles.row}>
        <span
          className={`${styles.swatch} ${styles.invested}`}
          aria-hidden="true"
        />
        <span className={styles.muted}>{invested}</span>
      </span>
    </span>
  );
}
