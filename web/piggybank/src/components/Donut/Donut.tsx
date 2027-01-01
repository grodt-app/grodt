import styles from "./Donut.module.css";

/** The series colours a slice can take, as the palette's token names. */
export type DonutColor =
  | "series-1"
  | "series-2"
  | "series-3"
  | "series-4"
  | "series-5"
  | "series-6"
  | "series-7"
  | "series-cash"
  | "series-other";

export type DonutSlice = {
  key: string;
  ratio: string;
  color: DonutColor;
};

export type DonutProps = {
  slices: DonutSlice[];
};

const radius = 40;
const around = 2 * Math.PI * radius;
const gap = 1; // between slices, in the 100-unit box: about 2px at its usual size

/**
 * A donut of slices, clockwise from the top in their order, with a gap of the surface between
 * them. It is a picture only, hidden from a screen reader: its legend says what it shows.
 */
export function Donut({ slices }: DonutProps) {
  const total = slices.reduce((sum, s) => sum + Number(s.ratio), 0);
  let start = 0;
  return (
    <svg className={styles.root} viewBox="0 0 100 100" aria-hidden="true">
      {slices.map((s) => {
        const length = total > 0 ? (Number(s.ratio) / total) * around : 0;
        const drawn = slices.length > 1 ? Math.max(length - gap, 0.1) : length;
        const offset = -start;
        start += length;
        return (
          <circle
            key={s.key}
            cx="50"
            cy="50"
            r={radius}
            fill="none"
            stroke={`var(--pb-color-${s.color})`}
            strokeWidth="14"
            strokeLinecap="butt"
            strokeDasharray={`${drawn} ${around}`}
            strokeDashoffset={offset}
            transform="rotate(-90 50 50)"
          />
        );
      })}
    </svg>
  );
}
