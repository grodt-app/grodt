// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { SumList } from "./SumList";

afterEach(cleanup);

const rows = [
  { id: "today", label: "Value today", value: "11 145,39 EUR" },
  { id: "start", label: "Value on 3 Jun 2026", value: "−7966,38 EUR" },
  { id: "paid", label: "Paid in", value: "−2800,00 EUR" },
];

test("its rows keep their order, each with its label and value", () => {
  render(
    <SumList rows={rows} result={{ label: "Change", value: "+379,01 EUR" }} />,
  );
  expect(
    screen
      .getAllByRole("term")
      .slice(0, rows.length)
      .map((term) => term.textContent),
  ).toEqual(["Value today", "Value on 3 Jun 2026", "Paid in"]);
  expect(
    screen
      .getAllByRole("definition")
      .slice(0, rows.length)
      .map((dd) => dd.textContent),
  ).toEqual(["11 145,39 EUR", "−7966,38 EUR", "−2800,00 EUR"]);
});

test("its result has its label and value, marked as the result", () => {
  const { container } = render(
    <SumList rows={rows} result={{ label: "Change", value: "+379,01 EUR" }} />,
  );
  expect(screen.getByText("Change")).toBeTruthy();
  expect(screen.getByText("+379,01 EUR")).toBeTruthy();
  const result = container.querySelector('[data-part="result"]');
  expect(result?.textContent).toBe("Change+379,01 EUR");
});

test("it shows its note when given", () => {
  render(
    <SumList
      rows={rows}
      result={{ label: "Change", value: "+379,01 EUR" }}
      note="Return +3,52%."
    />,
  );
  expect(screen.getByText("Return +3,52%.")).toBeTruthy();
});

test("it shows no note when there is none", () => {
  const { container } = render(
    <SumList rows={rows} result={{ label: "Change", value: "+379,01 EUR" }} />,
  );
  expect(container.querySelector("p")).toBeNull();
});
