import { expect, test } from "vitest";
import type { HoldingListScreen, HoldingRow } from "../api.gen";
import {
  type HoldingSort,
  inClass,
  matches,
  nextSort,
  orderHoldings,
  type SortKey,
  sortOf,
  sortParams,
} from "./holdingsView";

const row = (id: string, name: string, detail = "1 × X"): HoldingRow =>
  ({ id, name, detail }) as HoldingRow;

test("nextSort: the same key flips the order, another key takes its natural one", () => {
  const cases: [HoldingSort, SortKey, HoldingSort][] = [
    [
      { key: "value", descending: true },
      "value",
      { key: "value", descending: false },
    ],
    [
      { key: "value", descending: false },
      "value",
      { key: "value", descending: true },
    ],
    [
      { key: "value", descending: true },
      "gain",
      { key: "gain", descending: true },
    ],
    [
      { key: "gain", descending: true },
      "name",
      { key: "name", descending: false },
    ],
  ];
  for (const [current, key, want] of cases)
    expect([current, key, nextSort(current, key)]).toEqual([
      current,
      key,
      want,
    ]);
});

test("sortOf reads a sort from the address, its natural order when it says none", () => {
  const cases: [string, HoldingSort][] = [
    ["", { key: "value", descending: true }],
    ["?sort=gain&order=asc", { key: "gain", descending: false }],
    ["?sort=name", { key: "name", descending: false }],
    ["?sort=name&order=desc", { key: "name", descending: true }],
    ["?sort=bogus", { key: "value", descending: true }],
  ];
  for (const [query, want] of cases)
    expect([query, sortOf(new URLSearchParams(query))]).toEqual([query, want]);
});

test("sortParams writes the address sortOf reads back, and none for the default", () => {
  const sorts: HoldingSort[] = [
    { key: "value", descending: true },
    { key: "value", descending: false },
    { key: "gain", descending: true },
    { key: "gain", descending: false },
    { key: "name", descending: true },
    { key: "name", descending: false },
  ];
  for (const sort of sorts) {
    const search = new URLSearchParams();
    sortParams(search, sort);
    expect([sort, sortOf(search)]).toEqual([sort, sort]);
  }
  const search = new URLSearchParams("?sort=gain&order=asc");
  sortParams(search, { key: "value", descending: true });
  expect(search.toString()).toBe("");
});

test("matches finds a holding by its name or its symbol, without case or accents", () => {
  const emap = row("emap", "EMÁP 2028/U_EUR");
  const ishares = row("ishares", "iShares Core", "2 × EMIM");
  const bond = row("bond", "Dutch bond", "7512 × C281123U25");
  const cases: [HoldingRow, string, boolean][] = [
    [emap, "emap", true],
    [ishares, "ishares", true],
    [bond, "C281123U25", true],
    [emap, "  ", true],
    [emap, "tesla", false],
  ];
  for (const [holding, query, want] of cases)
    expect([holding.id, query, matches(holding, query)]).toEqual([
      holding.id,
      query,
      want,
    ]);
});

test("orderHoldings: by value and gain, highest first, a row without one last", () => {
  const screen = {
    holdings: [
      row("a", "Alpha"),
      row("b", "Bravo"),
      row("c", "Charlie"),
      row("d", "Delta"),
    ],
    byValue: ["c", "a", "b"],
    byGain: ["b"],
  } as HoldingListScreen;
  const ids = (sort: HoldingSort) =>
    orderHoldings(screen, sort).map((holding) => holding.id);
  const cases: [HoldingSort, string[]][] = [
    [{ key: "value", descending: true }, ["c", "a", "b", "d"]],
    [{ key: "value", descending: false }, ["b", "a", "c", "d"]],
    [{ key: "name", descending: true }, ["d", "c", "b", "a"]],
    [{ key: "gain", descending: true }, ["b", "a", "c", "d"]],
  ];
  for (const [sort, want] of cases)
    expect([sort, ids(sort)]).toEqual([sort, want]);
});

test("inClass: the class's ids, and none of a class it does not hold", () => {
  const screen = {
    assetClasses: [{ class: "stocks", ids: ["a", "b"] }],
  } as HoldingListScreen;
  expect([...inClass(screen, "stocks")]).toEqual(["a", "b"]);
  expect([...inClass(screen, "bonds")]).toEqual([]);
});
