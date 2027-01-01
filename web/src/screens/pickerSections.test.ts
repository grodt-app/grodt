import { expect, test } from "vitest";
import type { Instrument } from "../api.gen";
import { pickerSections } from "./pickerSections";

/** An instrument as the API sends it, with only the fields these rules read. */
const instrument = (i: Partial<Instrument>) => i as Instrument;

const apple = instrument({
  id: "a",
  symbol: "AAPL",
  name: "Apple",
  held: "0.5",
  lastUsed: "2026-01-15",
  hidden: false,
});
// A held quantity of 0 is no holding.
const vwce = instrument({
  id: "b",
  symbol: "VWCE",
  name: "Vanguard",
  held: "0",
  lastUsed: "2026-03-01",
  hidden: false,
});
const microsoft = instrument({
  id: "c",
  symbol: "MSFT",
  name: "Microsoft",
  held: "0.00",
  lastUsed: null,
  hidden: false,
});
const hiddenVw = instrument({
  id: "d",
  symbol: "XYZ",
  name: "VW hidden",
  held: "2",
  lastUsed: "2025-12-01",
  hidden: true,
});
const alpha = instrument({
  id: "e",
  symbol: "AAA",
  name: "Alpha",
  held: "0.00",
  lastUsed: "2026-03-01",
  hidden: false,
});
const zzz = instrument({
  id: "f",
  symbol: "ZZZ",
  name: "Zeta",
  held: null,
  lastUsed: "2026-04-01",
  hidden: false,
});
const vwGroup = instrument({
  id: "g",
  symbol: "ABC",
  name: "VW Group",
  held: null,
  lastUsed: null,
  hidden: false,
});
const nasdaq = instrument({
  id: "h",
  symbol: "QQQ",
  name: "Nasdaq",
  held: null,
  lastUsed: null,
  hidden: true,
});

const instruments = [
  apple,
  vwce,
  microsoft,
  hiddenVw,
  alpha,
  zzz,
  vwGroup,
  nasdaq,
];
const heldByAccount = { a: "0.5", c: "3" };
const ids = (list: Instrument[]) => list.map((i) => i.id);

test("yours is every instrument not hidden, those an account holds first, then by use", () => {
  const { yours } = pickerSections(instruments, heldByAccount, "", false);
  expect(ids(yours)).toEqual(["a", "c", "f", "e", "b", "g"]);
});

test("yours with a query keeps those whose symbol or name contains it", () => {
  const { yours } = pickerSections(instruments, undefined, "  VW ", false);
  expect(ids(yours)).toEqual(["b", "g"]);
});

test("hidden is empty until it is asked for, matches a query, or edit lists every one", () => {
  const cases: [string, boolean, string, string[]][] = [
    ["no query", false, "", []],
    ["a matching query", false, "vw", ["d"]],
    ["edit, no query", true, "", ["d", "h"]],
    ["edit, a query", true, "vw", ["d", "h"]],
  ];
  for (const [name, edit, query, expected] of cases)
    expect(
      ids(pickerSections(instruments, undefined, query, edit).hidden),
      name,
    ).toEqual(expected);
});
