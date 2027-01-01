// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { Chart, type ChartPoint } from "./Chart";

afterEach(cleanup);

const points: ChartPoint[] = [
  {
    date: "2026-01-01",
    value: { amount: "100", text: "€100.00" },
  },
  {
    date: "2026-02-01",
    value: { amount: "110", text: "€110.00" },
  },
];

test("it draws nothing without points", () => {
  const { container } = render(<Chart points={[]} label="Net worth" />);
  expect(container.firstChild).toBeNull();
});

test("it draws a path for the points and names itself", () => {
  const { container } = render(<Chart points={points} label="Net worth" />);
  expect(screen.getByRole("slider", { name: "Net worth" })).toBeTruthy();
  expect(container.querySelector("path")).toBeTruthy();
});
