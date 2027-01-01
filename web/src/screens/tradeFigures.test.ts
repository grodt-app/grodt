import { expect, test } from "vitest";
import type { Transaction } from "../api.gen";
import {
  type TradeFiguresInput,
  tradeFigures,
  tradeMode,
} from "./tradeFigures";

type Row = [
  string,
  boolean,
  "total" | "unit",
  string | null,
  string | null,
  string | null,
  TradeFiguresInput["stored"] | undefined,
  [string | null, string | null, boolean, boolean],
];

const stored = { quantity: "10", price: "100", fees: "", amount: "1003.5" };

const rows: Row[] = [
  [
    "buy total",
    false,
    "total",
    "10",
    "1126.50",
    "1.50",
    undefined,
    ["112.5", "1126.50", false, false],
  ],
  [
    "buy unit",
    false,
    "unit",
    "10",
    "112.5",
    "1.5",
    undefined,
    ["112.5", "1126.50", false, false],
  ],
  [
    "sell total",
    true,
    "total",
    "2",
    "240",
    "1",
    undefined,
    ["120.5", "240", false, false],
  ],
  [
    "sell unit",
    true,
    "unit",
    "2",
    "120.5",
    "1",
    undefined,
    ["120.5", "240.00", false, false],
  ],
  [
    "rounds the price to 8 decimals",
    false,
    "total",
    "3",
    "100",
    "",
    undefined,
    ["33.33333333", "100", false, false],
  ],
  [
    "no quantity",
    false,
    "total",
    "",
    "100",
    "",
    undefined,
    [null, "100", false, false],
  ],
  [
    "zero quantity",
    false,
    "total",
    "0",
    "100",
    "",
    undefined,
    [null, "100", true, false],
  ],
  [
    "fees above the total",
    false,
    "total",
    "1",
    "5",
    "5.01",
    undefined,
    [null, "5", false, true],
  ],
  [
    "fees equal the total",
    false,
    "total",
    "1",
    "5",
    "5",
    undefined,
    ["0", "5", false, false],
  ],
  [
    "sell fees above the sale",
    true,
    "unit",
    "1",
    "5",
    "5.01",
    undefined,
    ["5", null, false, true],
  ],
  [
    "no big number",
    false,
    "total",
    "10",
    null,
    "",
    undefined,
    [null, null, false, false],
  ],
  [
    "stored price kept on an unchanged edit",
    false,
    "total",
    "10",
    "1003.50",
    "0",
    stored,
    ["100", "1003.50", false, false],
  ],
  [
    "stored price computed again when quantity changed",
    false,
    "total",
    "10.03",
    "1003.50",
    "0",
    stored,
    ["100.04985045", "1003.50", false, false],
  ],
];

test("tradeFigures: price, total and flags from the mode and what is typed", () => {
  for (const [
    name,
    sell,
    mode,
    quantity,
    big,
    fees,
    saved,
    [price, total, quantityZero, feesTooHigh],
  ] of rows)
    expect([
      name,
      tradeFigures({
        sell,
        mode,
        quantity,
        big,
        fees,
        minor: 2,
        stored: saved,
      }),
    ]).toEqual([name, { price, total, quantityZero, feesTooHigh }]);
});

const tx = (over: Partial<Transaction>) =>
  ({
    id: "t1",
    type: "buy",
    quantity: "10",
    price: "112.5",
    fees: "1.5",
    amount: { amount: "1126.50", currency: "EUR" },
    ...over,
  }) as Transaction;

test("tradeMode: a create in total, a computed row in unit, and a differing amount in total", () => {
  expect(tradeMode(undefined)).toBe("total");
  expect(tradeMode(tx({}))).toBe("unit");
  expect(
    tradeMode(tx({ amount: { amount: "1000.00", currency: "EUR" } })),
  ).toBe("total");
  expect(
    tradeMode(
      tx({
        type: "sell",
        quantity: "2",
        price: "130",
        fees: null,
        amount: { amount: "260.00", currency: "EUR" },
      }),
    ),
  ).toBe("unit");
  expect(
    tradeMode(
      tx({
        type: "sell",
        quantity: "2",
        price: "130",
        fees: null,
        amount: { amount: "100.00", currency: "EUR" },
      }),
    ),
  ).toBe("total");
});
