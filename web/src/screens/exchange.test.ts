import { expect, test } from "vitest";
import type { Transaction } from "../api.gen";
import {
  type ExchangeDraft,
  exchangeBatch,
  exchangeField,
  exchangeFields,
  exchangePatches,
  exchangeRateLine,
  exchangeSides,
  isExchange,
  otherCurrency,
  readExchangeAmount,
  sameCurrency,
} from "./exchange";

test("the other currency is EUR for HUF, otherwise the first that differs from paid", () => {
  expect(otherCurrency("HUF")).toBe("EUR");
  expect(otherCurrency("EUR")).toBe("AUD");
  expect(otherCurrency("AUD")).toBe("BRL");
});

test("two currencies are the same only when they are equal", () => {
  expect(sameCurrency("HUF", "HUF")).toBe(true);
  expect(sameCurrency("HUF", "EUR")).toBe(false);
});

test("the rate line is paid ÷ got to two decimals, in the user's locale", () => {
  expect(exchangeRateLine("40000", "HUF", "100.12", "EUR", "en-GB")).toBe(
    "1 EUR = 399.52 HUF",
  );
  expect(exchangeRateLine("40000", "HUF", "100.12", "EUR", "de-DE")).toBe(
    "1 EUR = 399,52 HUF",
  );
  // 100.5 ÷ 100 is exactly 1.005, rounded half away from zero to 1.01.
  expect(exchangeRateLine("100.5", "HUF", "100", "EUR", "en-GB")).toBe(
    "1 EUR = 1.01 HUF",
  );
  expect(exchangeRateLine("", "HUF", "100.12", "EUR", "en-GB")).toBeUndefined();
  expect(exchangeRateLine("40000", "HUF", "0", "EUR", "en-GB")).toBeUndefined();
  expect(
    exchangeRateLine("40000", "HUF", "0.00", "EUR", "en-GB"),
  ).toBeUndefined();
  expect(
    exchangeRateLine("40000", "HUF", "100", "HUF", "en-GB"),
  ).toBeUndefined();
});

test("typed exchange amounts are read in the user's locale; empty or invalid is empty", () => {
  expect(readExchangeAmount(" 1,234.5 ", "en-GB")).toBe("1234.5");
  expect(readExchangeAmount("1.234,5", "de-DE")).toBe("1234.5");
  expect(readExchangeAmount("", "en-GB")).toBe("");
  expect(readExchangeAmount("  ", "en-GB")).toBe("");
  expect(readExchangeAmount("1,5", "en-GB")).toBe("");
  expect(readExchangeAmount("abc", "en-GB")).toBe("");
});

const counterpart = (
  id: string,
  accountId: string,
  amount: string,
  currency: string,
) => ({ id, accountId, portfolioId: null, amount: { amount, currency } });
const transferRow = (
  type: string,
  accountId: string,
  amount: string,
  currency: string,
  over: Partial<Transaction> = {},
): Transaction =>
  ({
    id: "t1",
    accountId,
    type,
    date: "2026-11-06",
    amount: { amount, currency },
    counterpart: counterpart("t2", "a2", "100.12", "EUR"),
    ...over,
  }) as Transaction;

test("a row is an exchange only for a cash transfer whose counterpart is in another currency", () => {
  expect(isExchange(transferRow("transferOut", "a1", "40000", "HUF"))).toBe(
    true,
  );
  expect(
    isExchange(
      transferRow("transferIn", "a2", "100.12", "EUR", {
        counterpart: counterpart("t2", "a1", "40000", "HUF"),
      }),
    ),
  ).toBe(true);
  const same = transferRow("transferOut", "a1", "40000", "HUF", {
    counterpart: counterpart("t2", "a2", "40000", "HUF"),
  });
  expect(isExchange(same)).toBe(false);
  expect(
    isExchange(
      transferRow("transferOut", "a1", "40000", "HUF", { counterpart: null }),
    ),
  ).toBe(false);
  expect(
    isExchange(
      transferRow("transferOut", "a1", "10", "EUR", { instrumentId: "i1" }),
    ),
  ).toBe(false);
});

