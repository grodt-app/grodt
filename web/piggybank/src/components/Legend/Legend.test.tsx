// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { Legend, type LegendItem } from "./Legend";

afterEach(cleanup);

const items: LegendItem[] = [
  {
    key: "stocks",
    label: "Stocks",
    color: "series-1",
    value: "€1,200.00",
    detail: "60%",
  },
  { key: "cash", label: "Cash", color: "series-cash", value: "€800.00" },
];

test("it shows a row per item, with its label and value", () => {
  render(<Legend items={items} />);
  expect(screen.getAllByRole("listitem").length).toBe(items.length);
  expect(screen.getByText("Stocks")).toBeTruthy();
  expect(screen.getByText("€1,200.00")).toBeTruthy();
  expect(screen.getByText("60%")).toBeTruthy();
  expect(screen.getByText("Cash")).toBeTruthy();
  expect(screen.getByText("€800.00")).toBeTruthy();
});

test("a row with to is a link to it", () => {
  render(
    <Legend
      items={[
        {
          key: "stocks",
          label: "Stocks",
          color: "series-1",
          value: "€1,200.00",
          to: "/holdings/stocks",
        },
      ]}
    />,
  );
  const link = screen.getByRole("link", { name: /Stocks/ });
  expect(link.getAttribute("href")).toBe("/holdings/stocks");
});

test("a second value line shows the muted amount under the share", () => {
  render(
    <Legend
      items={[
        {
          key: "fund",
          label: "Mixed Fund",
          color: "series-1",
          value: "60.00%",
          second: "€600.00",
        },
      ]}
    />,
  );
  const value = screen.getByText("60.00%").parentElement;
  expect(value?.textContent).toBe("60.00%€600.00");
});
