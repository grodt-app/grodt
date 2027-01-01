import { type KeyboardEvent, type PointerEvent, useState } from "react";
import type { SignedFigure } from "../Figure/Figure";
import styles from "./Chart.module.css";

export type ChartAmount = {
  amount: string;
  text: string;
};

export type ChartPoint = {
  date: string;
  value: ChartAmount;
};

export type ChartData = {
  change: SignedFigure;
  return: SignedFigure;
  points: ChartPoint[];
};

export type ChartProps = {
  points: ChartPoint[];
  label: string;
  sparkline?: boolean;
  tall?: boolean;
};

/**
 * One series as an SVG area (or a sparkline, thinner and shorter), in ink whichever way it moved,
 * with a dashed line at the first. Pointing at it, or moving along it with the arrow keys, shows
 * the date and the full amount of the nearest point. The amounts are the server's exact numbers,
 * parsed only to draw. Tall makes it taller.
 */
export function Chart({
  points,
  label,
  sparkline = false,
  tall = false,
}: ChartProps) {
  const [at, setAt] = useState<number | null>(null);
  if (points.length === 0) return null;
  const ys = points.map((p) => Number(p.value.amount));
  const first = ys[0];
  const low = Math.min(...ys);
  const high = Math.max(...ys);
  const pad = (high - low) * 0.08 || Math.abs(high) * 0.08 || 1;
  const top = high + pad;
  const span = top - (low - pad);
  // In a 0–100 box both ways, stretched to the element; strokes keep their width.
  const x = (i: number) =>
    points.length === 1 ? 50 : (i / (points.length - 1)) * 100;
  const y = (v: number) => ((top - v) / span) * 100;
  const line = ys.map((v, i) => `${i ? "L" : "M"}${x(i)},${y(v)}`).join("");
  const direction = ys[ys.length - 1] >= first ? "up" : "down";
  const last = points.length - 1;
  // The point pointed at, kept within points when a new range has fewer.
  const i = at === null ? null : Math.min(at, last);
  const pointAt = (e: PointerEvent<HTMLDivElement>) => {
    const box = e.currentTarget.getBoundingClientRect();
    const ratio = Math.min(1, Math.max(0, (e.clientX - box.left) / box.width));
    setAt(Math.round(ratio * last));
  };
  const key = (e: KeyboardEvent<HTMLDivElement>) => {
    const moves: Record<string, number> = {
      ArrowLeft: (i ?? last) - 1,
      ArrowRight: (i ?? last) + 1,
      PageDown: (i ?? last) - 10,
      PageUp: (i ?? last) + 10,
      Home: 0,
      End: last,
    };
    if (!(e.key in moves)) return;
    e.preventDefault();
    setAt(Math.min(last, Math.max(0, moves[e.key])));
  };
  const shown = i === null ? null : points[i];
  return (
    <div
      className={styles.root}
      data-direction={direction}
      data-sparkline={sparkline}
      data-tall={tall}
      role="slider"
      tabIndex={0}
      aria-label={label}
      aria-valuemin={0}
      aria-valuemax={last}
      aria-valuenow={i ?? last}
      aria-valuetext={`${points[i ?? last].date}: ${points[i ?? last].value.text}`}
      onPointerMove={pointAt}
      onPointerDown={pointAt}
      onPointerLeave={() => setAt(null)}
      onKeyDown={key}
      onFocus={() => setAt(last)}
      onBlur={() => setAt(null)}
    >
      <svg
        className={styles.plot}
        viewBox="0 0 100 100"
        preserveAspectRatio="none"
        aria-hidden="true"
      >
        <path
          className={styles.area}
          d={`${line}L${x(last)},100L${x(0)},100Z`}
        />
        <path
          className={styles.line}
          d={line}
          vectorEffect="non-scaling-stroke"
        />
        <line
          className={styles.start}
          x1="0"
          x2="100"
          y1={y(first)}
          y2={y(first)}
          vectorEffect="non-scaling-stroke"
        />
        {i !== null && (
          <line
            className={styles.cross}
            x1={x(i)}
            x2={x(i)}
            y1="0"
            y2="100"
            vectorEffect="non-scaling-stroke"
          />
        )}
      </svg>
      {i !== null && shown && (
        <>
          <span
            className={styles.dot}
            style={{ left: `${x(i)}%`, top: `${y(ys[i])}%` }}
          />
          <span
            className={styles.tip}
            data-side={x(i) > 50 ? "left" : "right"}
            style={{ left: `${x(i)}%` }}
          >
            <strong>{shown.value.text}</strong>
            <span className={styles.date}>{shown.date}</span>
          </span>
        </>
      )}
    </div>
  );
}