test("a row and its counterpart split into out and in sides, whichever row is opened", () => {
  const out = {
    id: "o1",
    accountId: "a1",
    amount: { amount: "40000", currency: "HUF" },
  };
  const inn = {
    id: "i1",
    accountId: "a2",
    amount: { amount: "100.12", currency: "EUR" },
  };
  const outRow = {
    id: "o1",
    accountId: "a1",
    type: "transferOut",
    amount: out.amount,
    counterpart: {
      id: "i1",
      accountId: "a2",
      portfolioId: null,
      amount: inn.amount,
    },
  } as Transaction;
  expect(exchangeSides(outRow)).toEqual({ out, in: inn });
  const inRow = {
    id: "i1",
    accountId: "a2",
    type: "transferIn",
    amount: inn.amount,
    counterpart: {
      id: "o1",
      accountId: "a1",
      portfolioId: null,
      amount: out.amount,
    },
  } as Transaction;
  expect(exchangeSides(inRow)).toEqual({ out, in: inn });
  expect(exchangeSides({ ...outRow, counterpart: null })).toBeUndefined();
});

const draft: ExchangeDraft = {
  paid: "40000",
  paidCurrency: "HUF",
  got: "100.12",
  gotCurrency: "EUR",
  fee: "",
  fromAccountId: "a1",
  toAccountId: "a2",
};

test("a create batches the exchange transfer, and the fee as its own row when typed", () => {
  expect(exchangeBatch(draft, "p1", "2026-11-06", "en-GB")).toEqual({
    items: [
      {
        transaction: null,
        transfer: {
          from: { accountId: "a1", portfolioId: "p1" },
          to: { accountId: "a2", portfolioId: "p1" },
          date: "2026-11-06",
          amount: { amount: "40000", currency: "HUF" },
          toAmount: { amount: "100.12", currency: "EUR" },
          instrumentId: null,
          quantity: null,
          price: null,
          settlement: null,
        },
      },
    ],
  });
  expect(
    exchangeBatch({ ...draft, fee: "500" }, "", "2026-11-06", "en-GB"),
  ).toEqual({
    items: [
      {
        transaction: null,
        transfer: {
          from: { accountId: "a1", portfolioId: null },
          to: { accountId: "a2", portfolioId: null },
          date: "2026-11-06",
          amount: { amount: "40000", currency: "HUF" },
          toAmount: { amount: "100.12", currency: "EUR" },
          instrumentId: null,
          quantity: null,
          price: null,
          settlement: null,
        },
      },
      {
        transaction: {
          type: "fee",
          accountId: "a1",
          portfolioId: null,
          date: "2026-11-06",
          instrumentId: null,
          quantity: null,
          price: null,
          fees: null,
          amount: { amount: "500", currency: "HUF" },
          settlement: "cash",
        },
        transfer: null,
      },
    ],
  });
});

test("the exchange batch reads amounts in the user's number format", () => {
  const body = exchangeBatch(
    {
      ...draft,
      paid: "40.000",
      got: "100,12",
      fee: "1,5",
    },
    "",
    "2026-11-06",
    "de-DE",
  );
  expect(body).toMatchObject({
    items: [
      {
        transfer: {
          amount: { amount: "40000", currency: "HUF" },
          toAmount: { amount: "100.12", currency: "EUR" },
        },
      },
      { transaction: { amount: { amount: "1.5", currency: "HUF" } } },
    ],
  });
});

test("a refused batch's fields map to the exchange form's fields", () => {
  const cases: [string, string | undefined][] = [
    ["items.0.transfer.amount.amount", "amount.amount"],
    ["items.0.transfer.amount.currency", "amount.currency"],
    ["items.0.transfer.toAmount.amount", "got.amount"],
    ["items.0.transfer.toAmount.currency", "got.currency"],
    ["items.1.transaction.amount.amount", "fee"],
    ["items.1.transaction.amount.currency", "fee"],
    ["items.0.transfer.date", "date"],
    ["items.0.transfer.accountId", "accountId"],
    ["items.0.transfer.portfolioId", "portfolioId"],
    ["items.0.transfer.to", "to"],
    ["items.1.transaction.date", "date"],
    ["items.1.transaction.accountId", "accountId"],
    ["items.1.transaction.portfolioId", "portfolioId"],
    ["items.0", undefined],
    ["items.1", undefined],
    ["something.else", undefined],
  ];
  for (const [path, want] of cases)
    expect([path, exchangeField(path)]).toEqual([path, want]);
});

test("a refusal's fields are keyed by form field, ignoring the unknown", () => {
  expect(
    exchangeFields({
      "items.0.transfer.amount.amount": "Must be greater than zero.",
      "items.0.transfer.toAmount.currency": "No such currency.",
      "items.1.transaction.amount.amount": "Must be greater than zero.",
      "items.0.transfer.date": "Not a day.",
      "items.0.transfer.accountId": "There is no such account.",
      "items.0.transfer.portfolioId": "There is no such portfolio.",
      unknown: "ignored",
    }),
  ).toEqual({
    "amount.amount": "Must be greater than zero.",
    "got.currency": "No such currency.",
    fee: "Must be greater than zero.",
    date: "Not a day.",
    accountId: "There is no such account.",
    portfolioId: "There is no such portfolio.",
  });
  expect(exchangeFields(null)).toEqual({});
});

