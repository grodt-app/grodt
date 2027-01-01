import type { Example } from "#internal/examples";
import { type GrowthBar, GrowthBars } from "./GrowthBars";

const investedText = (amount: string) => `${amount} invested`;
const growthText = (amount: string) => `${amount} growth`;

function euro(value: number): string {
  const amount = Math.abs(value).toLocaleString("en-US", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  });
  return `${value < 0 ? "−" : ""}€${amount}`;
}

function bar(label: string, invested: number, growth: number): GrowthBar {
  return {
    label,
    invested: { amount: String(invested), text: euro(invested) },
    growth: { amount: String(growth), text: euro(growth) },
  };
}

const fourYears: GrowthBar[] = [
  bar("2022", 12000, 1800),
  bar("2023", 15000, 2400),
  bar("2024", 18400, 3100),
  bar("2025", 22000, 4200),
];

const withNegative: GrowthBar[] = [
  bar("2022", 12000, 1800),
  bar("2023", 15000, -1200),
  bar("2024", 18400, 3100),
  bar("2025", 22000, 4200),
];

const withWithdrawal: GrowthBar[] = [
  bar("2022", 12000, 1800),
  bar("2023", -3000, 2400),
  bar("2024", 18400, 3100),
  bar("2025", 22000, 4200),
];

const tenYears: GrowthBar[] = Array.from({ length: 10 }, (_, index) => {
  const year = 2016 + index;
  const invested = 4000 + index * 2000;
  const growth = index === 3 ? -1500 : 500 + index * 350;
  return bar(String(year), invested, growth);
});

export const examples: Example[] = [
  {
    name: "Four years",
    render: () => (
      <GrowthBars
        bars={fourYears}
        label="Invested and growth per year"
        investedText={investedText}
        growthText={growthText}
      />
    ),
  },
  {
    name: "With a negative year",
    render: () => (
      <GrowthBars
        bars={withNegative}
        label="Invested and growth per year"
        investedText={investedText}
        growthText={growthText}
      />
    ),
  },
  {
    name: "With a withdrawal",
    render: () => (
      <GrowthBars
        bars={withWithdrawal}
        label="Invested and growth per year"
        investedText={investedText}
        growthText={growthText}
      />
    ),
  },
  {
    name: "Ten years",
    render: () => (
      <GrowthBars
        bars={tenYears}
        label="Invested and growth per year"
        investedText={investedText}
        growthText={growthText}
      />
    ),
  },
];
