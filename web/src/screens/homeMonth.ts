import type { MonthLine } from "../api.gen";
import { t } from "../messages";
import { periodLabel } from "./planLines";

/** The periods whose month line counts what was bought so far. */
const COUNTED_PERIODS = new Set(["weekly", "everyTwoWeeks", "twiceAMonth"]);

/** A month line's target and how often, plus how many so far for a counted period. */
export function lineDetail(line: MonthLine): string {
  const base = `${line.target} · ${periodLabel(line.period)}`;
  if (line.soFar > 0 && COUNTED_PERIODS.has(line.period)) {
    return `${base} · ${t("home.soFar", { count: String(line.soFar) })}`;
  }
  return base;
}