test("a refused edit's bare fields map to the side that was PATCHed", () => {
  expect(exchangeFields({ date: "Use today or an earlier date." })).toEqual({
    date: "Use today or an earlier date.",
  });
  expect(
    exchangeFields(
      {
        "amount.amount": "Must be greater than zero.",
        "amount.currency": "Choose a currency from the list.",
        accountId: "There is no such account.",
        portfolioId: "There is no such portfolio.",
      },
      "out",
    ),
  ).toEqual({
    "amount.amount": "Must be greater than zero.",
    "amount.currency": "Choose a currency from the list.",
    accountId: "There is no such account.",
    portfolioId: "There is no such portfolio.",
  });
  expect(
    exchangeFields(
      {
        "amount.amount": "Must be greater than zero.",
        "amount.currency": "Choose a currency from the list.",
        accountId: "There is no such account.",
        portfolioId: "There is no such portfolio.",
      },
      "in",
    ),
  ).toEqual({
    "got.amount": "Must be greater than zero.",
    "got.currency": "Choose a currency from the list.",
    toAccountId: "There is no such account.",
    portfolioId: "There is no such portfolio.",
  });
  expect(exchangeField("amount.amount", "in")).toBe("got.amount");
  expect(exchangeField("accountId", "in")).toBe("toAccountId");
});

test("a shortfall's item placeholder maps to no form field", () => {
  expect(exchangeFields({ "items.1": "Not enough cash." })).toEqual({});
  expect(exchangeFields({ "items.0": "Not enough cash." })).toEqual({});
});

const original = {
  date: "2026-11-06",
  out: {
    id: "o1",
    accountId: "a1",
    amount: { amount: "40000", currency: "HUF" },
  },
  in: {
    id: "i1",
    accountId: "a2",
    amount: { amount: "100.12", currency: "EUR" },
  },
};
const edited = {
  date: "2026-11-06",
  out: {
    accountId: "a1",
    amount: { amount: "40000", currency: "HUF" },
  },
  in: {
    accountId: "a2",
    amount: { amount: "100.12", currency: "EUR" },
  },
};

test("an exchange edit sends no PATCH when nothing changed", () => {
  expect(exchangePatches(original, edited)).toEqual([]);
  expect(
    exchangePatches(original, {
      ...edited,
      out: {
        ...edited.out,
        amount: { amount: "40000.00", currency: "HUF" },
      },
    }),
  ).toEqual([]);
});

test("an exchange edit PATCHes each row with only its changed fields, out first", () => {
  expect(
    exchangePatches(original, {
      date: "2026-11-07",
      out: {
        accountId: "a3",
        amount: { amount: "42000", currency: "HUF" },
      },
      in: {
        accountId: "a4",
        amount: { amount: "100.5", currency: "EUR" },
      },
    }),
  ).toEqual([
    {
      side: "out",
      method: "PATCH",
      path: "/api/v1/transactions/o1",
      body: {
        date: "2026-11-07",
        accountId: "a3",
        amount: { amount: "42000", currency: "HUF" },
      },
    },
    {
      side: "in",
      method: "PATCH",
      path: "/api/v1/transactions/i1",
      body: {
        accountId: "a4",
        amount: { amount: "100.5", currency: "EUR" },
      },
    },
  ]);
});

test("an exchange edit PATCHes only the row whose amount or account changed", () => {
  expect(
    exchangePatches(original, {
      ...edited,
      in: {
        accountId: "a2",
        amount: { amount: "100.50", currency: "EUR" },
      },
    }),
  ).toEqual([
    {
      side: "in",
      method: "PATCH",
      path: "/api/v1/transactions/i1",
      body: { amount: { amount: "100.50", currency: "EUR" } },
    },
  ]);
  expect(
    exchangePatches(original, {
      ...edited,
      date: "2026-11-07",
      out: {
        accountId: "a3",
        amount: { amount: "40000", currency: "HUF" },
      },
    }),
  ).toEqual([
    {
      side: "out",
      method: "PATCH",
      path: "/api/v1/transactions/o1",
      body: { date: "2026-11-07", accountId: "a3" },
    },
  ]);
});
