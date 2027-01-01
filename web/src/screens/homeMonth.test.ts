import { expect, test } from "vitest";
import type { MonthLine } from "../api.gen";
import { lineDetail } from "./homeMonth";

const line = (overrides: Partial<MonthLine> = {}): MonthLine => ({
  id: "l1",
  portfolioId: "p1",
  portfolio: "Retirement",
  icon: null,
  target: "€25.00",
  period: "monthly",
  done: false,
  soFar: 0,
  ...overrides,
});

test("a line's detail is its target and how often", () => {
  expect(lineDetail(line())).toBe("€25.00 · Monthly");
});

test("a weekly line adds how many so far", () => {
  expect(lineDetail(line({ period: "weekly", soFar: 2 }))).toBe(
    "€25.00 · Weekly · 2 so far",
  );
});

test("a monthly line ignores so far", () => {
  expect(lineDetail(line({ period: "monthly", soFar: 2 }))).toBe(
    "€25.00 · Monthly",
  );
});
