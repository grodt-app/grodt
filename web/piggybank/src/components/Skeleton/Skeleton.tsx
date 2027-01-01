import styles from "./Skeleton.module.css";

export type SkeletonProps = {
  label: string;
  lines?: 1 | 2 | 3;
};

const bars: Record<1 | 2 | 3, number[]> = {
  1: [1],
  2: [1, 2],
  3: [1, 2, 3],
};

/** Placeholder bars, labelled for a screen reader, while content loads. */
export function Skeleton({ label, lines = 2 }: SkeletonProps) {
  return (
    <div className={styles.root} role="status" aria-label={label}>
      {bars[lines].map((bar) => (
        <span key={bar} data-bar="" />
      ))}
    </div>
  );
}
