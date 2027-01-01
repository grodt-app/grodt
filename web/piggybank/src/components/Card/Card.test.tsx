// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { Card } from "./Card";

afterEach(cleanup);

test("it holds its children in a card", () => {
  render(<Card>Cash and investments</Card>);
  expect(screen.getByText("Cash and investments").dataset.padded).toBe("false");
});

test("padded marks the card so every side is padded", () => {
  render(<Card padded>Cash and investments</Card>);
  expect(screen.getByText("Cash and investments").dataset.padded).toBe("true");
});
