// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { Hero } from "./Hero";

afterEach(cleanup);

test("it names its region and shows its value, its chart and its lines", () => {
  render(
    <Hero
      label="Net worth"
      value="€12,345.67"
      lines={["Paid in €10,000.00", "Withdrawn €1,200.00"]}
    >
      <p>A chart</p>
    </Hero>,
  );
  expect(screen.getByRole("region", { name: "Net worth" })).toBeTruthy();
  expect(screen.getByText("€12,345.67")).toBeTruthy();
  expect(screen.getByText("A chart")).toBeTruthy();
  expect(screen.getByText("Paid in €10,000.00")).toBeTruthy();
  expect(screen.getByText("Withdrawn €1,200.00")).toBeTruthy();
});
