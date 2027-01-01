import type { Example } from "#internal/examples";
import { Chart, type ChartPoint } from "./Chart";

function point(date: string, amount: string, text: string): ChartPoint {
  return {
    date,
    value: { amount, text },
  };
}

const rising = [
  point("2026-01-01", "100", "€100.00"),
  point("2026-01-15", "104", "€104.00"),
  point("2026-02-01", "102", "€102.00"),
  point("2026-02-15", "110", "€110.00"),
];

const falling = [
  point("2026-01-01", "110", "€110.00"),
  point("2026-01-15", "108", "€108.00"),
  point("2026-02-01", "105", "€105.00"),
  point("2026-02-15", "100", "€100.00"),
];

export const examples: Example[] = [
  {
    name: "Rising",
    render: () => <Chart points={rising} label="Net worth" />,
  },
  {
    name: "Falling",
    render: () => <Chart points={falling} label="Net worth" />,
  },
  {
    name: "Sparkline",
    render: () => <Chart points={rising} label="Net worth" sparkline />,
  },
];
