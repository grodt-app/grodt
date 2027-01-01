import { expect, test } from "vitest";
import { t } from "./messages";
import {
  underAccount,
  underAutomaticBackups,
  underBackups,
  underBrokerage,
  underHoldings,
  underPlugins,
  underPortfolio,
  underScope,
  underSettings,
  underWealth,
} from "./trails";

const wealth = { label: t("nav.wealth"), to: "/wealth" };
const holdings = { label: t("nav.holdings"), to: "/holdings" };
const settings = { label: t("nav.settings"), to: "/settings" };
const brokerages = [{ id: "b1", name: "Erste" }];

test("underWealth is Wealth", () => {
  expect(underWealth()).toEqual([wealth]);
});

test("underHoldings is Holdings", () => {
  expect(underHoldings()).toEqual([holdings]);
});

test("underBrokerage is Wealth and the brokerage, or Wealth without it", () => {
  expect(underBrokerage()).toEqual([wealth]);
  expect(underBrokerage({ id: "b1", name: "Erste" })).toEqual([
    wealth,
    { label: "Erste", to: "/brokerages/b1" },
  ]);
});

test("underAccount is Wealth, its brokerage and the account, or Wealth without it", () => {
  expect(underAccount()).toEqual([wealth]);
  expect(
    underAccount({ id: "a1", name: "Main", brokerageId: "b1" }, brokerages),
  ).toEqual([
    wealth,
    { label: "Erste", to: "/brokerages/b1" },
    { label: "Main", to: "/accounts/a1" },
  ]);
});

test("underAccount without its brokerage in the list is Wealth and the account", () => {
  expect(
    underAccount({ id: "a1", name: "Main", brokerageId: "b2" }, brokerages),
  ).toEqual([wealth, { label: "Main", to: "/accounts/a1" }]);
  expect(underAccount({ id: "a1", name: "Main", brokerageId: "b1" })).toEqual([
    wealth,
    { label: "Main", to: "/accounts/a1" },
  ]);
});

test("underAccount encodes an id with a space", () => {
  expect(underAccount({ id: "a b", name: "Main", brokerageId: "b1" })).toEqual([
    wealth,
    { label: "Main", to: "/accounts/a%20b" },
  ]);
});

test("underPortfolio is Wealth and the portfolio, or Wealth without it", () => {
  expect(underPortfolio()).toEqual([wealth]);
  expect(underPortfolio({ id: "p1", name: "Fire" })).toEqual([
    wealth,
    { label: "Fire", to: "/portfolios/p1" },
  ]);
});

test("underScope follows the account id", () => {
  const scope = new URLSearchParams({ accountId: "a1" });
  expect(
    underScope(scope, {
      accounts: [{ id: "a1", name: "Main", brokerageId: "b1" }],
      brokerages,
      portfolios: [{ id: "p1", name: "Fire" }],
    }),
  ).toEqual([
    wealth,
    { label: "Erste", to: "/brokerages/b1" },
    { label: "Main", to: "/accounts/a1" },
  ]);
});

test("underScope follows the portfolio id", () => {
  const scope = new URLSearchParams({ portfolioId: "p1" });
  expect(
    underScope(scope, {
      accounts: [{ id: "a1", name: "Main", brokerageId: "b1" }],
      brokerages,
      portfolios: [{ id: "p1", name: "Fire" }],
    }),
  ).toEqual([wealth, { label: "Fire", to: "/portfolios/p1" }]);
});

test("underScope follows the brokerage id", () => {
  const scope = new URLSearchParams({ brokerageId: "b1" });
  expect(
    underScope(scope, {
      accounts: [{ id: "a1", name: "Main", brokerageId: "b1" }],
      brokerages,
      portfolios: [{ id: "p1", name: "Fire" }],
    }),
  ).toEqual([wealth, { label: "Erste", to: "/brokerages/b1" }]);
});

test("underScope is Holdings with no id", () => {
  expect(underScope(new URLSearchParams(), {})).toEqual([holdings]);
});

test("underScope is Wealth when its id is not in the list", () => {
  const lists = {
    accounts: [{ id: "a1", name: "Main", brokerageId: "b1" }],
    brokerages,
    portfolios: [{ id: "p1", name: "Fire" }],
  };
  expect(
    underScope(new URLSearchParams({ accountId: "missing" }), lists),
  ).toEqual([wealth]);
  expect(
    underScope(new URLSearchParams({ portfolioId: "missing" }), lists),
  ).toEqual([wealth]);
  expect(
    underScope(new URLSearchParams({ brokerageId: "missing" }), lists),
  ).toEqual([wealth]);
});

test("underScope prefers the account id over the portfolio id", () => {
  const scope = new URLSearchParams({ accountId: "a1", portfolioId: "p1" });
  expect(
    underScope(scope, {
      accounts: [{ id: "a1", name: "Main", brokerageId: "b1" }],
      brokerages,
      portfolios: [{ id: "p1", name: "Fire" }],
    }),
  ).toEqual([
    wealth,
    { label: "Erste", to: "/brokerages/b1" },
    { label: "Main", to: "/accounts/a1" },
  ]);
});

test("underSettings is Settings", () => {
  expect(underSettings()).toEqual([settings]);
});

test("underBackups is Settings and Backups", () => {
  expect(underBackups()).toEqual([
    settings,
    { label: t("backups.title"), to: "/settings/backups" },
  ]);
});

test("underAutomaticBackups is Settings, Backups and Automatic backups", () => {
  expect(underAutomaticBackups()).toEqual([
    settings,
    { label: t("backups.title"), to: "/settings/backups" },
    {
      label: t("backups.automatic.title"),
      to: "/settings/backups/automatic",
    },
  ]);
});

test("underPlugins is Settings and Plugins", () => {
  expect(underPlugins()).toEqual([
    settings,
    { label: t("plugins.title"), to: "/settings/plugins" },
  ]);
});
