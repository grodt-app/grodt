import type { PlanLine, Portfolio } from "../api.gen";
import { type MessageKey, t } from "../messages";
import { formatMoney } from "../money";

/** The periods a plan line repeats on, in the API's order. */
export const PLAN_PERIODS = [
  "weekly",
  "everyTwoWeeks",
  "twiceAMonth",
  "monthly",
  "every2Months",
  "every3Months",
  "every6Months",
  "yearly",
] as const;

/** How often a plan line repeats, in words. */
export function periodLabel(period: string): string {
  return t(`plan.period.${period}` as MessageKey);
}

/** A line's portfolio name, or "No portfolio" when it has none or names one that is gone. */
export function lineTitle(line: PlanLine, portfolios: Portfolio[]): string {
  return (
    portfolios.find((portfolio) => portfolio.id === line.portfolioId)?.name ??
    t("field.portfolio.none")
  );
}

/** A line's target and how often, such as "€25.00 · Weekly". */
export function lineDetail(line: PlanLine, locale: string): string {
  return `${formatMoney(line.amount, locale)} · ${periodLabel(line.period)}`;
}
