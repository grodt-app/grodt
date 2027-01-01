import { ApiError } from "../api";
import type { Shortfall, SplitFraction, SplitRow } from "../api.gen";
import { t } from "../messages";
import { formatDate, formatQuantity } from "../money";

/** A split's name: its ratio and its date, such as "10:1 split on 10 Jun 2024". */
export function splitName(split: Pick<SplitRow, "ratio" | "date">): string {
  return t("split.name", { ratio: split.ratio, date: split.date });
}

/** One row of the top "Check split" section: a split that waits for the user, or the fraction offer. */
export type TopRow = {
  id: string;
  splitId: string;
  title: string;
  detail: string;
  fraction: boolean;
};

/** A waiting split's title, from its check. */
function checkTitle(split: SplitRow): string {
  switch (split.check) {
    case "asking":
      return t("split.top.asking");
    case "adjusted":
      return t("split.top.adjusted");
    case "added":
      return split.newUnits < split.oldUnits
        ? t("split.top.added.sale")
        : t("split.top.added.buy");
    case "conflict":
      return t("split.top.conflict");
    default:
      return "";
  }
}

/** The top section's rows: each split with a check, newest first, then the fraction offer. */
export function topRows(
  splits: SplitRow[],
  fraction: SplitFraction | null,
): TopRow[] {
  const rows: TopRow[] = splits
    .filter((split) => split.check !== null)
    .slice()
    .sort((a, b) => (a.day < b.day ? 1 : a.day > b.day ? -1 : 0))
    .map((split) => ({
      id: split.id,
      splitId: split.id,
      title: checkTitle(split),
      detail: splitName(split),
      fraction: false,
    }));
  if (fraction) {
    const split = splits.find((s) => s.id === fraction.splitId);
    rows.push({
      id: `fraction ${fraction.splitId}`,
      splitId: fraction.splitId,
      title: t("split.top.fraction", { quantity: fraction.text }),
      detail: split ? splitName(split) : fraction.date,
      fraction: true,
    });
  }
  return rows;
}

/** A split's second line in the Splits section: its date, then its effect or unchanged text when it does not wait. */
export function splitDetail(split: SplitRow): string {
  if (split.check !== null) return split.date;
  const extra =
    split.effect !== null
      ? t("split.effect", { effect: split.effect })
      : split.status === "unchanged"
        ? t("split.unchanged")
        : undefined;
  return extra === undefined ? split.date : `${split.date} · ${extra}`;
}

/** The server's text for a refused date, when the error names one. */
export function dateRefusal(error: Error): string | undefined {
  if (!(error instanceof ApiError)) return undefined;
  return error.fields?.date;
}

/** The line for a split edit or keep refused with insufficient_quantity, naming the account when known. */
export function insufficientLine(
  short: Shortfall,
  account: string | undefined,
  symbol: string,
  locale: string | undefined,
): string {
  const params = {
    date: formatDate(short.date, locale),
    quantity: formatQuantity(short.quantity ?? "", locale),
    symbol,
  };
  return account !== undefined
    ? t("split.insufficient", { ...params, account })
    : t("split.insufficient.you", params);
}
