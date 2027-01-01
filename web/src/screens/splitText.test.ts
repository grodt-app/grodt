import { expect, test } from "vitest";
import { ApiError } from "../api";
import type { Shortfall, SplitFraction, SplitRow } from "../api.gen";
import {
  dateRefusal,
  insufficientLine,
  splitDetail,
  splitName,
  topRows,
} from "./splitText";

const split = (over: Partial<SplitRow>): SplitRow =>
  ({
    id: "s1",
    date: "10 Jun 2024",
    day: "2024-06-10",
    newUnits: 10,
    oldUnits: 1,
    ratio: "10:1",
    reported: null,
    status: "applied",
    check: null,
    effect: null,
    trades: [],
    ...over,
  }) as SplitRow;

const fraction = (over: Partial<SplitFraction>): SplitFraction =>
  ({
    splitId: "s2",
    accountId: "a1",
    portfolioId: null,
    account: "Main",
    day: "2021-08-02",
    date: "2 Aug 2021",
    quantity: "0.5",
    text: "0.5",
    ...over,
  }) as SplitFraction;

test("splitName: the ratio and the date", () => {
  expect(splitName(split({ ratio: "10:1", date: "10 Jun 2024" }))).toBe(
    "10:1 split on 10 Jun 2024",
  );
});

test("topRows: each check's title, newest first, then the fraction", () => {
  const rows = topRows(
    [
      split({
        id: "old",
        day: "2021-08-02",
        date: "2 Aug 2021",
        ratio: "1:8",
        newUnits: 1,
        oldUnits: 8,
        check: "added",
      }),
      split({
        id: "ask",
        day: "2024-04-02",
        date: "2 Apr 2024",
        ratio: "1253:1000",
        check: "asking",
      }),
      split({
        id: "adj",
        day: "2024-06-10",
        date: "10 Jun 2024",
        ratio: "10:1",
        check: "adjusted",
      }),
      split({
        id: "add",
        day: "2024-07-01",
        date: "1 Jul 2024",
        ratio: "10:1",
        check: "added",
      }),
      split({
        id: "con",
        day: "2024-08-01",
        date: "1 Aug 2024",
        ratio: "1:8",
        newUnits: 1,
        oldUnits: 8,
        check: "conflict",
      }),
      split({
        id: "none",
        day: "2024-09-01",
        date: "1 Sep 2024",
        ratio: "2:1",
        check: null,
      }),
    ],
    fraction({ splitId: "old" }),
  );
  expect(
    rows.map((row) => [row.splitId, row.title, row.detail, row.fraction]),
  ).toEqual([
    [
      "con",
      "You would have fewer shares than you sold",
      "1:8 split on 1 Aug 2024",
      false,
    ],
    [
      "add",
      "The new shares are recorded as a buy",
      "10:1 split on 1 Jul 2024",
      false,
    ],
    [
      "adj",
      "Your trades look already adjusted",
      "10:1 split on 10 Jun 2024",
      false,
    ],
    [
      "ask",
      "What happened to your shares?",
      "1253:1000 split on 2 Apr 2024",
      false,
    ],
    [
      "old",
      "The shares that went away are recorded as a sale",
      "1:8 split on 2 Aug 2021",
      false,
    ],
    [
      "old",
      "Were you paid cash for 0.5 share?",
      "1:8 split on 2 Aug 2021",
      true,
    ],
  ]);
});

test("topRows: nothing waiting, no rows", () => {
  expect(topRows([split({ check: null })], null)).toEqual([]);
});

test("splitDetail: date with effect, unchanged text, or the date alone when waiting or without either", () => {
  expect(
    splitDetail(
      split({
        date: "10 Jun 2024",
        effect: "40 → 400",
        check: null,
        status: "applied",
      }),
    ),
  ).toBe("10 Jun 2024 · 40 → 400 shares");
  expect(
    splitDetail(
      split({
        date: "2 Apr 2024",
        effect: null,
        check: null,
        status: "unchanged",
      }),
    ),
  ).toBe("2 Apr 2024 · Number of shares unchanged");
  expect(
    splitDetail(
      split({
        date: "20 Nov 2026",
        effect: "10 → 100",
        check: "asking",
        status: "pending",
      }),
    ),
  ).toBe("20 Nov 2026");
  expect(
    splitDetail(
      split({
        date: "1 Jul 2024",
        effect: null,
        check: null,
        status: "applied",
      }),
    ),
  ).toBe("1 Jul 2024");
});

test("dateRefusal: the server's date text, and nothing for another field or error", () => {
  const refused = (fields: Record<string, string> | null) =>
    new ApiError(422, {
      code: "validation_failed",
      message: "Validation failed",
      fields,
    });
  expect(dateRefusal(refused({ date: "Must not be in the future" }))).toBe(
    "Must not be in the future",
  );
  expect(dateRefusal(refused({ newUnits: "Too large" }))).toBeUndefined();
  expect(dateRefusal(new Error("failed"))).toBeUndefined();
});

test("insufficientLine: the account, quantity, symbol and date in the locale", () => {
  const short = {
    accountId: "a1",
    portfolioId: null,
    date: "2024-07-03",
    amount: null,
    instrumentId: "i1",
    quantity: "40",
  } as Shortfall;
  expect(insufficientLine(short, "Main", "NVDA", "en-GB")).toBe(
    "On 3 Jul 2024, Main would be 40 NVDA short. Check the split, or your trades before and after it.",
  );
  expect(insufficientLine(short, undefined, "NVDA", "en-GB")).toBe(
    "On 3 Jul 2024, you would be 40 NVDA short. Check the split, or your trades before and after it.",
  );
});
