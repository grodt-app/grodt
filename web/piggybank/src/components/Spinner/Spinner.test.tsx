// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { Spinner } from "./Spinner";

afterEach(cleanup);

test("is a status with its label", () => {
  render(<Spinner label="Loading" />);
  const status = screen.getByRole("status");
  expect(status.getAttribute("aria-label")).toBe("Loading");
});

test("icon-small sets its size variable", () => {
  const { container } = render(<Spinner label="Loading" size="icon-small" />);
  const svg = container.querySelector("svg") as SVGElement;
  expect(svg.style.width).toBe("var(--pb-size-icon-small)");
});

test("draws the ring as one arc", () => {
  const { container } = render(<Spinner label="Loading" />);
  expect(container.querySelector("path")?.getAttribute("d")).toBe(
    "M12 3a9 9 0 1 0 9 9",
  );
});
