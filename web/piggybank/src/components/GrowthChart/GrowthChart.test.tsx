// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import {
  GrowthChart,
  type GrowthChartProps,
  type GrowthPoint,
} from "./GrowthChart";

afterEach(cleanup);

const points: GrowthPoint[] = [
  {
    date: "2025-01-01",
    value: { amount: "1200", text: "€1,200.00" },
    invested: { amount: "1000", text: "€1,000.00" },
    growth: { amount: "200", text: "€200.00" },
  },
  {
    date: "2025-02-01",
    value: { amount: "1320", text: "€1,320.00" },
    invested: { amount: "1100", text: "€1,100.00" },
    growth: { amount: "220", text: "€220.00" },
  },
];

const investedText = (amount: string) => `${amount} invested`;
const growthText = (amount: string) => `${amount} growth`;

function renderChart(props: Partial<GrowthChartProps> = {}) {
  return render(
    <GrowthChart
      points={points}
      label="Net worth over time"
      investedText={investedText}
      growthText={growthText}
      {...props}
    />,
  );
}

test("it draws nothing without points", () => {
  const { container } = render(
    <GrowthChart
      points={[]}
      label="Net worth"
      investedText={investedText}
      growthText={growthText}
    />,
  );
  expect(container.firstChild).toBeNull();
});

test("it is a slider named by its label", () => {
  renderChart();
  expect(
    screen.getByRole("slider", { name: "Net worth over time" }),
  ).toBeTruthy();
});

test("End shows the last point's date, value and amounts in the tip", () => {
  renderChart();
  fireEvent.keyDown(
    screen.getByRole("slider", { name: "Net worth over time" }),
    { key: "End" },
  );
  expect(screen.getByText("2025-02-01")).toBeTruthy();
  expect(screen.getByText("€1,320.00")).toBeTruthy();
  expect(screen.getByText("€1,100.00 invested")).toBeTruthy();
  expect(screen.getByText("€220.00 growth")).toBeTruthy();
});

test("the tip lists growth before invested while scrubbing", () => {
  renderChart();
  fireEvent.keyDown(
    screen.getByRole("slider", { name: "Net worth over time" }),
    { key: "End" },
  );
  const tip = screen.getByText("€220.00 growth").parentElement?.parentElement;
  const text = tip?.textContent ?? "";
  const growthAt = text.indexOf("€220.00 growth");
  const investedAt = text.indexOf("€1,100.00 invested");
  expect(growthAt).toBeGreaterThanOrEqual(0);
  expect(investedAt).toBeGreaterThan(growthAt);
});

test("without negatives the paths are unchanged", () => {
  const { container } = renderChart();
  const paths = [...container.querySelectorAll("svg path")];
  expect(paths).toHaveLength(2);
  expect(paths[0].getAttribute("d")).toBe(
    "M0,29.854096520763196L100,22.839506172839513L100,100L0,100Z",
  );
  expect(paths[1].getAttribute("d")).toBe(
    "M0,15.824915824915834L100,7.407407407407416",
  );
});

function pathY(d: string): number[] {
  return [...d.matchAll(/[ML](-?[\d.]+),(-?[\d.]+)/g)].map((match) =>
    Number(match[2]),
  );
}

test("an invested point below zero stays inside the box and closes at the zero line", () => {
  const drawdown: GrowthPoint[] = [
    {
      date: "2025-01-01",
      value: { amount: "15000", text: "€15,000.00" },
      invested: { amount: "10000", text: "€10,000.00" },
      growth: { amount: "5000", text: "€5,000.00" },
    },
    {
      date: "2025-02-01",
      value: { amount: "5000", text: "€5,000.00" },
      invested: { amount: "-5000", text: "−€5,000.00" },
      growth: { amount: "10000", text: "€10,000.00" },
    },
  ];
  const { container } = renderChart({ points: drawdown });
  const paths = [...container.querySelectorAll("svg path")];
  expect(paths).toHaveLength(2);
  const investedPath = paths[0].getAttribute("d") ?? "";
  const valuePath = paths[1].getAttribute("d") ?? "";
  for (const y of [...pathY(investedPath), ...pathY(valuePath)]) {
    expect(y).toBeGreaterThanOrEqual(0);
    expect(y).toBeLessThanOrEqual(100);
  }
  const top = 15000 * 1.08;
  const low = -5000;
  const zeroY = ((top - 0) / (top - low)) * 100;
  const investedY = pathY(investedPath);
  const closing = investedY.slice(-2);
  expect(closing).toEqual([zeroY, zeroY]);
  expect(closing[0]).toBeLessThan(100);
});

test("a point below its invested draws a band whose upper edge equals the invested line there", () => {
  const loss: GrowthPoint[] = [
    points[0],
    {
      date: "2025-02-01",
      value: { amount: "900", text: "€900.00" },
      invested: { amount: "1100", text: "€1,100.00" },
      growth: { amount: "-200", text: "−€200.00" },
    },
  ];
  const { container } = renderChart({ points: loss });
  const band = container.querySelector("[style*='clip-path']");
  expect(band).toBeTruthy();
  const style = band?.getAttribute("style") ?? "";
  const coords = [...style.matchAll(/(-?[\d.]+)%\s+(-?[\d.]+)%/g)].map(
    (match) => ({ x: Number(match[1]), y: Number(match[2]) }),
  );
  const atEnd = coords.filter((coord) => coord.x === 100);
  expect(atEnd).toHaveLength(2);
  expect(atEnd[0].y).toBe(atEnd[1].y);
});
