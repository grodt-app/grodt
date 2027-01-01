// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { Total } from "./Total";

afterEach(cleanup);

test("shows its label and value, announced as a status", () => {
  render(<Total label="Amount" value="€363.00" />);
  const status = screen.getByRole("status");
  expect(status.textContent).toBe("Amount€363.00");
});

test("without a value it is an empty status", () => {
  render(<Total label="Amount" />);
  const status = screen.getByRole("status");
  expect(status.textContent).toBe("");
});
