import { expect, test } from "vitest";
import type { Account, Transaction } from "../api.gen";
import {
  clearedAmounts,
  initialTradeState,
  type TradeState,
} from "./tradeState";

const account = {
  id: "a1",
  name: "Main",
  brokerageId: "b1",
  currency: "EUR",
} as Account;

/** A stored row with what these tests share, overridden by over. */
const row = (over: Partial<Transaction>) =>
  ({
    id: "t1",
    type: "buy",
    settlement: "external",
    date: "2026-11-02",
    accountId: "a1",
    portfolioId: null,
    instrumentId: null,
    quantity: "0",
    price: "0",
    fees: null,
    amount: { amount: "0.00", currency: "EUR" },
    ...over,
  }) as Transaction;

const open = (
  type: string | null,
  transaction: Transaction | undefined,
  valued = false,
) =>
  initialTradeState({
    transaction,
    type,
    account,
    locale: "en-GB",
    valued,
  });

type Case = [
  string,
  string,
  Transaction | undefined,
  boolean,
  Partial<TradeState>,
];

test("initialTradeState: the switch, the stored amounts and a plain buy's mode", () => {
  const cases: Case[] = [
    ["buy create", "buy", undefined, false, { cashOn: false }],
    ["sell create", "sell", undefined, false, { cashOn: false }],
    ["income create", "income", undefined, false, { cashOn: false }],
    [
      "buy edit stored as cash",
      "buy",
      row({ type: "buy", settlement: "cash" }),
      false,
      { cashOn: true },
    ],
    [
      "sell edit stored as cash",
      "sell",
      row({ type: "sell", settlement: "cash" }),
      false,
      { cashOn: true },
    ],
    [
      "income edit stored as cash",
      "income",
      row({ type: "income", settlement: "cash" }),
      false,
      { cashOn: true },
    ],
    [
      "buy edit stored as external",
      "buy",
      row({ type: "buy", settlement: "external" }),
      false,
      { cashOn: false },
    ],
    [
      "sell edit stored as external",
      "sell",
      row({ type: "sell", settlement: "external" }),
      false,
      { cashOn: false },
    ],
    [
      "income edit stored as external",
      "income",
      row({ type: "income", settlement: "external" }),
      false,
      { cashOn: false },
    ],
    [
      "plugin-valued buy starts from its stored amount",
      "buy",
      row({
        type: "buy",
        quantity: "10",
        price: "100.35",
        amount: { amount: "1003.50", currency: "EUR" },
      }),
      true,
      { big: "1003.50", mode: "total" },
    ],
    [
      "plugin-valued transfer of units starts with its worth",
      "units",
      row({
        type: "transferOut",
        instrumentId: "b1",
        quantity: "4",
        price: "101",
        amount: { amount: "410.20", currency: "EUR" },
      }),
      true,
      { amount: "410.20" },
    ],
    [
      "plain buy opens per unit with its price",
      "buy",
      row({
        type: "buy",
        quantity: "3",
        price: "100",
        fees: null,
        amount: { amount: "300.00", currency: "EUR" },
      }),
      false,
      { mode: "unit", big: "100" },
    ],
  ];
  for (const [name, type, transaction, valued, want] of cases) {
    const got = open(type, transaction, valued) as Record<string, unknown>;
    const fields = Object.fromEntries(
      Object.keys(want).map((key) => [key, got[key]]),
    );
    expect([name, fields]).toEqual([name, want]);
  }
});

test("initialTradeState: a sale fills its quantity in the locale and its day", () => {
  const state = initialTradeState({
    transaction: undefined,
    type: "sell",
    account,
    locale: "de-DE",
    valued: false,
    sale: { instrumentId: "i1", quantity: "0.5", date: "2021-08-02" },
  });
  expect([state.quantity, state.date]).toEqual(["0,5", "2021-08-02"]);
});

test("clearedAmounts clears every amount and keeps the day, place and switch", () => {
  const state: TradeState = {
    quantity: "2",
    fees: "1",
    big: "100",
    price: "12",
    amount: "410.20",
    mode: "unit",
    date: "2026-11-02",
    place: { accountId: "a2", portfolioId: "p1" },
    cashOn: true,
  };
  expect(clearedAmounts(state)).toEqual({
    quantity: "",
    fees: "",
    big: "",
    price: "",
    amount: "",
    mode: "total",
    date: "2026-11-02",
    place: { accountId: "a2", portfolioId: "p1" },
    cashOn: true,
  });
});
