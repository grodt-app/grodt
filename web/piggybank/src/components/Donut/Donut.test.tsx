// @vitest-environment happy-dom
import { cleanup, render } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { Donut, type DonutSlice } from "./Donut";

afterEach(cleanup);

const slices: DonutSlice[] = [
  { key: "stocks", ratio: "0.6", color: "series-1" },
  { key: "cash", ratio: "0.4", color: "series-cash" },
];

test("it draws one circle per slice in its series colour", () => {
  const { container } = render(<Donut slices={slices} />);
  const circles = container.querySelectorAll("circle");
  expect(circles.length).toBe(slices.length);
  expect(circles[0].getAttribute("stroke")).toBe("var(--pb-color-series-1)");
  expect(circles[1].getAttribute("stroke")).toBe("var(--pb-color-series-cash)");
});
