import { expect, test } from "vitest";
import {
  groupOf,
  groupsOffered,
  groupTypes,
  pluginNames,
} from "./chooserGroups";

test("cash types: create offers a transfer and an exchange too, an edit does not", () => {
  expect(groupTypes("cash", false)).toEqual([
    "deposit",
    "withdrawal",
    "income",
    "fee",
    "transfer",
    "exchange",
  ]);
  expect(groupTypes("cash", true)).toEqual([
    "deposit",
    "withdrawal",
    "income",
    "fee",
  ]);
});

test("investment types: create offers a transfer of units too, an edit does not", () => {
  expect(groupTypes("investments", false)).toEqual(["buy", "sell", "units"]);
  expect(groupTypes("investments", true)).toEqual(["buy", "sell"]);
});

test("a type's group: entries are plugins, trades investments, the rest cash", () => {
  const cases: [string, ReturnType<typeof groupOf>][] = [
    ["deposit", "cash"],
    ["withdrawal", "cash"],
    ["income", "cash"],
    ["fee", "cash"],
    ["transfer", "cash"],
    ["exchange", "cash"],
    ["buy", "investments"],
    ["sell", "investments"],
    ["units", "investments"],
    ["entry:p:e", "plugins"],
  ];
  for (const [type, want] of cases)
    expect([type, groupOf(type)]).toEqual([type, want]);
});

test("groups offered: plugins last only for a create with entries", () => {
  expect(groupsOffered(false, 0)).toEqual(["cash", "investments"]);
  expect(groupsOffered(false, 2)).toEqual(["cash", "investments", "plugins"]);
  expect(groupsOffered(true, 2)).toEqual(["cash", "investments"]);
});

test("plugin names: distinct in first-seen order, joined, empty when none", () => {
  expect(pluginNames(["MÁK", "MÁK", "Crypto"])).toBe("MÁK, Crypto");
  expect(pluginNames([])).toBe("");
});
