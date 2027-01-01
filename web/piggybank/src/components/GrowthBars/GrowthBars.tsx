import { type KeyboardEvent, type PointerEvent, useId, useState } from "react";
import { GrowthTip } from "../../internal/GrowthTip";
import type { ChartAmount } from "../Chart/Chart";
import styles from "./GrowthBars.module.css";

export type GrowthBar = {
  label: string;
  invested: ChartAmount;
  growth: ChartAmount;
};

export type GrowthBarsProps = {
  bars: GrowthBar[];
  label: string;
  investedText: (amount: string) => string;
  growthText: (amount: string) => string;
};

/** Two bars per year: what was invested, and the growth (below the axis when negative). */
export function GrowthBars({
  bars,
  label,
  investedText,
  growthText,
}: GrowthBarsProps) {
  const [active, setActive] = useState<number | null>(null);
  const hatchId = useId();
  if (bars.length === 0) return null;
  const height = 224;
  const pad = 16;
  const top = 48;
  const bottom = 192;
  const width = Math.max(360, bars.length * 80 + pad * 2);
  const group = (width - pad * 2) / bars.length;
  const barWidth = Math.min(18, (group - 8) / 2);
  const barGap = 4;
  const maxPositive = Math.max(
    ...bars.map((bar) =>
      Math.max(Number(bar.invested.amount), Number(bar.growth.amount), 0),
    ),
    1,
  );
  const maxNegative = Math.max(
    ...bars.map((bar) =>
      Math.max(-Number(bar.growth.amount), -Number(bar.invested.amount), 0),
    ),
    0,
  );
  const total = maxPositive + maxNegative;
  const scale = (bottom - top) / total;
  const zeroY = top + maxPositive * scale;
  const barTop = (value: number) => zeroY - value * scale;
  const barHeight = (value: number) => Math.abs(value) * scale;
  const last = bars.length - 1;
  // The bar picked, kept within bars when a new range has fewer.
  const at = active === null ? null : Math.min(active, last);
  const pick = (event: PointerEvent<SVGSVGElement>) => {
    const box = event.currentTarget.getBoundingClientRect();
    const x = ((event.clientX - box.left) / box.width) * width;
    const index = Math.floor((x - pad) / group);
    setActive(Math.min(last, Math.max(0, index)));
  };
  const key = (event: KeyboardEvent<HTMLDivElement>) => {
    const moves: Record<string, number> = {
      ArrowLeft: (at ?? last) - 1,
      ArrowRight: (at ?? last) + 1,
      Home: 0,
      End: last,
    };
    if (!(event.key in moves)) return;
    event.preventDefault();
    setActive(Math.min(last, Math.max(0, moves[event.key])));
  };
  const shown = at === null ? null : bars[at];
  const shownAt = at ?? last;
  const shownCenter = ((pad + (shownAt + 0.5) * group) / width) * 100;
  return (
    <div
      className={styles.root}
      data-dense={bars.length > 6}
      role="slider"
      tabIndex={0}
      aria-label={label}
      aria-valuemin={0}
      aria-valuemax={last}
      aria-valuenow={shownAt}
      aria-valuetext={`${bars[shownAt].label}: ${investedText(bars[shownAt].invested.text)} · ${growthText(bars[shownAt].growth.text)}`}
      onKeyDown={key}
      onFocus={() => setActive(last)}
      onBlur={() => setActive(null)}
    >
      <div className={styles.chart} style={{ maxWidth: `${width}px` }}>
        <svg
          className={styles.svg}
          width={width}
          height={height}
          viewBox={`0 0 ${width} ${height}`}
          aria-hidden="true"
          onPointerDown={pick}
          onPointerMove={pick}
          onPointerLeave={() => setActive(null)}
          onPointerCancel={() => setActive(null)}
        >
          <defs>
            <pattern
              id={hatchId}
              width="5"
              height="5"
              patternUnits="userSpaceOnUse"
              patternTransform="rotate(45)"
            >
              <line className={styles.hatch} x1="0" y1="0" x2="0" y2="5" />
            </pattern>
          </defs>
          <line
            className={styles.axis}
            x1={pad}
            x2={width - pad}
            y1={zeroY}
            y2={zeroY}
          />
          {bars.map((bar, index) => {
            const center = pad + (index + 0.5) * group;
            const investedX = center - barWidth - barGap / 2;
            const growthX = center + barGap / 2;
            const investedValue = Number(bar.invested.amount);
            const growthValue = Number(bar.growth.amount);
            return (
              <g
                key={bar.label}
                className={styles.group}
                data-dimmed={at !== null && at !== index ? "true" : undefined}
              >
                <rect
                  className={styles.invested}
                  x={investedX}
                  y={investedValue >= 0 ? barTop(investedValue) : zeroY}
                  width={barWidth}
                  height={barHeight(investedValue)}
                />
                <rect
                  className={styles.growth}
                  x={growthX}
                  y={growthValue >= 0 ? barTop(growthValue) : zeroY}
                  width={barWidth}
                  height={barHeight(growthValue)}
                  fill={`url(#${hatchId})`}
                />
                <text
                  className={
                    index % 2 === 1
                      ? `${styles.label} ${styles.labelAlt}`
                      : styles.label
                  }
                  x={center}
                  y={bottom + 20}
                >
                  {bar.label}
                </text>
              </g>
            );
          })}
        </svg>
        {shown && (
          <GrowthTip
            heading={shown.label}
            invested={investedText(shown.invested.text)}
            growth={growthText(shown.growth.text)}
            style={shownCenter < 50 ? { right: 0 } : { left: 0 }}
          />
        )}
      </div>
    </div>
  );
}
