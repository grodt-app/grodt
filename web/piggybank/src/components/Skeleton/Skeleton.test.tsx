// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { Skeleton } from "./Skeleton";

afterEach(cleanup);

test("is a status named by its label", () => {
  render(<Skeleton label="Loading holdings" />);
  expect(
    screen
      .getByRole("status", { name: "Loading holdings" })
      .getAttribute("aria-label"),
  ).toBe("Loading holdings");
});

test("draws two bars by default", () => {
  const { container } = render(<Skeleton label="Loading holdings" />);
  expect(container.querySelectorAll("[data-bar]").length).toBe(2);
});

test("lines sets the number of bars", () => {
  const { container } = render(<Skeleton label="Loading holdings" lines={3} />);
  expect(container.querySelectorAll("[data-bar]").length).toBe(3);
});
