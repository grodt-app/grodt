// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { Figure } from "./Figure";

afterEach(cleanup);

const labels = { up: "Gain", down: "Loss", flat: "No change" };

test("up shows an arrow and the text without its plus", () => {
  render(
    <Figure
      figure={{ text: "+€1.23", direction: "up" }}
      directionLabels={labels}
    />,
  );
  const figure = screen.getByText("€1.23");
  expect(figure.getAttribute("data-direction")).toBe("up");
  const arrow = figure.querySelector('[data-part="arrow"]');
  expect(arrow?.textContent).toBe("▲");
  expect(arrow?.getAttribute("aria-hidden")).toBe("true");
  expect(screen.getByText("Gain")).toBeTruthy();
});

test("its text still carries the sign for a screen reader", () => {
  render(<Figure figure={{ text: "+€1.23", direction: "up" }} />);
  const figure = screen.getByText("€1.23");
  expect(figure.textContent).toContain("+€1.23");
  expect(
    figure.querySelector('[data-part="arrow"]')?.getAttribute("aria-hidden"),
  ).toBe("true");
});

test("down shows an arrow and the text without its minus", () => {
  render(
    <Figure
      figure={{ text: "-€2.34", direction: "down" }}
      directionLabels={labels}
    />,
  );
  const figure = screen.getByText("€2.34");
  const arrow = figure.querySelector('[data-part="arrow"]');
  expect(arrow?.textContent).toBe("▼");
  expect(arrow?.getAttribute("aria-hidden")).toBe("true");
  expect(screen.getByText("Loss")).toBeTruthy();
});

test("flat has no arrow and its text unchanged", () => {
  render(
    <Figure
      figure={{ text: "€0.00", direction: "flat" }}
      directionLabels={labels}
    />,
  );
  const figure = screen.getByText("€0.00");
  expect(figure.querySelector('[data-part="arrow"]')).toBeNull();
  expect(screen.getByText("No change")).toBeTruthy();
});
