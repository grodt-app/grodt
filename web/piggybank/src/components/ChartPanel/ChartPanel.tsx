import { useId } from "react";
import { ChangeLine, type ChartPanelExplain } from "../ChangeLine/ChangeLine";
import { Chart, type ChartData } from "../Chart/Chart";
import type { DirectionLabels } from "../Figure/Figure";
import { SegmentedControl } from "../SegmentedControl/SegmentedControl";
import styles from "./ChartPanel.module.css";

export type { ChartPanelExplain } from "../ChangeLine/ChangeLine";

export type ChartPanelProps = {
  chart: ChartData;
  range: string;
  onRange: (range: string) => void;
  stale: boolean;
  label: string;
  sparkline?: boolean;
  changeLabel: string;
  returnLabel: string;
  words: string;
  directionLabels?: DirectionLabels;
  explain?: ChartPanelExplain;
  rangeLegend: string;
  ranges: string[];
  rangeLabels?: Record<string, string>;
};

/**
 * A screen's chart: the change over the range with its return and the range in words, an info
 * button that works the change out, then the chart and its range switch. While a new range loads
 * (stale), the old chart stays, dimmed.
 */
export function ChartPanel({
  chart,
  range,
  onRange,
  stale,
  label,
  sparkline = false,
  changeLabel,
  returnLabel,
  words,
  directionLabels,
  explain,
  rangeLegend,
  ranges,
  rangeLabels,
}: ChartPanelProps) {
  const name = useId();
  return (
    <div
      className={styles.root}
      data-stale={stale}
      aria-busy={stale ? "true" : undefined}
    >
      <ChangeLine
        change={chart.change}
        return={chart.return}
        words={words}
        changeLabel={changeLabel}
        returnLabel={returnLabel}
        directionLabels={directionLabels}
        explain={explain}
      />
      <Chart points={chart.points} label={label} sparkline={sparkline} tall />
      <SegmentedControl
        legend={rangeLegend}
        name={`${name}-range`}
        value={range}
        options={ranges.map((r): [string, string] => [
          r,
          rangeLabels?.[r] ?? r,
        ])}
        fill
        onChange={onRange}
      />
    </div>
  );
}
