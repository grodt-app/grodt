import type { Account, Brokerage, Portfolio } from "./api.gen";
import { t } from "./messages";

/** The account choices a form offers: each account named with its brokerage, "" when it has none. */
export function accountOptions(
  accounts: Account[],
  brokerages: Brokerage[],
): [string, string][] {
  return accounts.map((a): [string, string] => [
    a.id,
    `${a.name} · ${brokerages.find((b) => b.id === a.brokerageId)?.name ?? ""}`,
  ]);
}

/** The portfolio choices a form offers, first of all no portfolio. */
export function portfolioOptions(portfolios: Portfolio[]): [string, string][] {
  return [
    ["", t("field.portfolio.none")],
    ...portfolios.map((p): [string, string] => [p.id, p.name]),
  ];
}
