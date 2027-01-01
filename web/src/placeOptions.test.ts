import { expect, test } from "vitest";
import type { Account, Brokerage } from "./api.gen";
import { t } from "./messages";
import { accountOptions, portfolioOptions } from "./placeOptions";

test("an account's choice names it with its brokerage, an unknown one with none", () => {
  const accounts = [
    { id: "a1", name: "Main", brokerageId: "b1" },
    { id: "a2", name: "Main", brokerageId: "b2" },
  ] as Account[];
  const brokerages = [{ id: "b1", name: "Trading 212" }] as Brokerage[];
  expect(accountOptions(accounts, brokerages)).toEqual([
    ["a1", "Main · Trading 212"],
    ["a2", "Main · "],
  ]);
});

test("a portfolio's choices start with none", () => {
  expect(portfolioOptions([])).toEqual([["", t("field.portfolio.none")]]);
});
