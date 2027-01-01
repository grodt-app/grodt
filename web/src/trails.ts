import type { Crumb } from "@grodt/piggybank";
import { t } from "./messages";

/** The trail of a screen under Wealth: Wealth. */
export function underWealth(): Crumb[] {
  return [{ label: t("nav.wealth"), to: "/wealth" }];
}

/** The trail of a screen under Holdings: Holdings alone. */
export function underHoldings(): Crumb[] {
  return [{ label: t("nav.holdings"), to: "/holdings" }];
}

/** The trail of a screen under Brokerage: Wealth and the brokerage, or Wealth without one. */
export function underBrokerage(b?: { id: string; name: string }): Crumb[] {
  if (!b) return underWealth();
  return [
    ...underWealth(),
    { label: b.name, to: `/brokerages/${encodeURIComponent(b.id)}` },
  ];
}

/** The trail of a screen under Account: Wealth, its brokerage when known, then the account; Wealth without an account. */
export function underAccount(
  a?: { id: string; name: string; brokerageId: string },
  brokerages?: { id: string; name: string }[],
): Crumb[] {
  if (!a) return underWealth();
  const brokerage = brokerages?.find((b) => b.id === a.brokerageId);
  return [
    ...underBrokerage(brokerage),
    { label: a.name, to: `/accounts/${encodeURIComponent(a.id)}` },
  ];
}

/** The trail of a screen under Portfolio: Wealth and the portfolio, or Wealth without one. */
export function underPortfolio(p?: { id: string; name: string }): Crumb[] {
  if (!p) return underWealth();
  return [
    ...underWealth(),
    { label: p.name, to: `/portfolios/${encodeURIComponent(p.id)}` },
  ];
}

/** The trail of a screen under the scope chosen by accountId, portfolioId or brokerageId; Holdings with none, Wealth while it loads or is missing. */
export function underScope(
  scope: URLSearchParams,
  lists: {
    accounts?: { id: string; name: string; brokerageId: string }[];
    brokerages?: { id: string; name: string }[];
    portfolios?: { id: string; name: string }[];
  },
): Crumb[] {
  const accountId = scope.get("accountId");
  if (accountId !== null) {
    return underAccount(
      lists.accounts?.find((a) => a.id === accountId),
      lists.brokerages,
    );
  }
  const portfolioId = scope.get("portfolioId");
  if (portfolioId !== null) {
    return underPortfolio(lists.portfolios?.find((p) => p.id === portfolioId));
  }
  const brokerageId = scope.get("brokerageId");
  if (brokerageId !== null) {
    return underBrokerage(lists.brokerages?.find((b) => b.id === brokerageId));
  }
  return underHoldings();
}

/** The trail of a screen under Settings: Settings alone. */
export function underSettings(): Crumb[] {
  return [{ label: t("nav.settings"), to: "/settings" }];
}

/** The trail of a screen under Backups: Settings, then Backups. */
export function underBackups(): Crumb[] {
  return [
    ...underSettings(),
    { label: t("backups.title"), to: "/settings/backups" },
  ];
}

/** The trail of a screen under Automatic backups: Settings, Backups, then Automatic backups. */
export function underAutomaticBackups(): Crumb[] {
  return [
    ...underBackups(),
    {
      label: t("backups.automatic.title"),
      to: "/settings/backups/automatic",
    },
  ];
}

/** The trail of a screen under Plugins: Settings, then Plugins. */
export function underPlugins(): Crumb[] {
  return [
    ...underSettings(),
    { label: t("plugins.title"), to: "/settings/plugins" },
  ];
}
