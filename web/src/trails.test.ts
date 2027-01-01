import { expect, test } from "vitest";
import { t } from "./messages";
import {
  accountTrail,
  automaticBackupsTrail,
  backupsTrail,
  brokerageTrail,
  holdingsTrail,
  pluginsTrail,
  portfolioTrail,
  scopeTrail,
  settingsTrail,
  wealthTrail,
} from "./trails";

const wealth = { label: t("nav.wealth"), to: "/wealth" };
const holdings = { label: t("nav.holdings"), to: "/holdings" };
const settings = { label: t("nav.settings"), to: "/settings" };
const brokerages = [{ id: "b1", name: "Erste" }];

test("wealthTrail is Wealth", () => {
  expect(wealthTrail()).toEqual([wealth]);
});

test("holdingsTrail is Holdings", () => {
  expect(holdingsTrail()).toEqual([holdings]);
});

test("brokerageTrail is Wealth and the brokerage, or Wealth without it", () => {
  expect(brokerageTrail()).toEqual([wealth]);
  expect(brokerageTrail({ id: "b1", name: "Erste" })).toEqual([
    wealth,
    { label: "Erste", to: "/brokerages/b1" },
  ]);
});

test("accountTrail is Wealth, its brokerage and the account, or Wealth without it", () => {
  expect(accountTrail()).toEqual([wealth]);
  expect(
    accountTrail({ id: "a1", name: "Main", brokerageId: "b1" }, brokerages),
  ).toEqual([
    wealth,
    { label: "Erste", to: "/brokerages/b1" },
    { label: "Main", to: "/accounts/a1" },
  ]);
});

test("accountTrail without its brokerage in the list is Wealth and the account", () => {
  expect(
    accountTrail({ id: "a1", name: "Main", brokerageId: "b2" }, brokerages),
  ).toEqual([wealth, { label: "Main", to: "/accounts/a1" }]);
  expect(accountTrail({ id: "a1", name: "Main", brokerageId: "b1" })).toEqual([
    wealth,
    { label: "Main", to: "/accounts/a1" },
  ]);
});

test("accountTrail encodes an id with a space", () => {
  expect(accountTrail({ id: "a b", name: "Main", brokerageId: "b1" })).toEqual([
    wealth,
    { label: "Main", to: "/accounts/a%20b" },
  ]);
});

test("portfolioTrail is Wealth and the portfolio, or Wealth without it", () => {
  expect(portfolioTrail()).toEqual([wealth]);
  expect(portfolioTrail({ id: "p1", name: "Fire" })).toEqual([
    wealth,
    { label: "Fire", to: "/portfolios/p1" },
  ]);
});

test("scopeTrail follows the account id", () => {
  const scope = new URLSearchParams({ accountId: "a1" });
  expect(
    scopeTrail(scope, {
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

test("scopeTrail follows the portfolio id", () => {
  const scope = new URLSearchParams({ portfolioId: "p1" });
  expect(
    scopeTrail(scope, {
      accounts: [{ id: "a1", name: "Main", brokerageId: "b1" }],
      brokerages,
      portfolios: [{ id: "p1", name: "Fire" }],
    }),
  ).toEqual([wealth, { label: "Fire", to: "/portfolios/p1" }]);
});

test("scopeTrail follows the brokerage id", () => {
  const scope = new URLSearchParams({ brokerageId: "b1" });
  expect(
    scopeTrail(scope, {
      accounts: [{ id: "a1", name: "Main", brokerageId: "b1" }],
      brokerages,
      portfolios: [{ id: "p1", name: "Fire" }],
    }),
  ).toEqual([wealth, { label: "Erste", to: "/brokerages/b1" }]);
});

test("scopeTrail is Holdings with no id", () => {
  expect(scopeTrail(new URLSearchParams(), {})).toEqual([holdings]);
});

test("scopeTrail is Wealth when its id is not in the list", () => {
  const lists = {
    accounts: [{ id: "a1", name: "Main", brokerageId: "b1" }],
    brokerages,
    portfolios: [{ id: "p1", name: "Fire" }],
  };
  expect(
    scopeTrail(new URLSearchParams({ accountId: "missing" }), lists),
  ).toEqual([wealth]);
  expect(
    scopeTrail(new URLSearchParams({ portfolioId: "missing" }), lists),
  ).toEqual([wealth]);
  expect(
    scopeTrail(new URLSearchParams({ brokerageId: "missing" }), lists),
  ).toEqual([wealth]);
});

test("scopeTrail prefers the account id over the portfolio id", () => {
  const scope = new URLSearchParams({ accountId: "a1", portfolioId: "p1" });
  expect(
    scopeTrail(scope, {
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

test("settingsTrail is Settings", () => {
  expect(settingsTrail()).toEqual([settings]);
});

test("backupsTrail is Settings and Backups", () => {
  expect(backupsTrail()).toEqual([
    settings,
    { label: t("backups.title"), to: "/settings/backups" },
  ]);
});

test("automaticBackupsTrail is Settings, Backups and Automatic backups", () => {
  expect(automaticBackupsTrail()).toEqual([
    settings,
    { label: t("backups.title"), to: "/settings/backups" },
    {
      label: t("backups.automatic.title"),
      to: "/settings/backups/automatic",
    },
  ]);
});

test("pluginsTrail is Settings and Plugins", () => {
  expect(pluginsTrail()).toEqual([
    settings,
    { label: t("plugins.title"), to: "/settings/plugins" },
  ]);
});
