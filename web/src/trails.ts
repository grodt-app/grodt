import type { Crumb } from "@grodt/piggybank";
import { t } from "./messages";

/** Wealth, the first screen of every trail of a brokerage, account or portfolio. */
export function wealthTrail(): Crumb[] {
  return [{ label: t("nav.wealth"), to: "/wealth" }];
}

/** Holdings alone. */
export function holdingsTrail(): Crumb[] {
  return [{ label: t("nav.holdings"), to: "/holdings" }];
}

/** Wealth and the brokerage, or Wealth without one. */
export function brokerageTrail(b?: { id: string; name: string }): Crumb[] {
  if (!b) return wealthTrail();
  return [
    ...wealthTrail(),
    { label: b.name, to: `/brokerages/${encodeURIComponent(b.id)}` },
  ];
}

/** Wealth, its brokerage when known, then the account; Wealth without an account. */
export function accountTrail(
  a?: { id: string; name: string; brokerageId: string },
  brokerages?: { id: string; name: string }[],
): Crumb[] {
  if (!a) return wealthTrail();
  const brokerage = brokerages?.find((b) => b.id === a.brokerageId);
  return [
    ...brokerageTrail(brokerage),
    { label: a.name, to: `/accounts/${encodeURIComponent(a.id)}` },
  ];
}

/** Wealth and the portfolio, or Wealth without one. */
export function portfolioTrail(p?: { id: string; name: string }): Crumb[] {
  if (!p) return wealthTrail();
  return [
    ...wealthTrail(),
    { label: p.name, to: `/portfolios/${encodeURIComponent(p.id)}` },
  ];
}

/** The trail of a scope chosen by accountId, portfolioId or brokerageId; Holdings with none, Wealth while it loads or is missing. */
export function scopeTrail(
  scope: URLSearchParams,
  lists: {
    accounts?: { id: string; name: string; brokerageId: string }[];
    brokerages?: { id: string; name: string }[];
    portfolios?: { id: string; name: string }[];
  },
): Crumb[] {
  const accountId = scope.get("accountId");
  if (accountId !== null) {
    return accountTrail(
      lists.accounts?.find((a) => a.id === accountId),
      lists.brokerages,
    );
  }
  const portfolioId = scope.get("portfolioId");
  if (portfolioId !== null) {
    return portfolioTrail(lists.portfolios?.find((p) => p.id === portfolioId));
  }
  const brokerageId = scope.get("brokerageId");
  if (brokerageId !== null) {
    return brokerageTrail(lists.brokerages?.find((b) => b.id === brokerageId));
  }
  return holdingsTrail();
}

/** Settings alone. */
export function settingsTrail(): Crumb[] {
  return [{ label: t("nav.settings"), to: "/settings" }];
}

/** Settings, then Backups. */
export function backupsTrail(): Crumb[] {
  return [
    ...settingsTrail(),
    { label: t("backups.title"), to: "/settings/backups" },
  ];
}

/** Settings, Backups, then Automatic backups. */
export function automaticBackupsTrail(): Crumb[] {
  return [
    ...backupsTrail(),
    {
      label: t("backups.automatic.title"),
      to: "/settings/backups/automatic",
    },
  ];
}

/** Settings, then Plugins. */
export function pluginsTrail(): Crumb[] {
  return [
    ...settingsTrail(),
    { label: t("plugins.title"), to: "/settings/plugins" },
  ];
}
