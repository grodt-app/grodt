// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { type GrowthBar, GrowthBars, type GrowthBarsProps } from "./GrowthBars";

afterEach(cleanup);

const bars: GrowthBar[] = [
  {
    label: "2023",
    invested: { amount: "1000", text: "€1,000.00" },
    growth: { amount: "200", text: "€200.00" },
  },
  {
    label: "2024",
    invested: { amount: "1500", text: "€1,500.00" },
    growth: { amount: "-300", text: "−€300.00" },
  },
  {
    label: "2025",
    invested: { amount: "2000", text: "€2,000.00" },
    growth: { amount: "500", text: "€500.00" },
  },
];

const investedText = (amount: string) => `${amount} invested`;
const growthText = (amount: string) => `${amount} growth`;

function renderBars(props: Partial<GrowthBarsProps> = {}) {
  return render(
    <GrowthBars
      bars={bars}
      label="Invested and growth per year"
      investedText={investedText}
      growthText={growthText}
      {...props}
    />,
  );
}

test("it draws nothing without bars", () => {
  const { container } = render(
    <GrowthBars
      bars={[]}
      label="Growth"
      investedText={investedText}
      growthText={growthText}
    />,
  );
  expect(container.firstChild).toBeNull();
});

test("it draws two rects per bar", () => {
  const { container } = renderBars();
  expect(container.querySelectorAll("rect")).toHaveLength(bars.length * 2);
});

test("a negative growth bar starts at the axis and goes down", () => {
  const { container } = renderBars();
  const axis = [...container.querySelectorAll("line")].find(
    (line) =>
      line.getAttribute("y1") === line.getAttribute("y2") &&
      line.getAttribute("x1") !== line.getAttribute("x2"),
  );
  expect(axis).toBeTruthy();
  const rects = [...container.querySelectorAll("rect")];
  const growth = rects[1 * 2 + 1];
  expect(growth.getAttribute("y")).toBe(axis?.getAttribute("y1"));
  expect(Number(growth.getAttribute("height"))).toBeGreaterThan(0);
});

test("a negative invested bar stays inside the chart below the axis", () => {
  const withdrawal: GrowthBar[] = [
    bars[0],
    {
      label: "2024",
      invested: { amount: "-3000", text: "−€3,000.00" },
      growth: { amount: "1800", text: "€1,800.00" },
    },
    bars[2],
  ];
  const { container } = renderBars({ bars: withdrawal });
  const axis = [...container.querySelectorAll("line")].find(
    (line) =>
      line.getAttribute("y1") === line.getAttribute("y2") &&
      line.getAttribute("x1") !== line.getAttribute("x2"),
  );
  expect(axis).toBeTruthy();
  const rects = [...container.querySelectorAll("rect")];
  const invested = rects[1 * 2];
  const y = Number(invested.getAttribute("y"));
  const height = Number(invested.getAttribute("height"));
  expect(y).toBeGreaterThanOrEqual(0);
  expect(y + height).toBeLessThanOrEqual(224);
  expect(Number(axis?.getAttribute("y1"))).toBe(y);
});

function manyBars(count: number): GrowthBar[] {
  return Array.from({ length: count }, (_, index) => ({
    label: String(2016 + index),
    invested: {
      amount: String((index + 1) * 1000),
      text: `€${(index + 1) * 1000}.00`,
    },
    growth: { amount: "100", text: "€100.00" },
  }));
}

test("a dense chart marks its labels and hides every second one on a phone", () => {
  const { container, unmount } = renderBars({ bars: manyBars(10) });
  const root = container.firstElementChild as HTMLElement;
  expect(root.dataset.dense).toBe("true");
  const labels = [...container.querySelectorAll("text")];
  expect(labels).toHaveLength(10);
  const labelClass = (i: number) => labels[i].getAttribute("class");
  const hiding = labelClass(1);
  expect(hiding).toBeTruthy();
  expect(labelClass(0)).not.toBe(hiding);
  for (let i = 0; i < labels.length; i++) {
    expect(labelClass(i)).toBe(i % 2 === 1 ? hiding : labelClass(0));
  }
  unmount();
  const four = renderBars({ bars: manyBars(4) });
  expect((four.container.firstElementChild as HTMLElement).dataset.dense).toBe(
    "false",
  );
});

test("an active bar stays clamped when fewer bars arrive", () => {
  const { rerender, container } = renderBars();
  const slider = screen.getByRole("slider", {
    name: "Invested and growth per year",
  });
  fireEvent.focus(slider);
  rerender(
    <GrowthBars
      bars={bars.slice(0, 2)}
      label="Invested and growth per year"
      investedText={investedText}
      growthText={growthText}
    />,
  );
  const tip =
    screen.getByText("€1,500.00 invested").parentElement?.parentElement;
  expect(tip?.textContent).toContain("2024");
  expect(tip?.textContent).toContain("−€300.00 growth");
  expect(container.querySelectorAll('[data-dimmed="true"]')).toHaveLength(1);
  expect(
    screen
      .getByRole("slider", { name: "Invested and growth per year" })
      .getAttribute("aria-valuetext"),
  ).toBe("2024: €1,500.00 invested · −€300.00 growth");
});

test("the tip lists growth before invested", () => {
  renderBars();
  fireEvent.focus(
    screen.getByRole("slider", { name: "Invested and growth per year" }),
  );
  const tip = screen.getByText("€500.00 growth").parentElement?.parentElement;
  const text = tip?.textContent ?? "";
  const growthAt = text.indexOf("€500.00 growth");
  const investedAt = text.indexOf("€2,000.00 invested");
  expect(growthAt).toBeGreaterThanOrEqual(0);
  expect(investedAt).toBeGreaterThan(growthAt);
});

test("ArrowLeft from the last selects the one before and the others fade", () => {
  const { container } = renderBars();
  const slider = screen.getByRole("slider", {
    name: "Invested and growth per year",
  });
  fireEvent.focus(slider);
  const lastTip =
    screen.getByText("€2,000.00 invested").parentElement?.parentElement;
  expect(lastTip?.textContent).toContain("2025");
  fireEvent.keyDown(slider, { key: "ArrowLeft" });
  const tip =
    screen.getByText("€1,500.00 invested").parentElement?.parentElement;
  expect(tip?.textContent).toContain("2024");
  expect(tip?.textContent).toContain("−€300.00 growth");
  expect(container.querySelectorAll('[data-dimmed="true"]')).toHaveLength(2);
  expect(container.querySelectorAll("g:not([data-dimmed])")).toHaveLength(1);
});
