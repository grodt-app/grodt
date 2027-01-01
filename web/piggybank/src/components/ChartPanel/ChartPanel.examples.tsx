import { useState } from "react";
import type { Example } from "#internal/examples";
import type { ChartData, ChartPoint } from "../Chart/Chart";
import { ChartPanel } from "./ChartPanel";

function point(date: string, amount: string, text: string): ChartPoint {
  return {
    date,
    value: { amount, text },
  };
}

const chart: ChartData = {
  change: { text: "+€10.00", direction: "up" },
  return: { text: "+10.0%", direction: "up" },
  points: [
    point("2026-01-01", "100", "€100.00"),
    point("2026-01-15", "104", "€104.00"),
    point("2026-02-01", "102", "€102.00"),
    point("2026-02-15", "110", "€110.00"),
  ],
};

const ranges = ["1W", "1M", "3M", "6M", "YTD", "1Y", "ALL"];

const words: Record<string, string> = {
  "1W": "past week",
  "1M": "past month",
  "3M": "past 3 months",
  "6M": "past 6 months",
  YTD: "this year",
  "1Y": "past year",
  ALL: "since the start",
};

const explain = {
  label: "How the change is worked out",
  title: "Change, past month",
  rows: [
    { id: "value", label: "Value today", value: "€110.00" },
    { id: "start", label: "Value on 15 Jan 2026", value: "−€100.00" },
    { id: "paidIn", label: "Paid in", value: "€0.00" },
    { id: "withdrawn", label: "Withdrawn", value: "€0.00" },
  ],
  result: { label: "Change", value: "+€10.00" },
  note: "Return +10.0%: the change ÷ (value on 15 Jan 2026 + paid in).",
};

function Panel({ stale = false }: { stale?: boolean }) {
  const [range, setRange] = useState("1M");
  return (
    <ChartPanel
      chart={chart}
      range={range}
      onRange={setRange}
      stale={stale}
      label="Portfolio over the range"
      changeLabel="Change"
      returnLabel="Return"
      words={words[range]}
      explain={explain}
      rangeLegend="Range"
      ranges={ranges}
      rangeLabels={{ ALL: "All" }}
    />
  );
}

export const examples: Example[] = [
  {
    name: "Default",
    render: () => <Panel />,
  },
  {
    name: "Stale",
    render: () => <Panel stale />,
  },
  {
    name: "Without the workings",
    render: () => (
      <ChartPanel
        chart={chart}
        range="1M"
        onRange={() => {}}
        stale={false}
        label="Net worth"
        changeLabel="Change"
        returnLabel="Return"
        words="past month"
        rangeLegend="Range"
        ranges={ranges}
        rangeLabels={{ ALL: "All" }}
      />
    ),
  },
  {
    name: "Sparkline",
    render: () => (
      <ChartPanel
        chart={chart}
        range="1M"
        onRange={() => {}}
        stale={false}
        label="Net worth"
        sparkline
        changeLabel="Change"
        returnLabel="Return"
        words="past month"
        rangeLegend="Range"
        ranges={ranges}
        rangeLabels={{ ALL: "All" }}
      />
    ),
  },
];
