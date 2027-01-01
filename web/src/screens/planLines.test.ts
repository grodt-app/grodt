import { expect, test } from "vitest";
import type { PlanLine, Portfolio } from "../api.gen";
import { type MessageKey, t } from "../messages";
import { lineDetail, lineTitle, PLAN_PERIODS, periodLabel } from "./planLines";

test("every plan period's label is its message, with no key leaked", () => {
  for (const period of PLAN_PERIODS) {
    const label = periodLabel(period);
    expect(label).toBe(t(`plan.period.${period}` as MessageKey));
    expect(label).not.toContain("plan.period");
  }
});

const portfolio: Portfolio = {
  id: "p1",
  name: "Retirement",
  icon: null,
  currency: "EUR",
  longTerm: true,
  transactionCount: 0,
  innerTransfers: [],
  createdAt: "",
  updatedAt: "",
};

const line = (portfolioId: string | null): PlanLine => ({
  id: "l1",
  portfolioId,
  amount: { amount: "25", currency: "EUR" },
  period: "weekly",
  createdAt: "",
  updatedAt: "",
});

test("a line's title is its portfolio's name, or No portfolio when it has none or an unknown one", () => {
  expect(lineTitle(line(portfolio.id), [portfolio])).toBe("Retirement");
  expect(lineTitle(line(null), [portfolio])).toBe(t("field.portfolio.none"));
  expect(lineTitle(line("gone"), [portfolio])).toBe(t("field.portfolio.none"));
});

test("a line's detail is its target and how often", () => {
  expect(lineDetail(line(null), "en-GB")).toBe("€25.00 · Weekly");
});
