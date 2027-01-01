import type { Example } from "#internal/examples";
import { GrowthChart, type GrowthPoint } from "./GrowthChart";

const investedText = (amount: string) => `${amount} invested`;
const growthText = (amount: string) => `${amount} growth`;

function euro(value: number): string {
  const amount = Math.abs(value).toLocaleString("en-US", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  });
  return `${value < 0 ? "−" : ""}€${amount}`;
}

function point(index: number, invested: number, value: number): GrowthPoint {
  const growth = value - invested;
  return {
    date: `${2022 + Math.floor(index / 12)}-${String((index % 12) + 1).padStart(2, "0")}-01`,
    value: { amount: String(value), text: euro(value) },
    invested: { amount: String(invested), text: euro(invested) },
    growth: { amount: String(growth), text: euro(growth) },
  };
}

const rising = Array.from({ length: 48 }, (_, index) => {
  const invested = 1000 + index * 250;
  const growth = 50 + index * index * 2;
  return point(index, invested, invested + growth);
});

const withLoss = rising.map((item, index) => {
  if (index === 22) {
    return point(
      index,
      Number(item.invested.amount),
      Number(item.invested.amount) - 400,
    );
  }
  if (index === 23) {
    return point(
      index,
      Number(item.invested.amount),
      Number(item.invested.amount) - 150,
    );
  }
  return item;
});

const withWithdrawal = [
  point(0, 10000, 10500),
  point(1, 10000, 12000),
  point(2, 8000, 12500),
  point(3, 4000, 13000),
  point(4, 0, 13500),
  point(5, -3000, 14000),
  point(6, -5000, 14500),
];

const single = [rising[0]];

export const examples: Example[] = [
  {
    name: "Rising",
    render: () => (
      <GrowthChart
        points={rising}
        label="Net worth over time"
        investedText={investedText}
        growthText={growthText}
      />
    ),
  },
  {
    name: "With a loss",
    render: () => (
      <GrowthChart
        points={withLoss}
        label="Net worth over time"
        investedText={investedText}
        growthText={growthText}
      />
    ),
  },
  {
    name: "With a withdrawal",
    render: () => (
      <GrowthChart
        points={withWithdrawal}
        label="Net worth over time"
        investedText={investedText}
        growthText={growthText}
      />
    ),
  },
  {
    name: "Single point",
    render: () => (
      <GrowthChart
        points={single}
        label="Net worth over time"
        investedText={investedText}
        growthText={growthText}
      />
    ),
  },
];
