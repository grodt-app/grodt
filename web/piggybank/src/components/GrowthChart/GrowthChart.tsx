import { type KeyboardEvent, type PointerEvent, useState } from "react";
import { GrowthTip } from "../../internal/GrowthTip";
import type { ChartAmount } from "../Chart/Chart";
import styles from "./GrowthChart.module.css";

export type GrowthPoint = {
  date: string;
  value: ChartAmount;
  invested: ChartAmount;
  growth: ChartAmount;
};

export type GrowthChartProps = {
  points: GrowthPoint[];
  label: string;
  investedText: (amount: string) => string;
  growthText: (amount: string) => string;
};

/**
 * Invested as a solid area, growth as a hatched band up to the value, and the value line on top,
 * all in ink. Scrubbing shows the date, the value, invested and growth.
 */
export function GrowthChart({
  points,
  label,
  investedText,
  growthText,
}: GrowthChartProps) {
  const [at, setAt] = useState<number | null>(null);
  if (points.length === 0) return null;
  const values = points.map((p) => Number(p.value.amount));
  const invested = points.map((p) => Number(p.invested.amount));
  const high = Math.max(...values, ...invested);
  const top = high > 0 ? high * 1.08 : 1;
  const low = Math.min(0, ...values, ...invested);
  // In a 0–100 box both ways, stretched to the element; strokes keep their width.
  const x = (i: number) =>
    points.length === 1 ? 50 : (i / (points.length - 1)) * 100;
  const y = (v: number) => ((top - v) / (top - low)) * 100;
  const line = (list: number[]) =>
    list.map((v, i) => `${i ? "L" : "M"}${x(i)},${y(v)}`).join("");
  const last = points.length - 1;
  const single = points.length === 1;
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
  const band = single
    ? null
    : `polygon(${[
        ...points.map(
          (p, index) =>
            `${x(index)}% ${y(Math.max(Number(p.value.amount), Number(p.invested.amount)))}%`,
        ),
        ...points
          .map((p, index) => `${x(index)}% ${y(Number(p.invested.amount))}%`)
          .reverse(),
      ].join(",")})`;
  return (
    <div
      className={styles.root}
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
      {band && (
        <span
          className={styles.growth}
          aria-hidden="true"
          style={{ clipPath: band }}
        />
      )}
      <svg
        className={styles.plot}
        viewBox="0 0 100 100"
        preserveAspectRatio="none"
        aria-hidden="true"
      >
        {!single && (
          <path
            className={styles.invested}
            d={`${line(invested)}L${x(last)},${y(0)}L${x(0)},${y(0)}Z`}
          />
        )}
        {!single && (
          <path
            className={styles.line}
            d={line(values)}
            vectorEffect="non-scaling-stroke"
          />
        )}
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
      {(single || i !== null) && (
        <>
          <span
            className={styles.dot}
            style={{
              left: `${x(i ?? 0)}%`,
              top: `${y(values[i ?? 0])}%`,
            }}
          />
          {i !== null && (
            <span
              className={styles.dot}
              data-kind="invested"
              style={{ left: `${x(i)}%`, top: `${y(invested[i])}%` }}
            />
          )}
        </>
      )}
      {i !== null && shown && (
        <GrowthTip
          heading={shown.date}
          value={shown.value.text}
          invested={investedText(shown.invested.text)}
          growth={growthText(shown.growth.text)}
          side={x(i) > 50 ? "left" : "right"}
          style={{ left: `${x(i)}%` }}
        />
      )}
    </div>
  );
}
