import { expect, test } from "vitest";
import type { Instrument, Transaction } from "../api.gen";
import type { FieldMessage } from "../formErrors";
import {
  errorFields,
  type FormSpec,
  formSpec,
  idempotencyHeaders,
  kindOf,
  transactionRequest,
  valuedBy,
} from "./transactionKind";

/** A submitted form with fields, as the browser builds it. */
const form = (fields: Record<string, string>) => {
  const f = new FormData();
  for (const [name, value] of Object.entries(fields)) f.set(name, value);
  return f;
};
/** The row an edit starts from; the request reads only its id and type. */
const row = (id: string, type: string) => ({ id, type }) as Transaction;
const date = "2026-11-02";
const noUnits = { instrumentId: null, quantity: null, price: null };

test("a type's kind: a trade moves units, and a transfer or units takes two rows", () => {
  const cases: [string, ReturnType<typeof kindOf>][] = [
    ["deposit", { trade: false, moves: false, twoRows: false }],
    ["withdrawal", { trade: false, moves: false, twoRows: false }],
    ["fee", { trade: false, moves: false, twoRows: false }],
    ["income", { trade: false, moves: false, twoRows: false }],
    ["buy", { trade: true, moves: true, twoRows: false }],
    ["sell", { trade: true, moves: true, twoRows: false }],
    ["units", { trade: false, moves: true, twoRows: true }],
    ["transfer", { trade: false, moves: false, twoRows: true }],
    ["exchange", { trade: false, moves: false, twoRows: true }],
  ];
  for (const [type, want] of cases)
    expect([type, kindOf(type)]).toEqual([type, want]);
});

test("the amount a plugin values: its currency and the row's own amount, else none", () => {
  const bond = {
    id: "b1",
    currency: "EUR",
    valuedByPlugin: true,
  } as Instrument;
  const equity = { id: "e1", currency: "EUR" } as Instrument;
  const row = {
    instrumentId: "b1",
    amount: { amount: "410.20", currency: "EUR" },
  } as Transaction;
  expect(valuedBy(false, bond, undefined)).toBeUndefined();
  expect(valuedBy(true, undefined, undefined)).toBeUndefined();
  expect(valuedBy(true, equity, undefined)).toBeUndefined();
  expect(valuedBy(true, bond, row)).toEqual({
    currency: "EUR",
    stored: "410.20",
  });
  // Another instrument's amount is another amount.
  expect(valuedBy(true, bond, { ...row, instrumentId: "x" })).toEqual({
    currency: "EUR",
    stored: "",
  });
});

test("a deposit is created in cash, with the amount read in the user's number format", () => {
  const f = form({
    accountId: "a1",
    portfolioId: "",
    amount: " 1,234.5 ",
    currency: "EUR",
    date,
  });
  expect(transactionRequest("deposit", f, "en-GB")).toEqual({
    method: "POST",
    path: "/api/v1/transactions",
    body: {
      type: "deposit",
      accountId: "a1",
      portfolioId: null,
      date,
      ...noUnits,
      fees: null,
      amount: { amount: "1234.5", currency: "EUR" },
      settlement: "cash",
    },
  });
});

test("a deposit's amount is read in the user's number format", () => {
  const cases: [locale: string, typed: string, want: string][] = [
    ["de-DE", "1.234,5", "1234.5"],
    ["hu-HU", "1 234,5", "1234.5"],
    ["en-GB", "1,234", "1234"],
    ["de-DE", "1.234", "1234"],
  ];
  for (const [locale, typed, want] of cases) {
    const f = form({
      accountId: "a1",
      portfolioId: "",
      amount: typed,
      currency: "EUR",
      date,
    });
    expect(transactionRequest("deposit", f, locale).body.amount).toEqual({
      amount: want,
      currency: "EUR",
    });
  }
});

test("a withdrawal and a fee always settle in cash", () => {
  for (const type of ["withdrawal", "fee"] as const) {
    const f = form({
      accountId: "a1",
      amount: "3",
      currency: "EUR",
      settlement: "external",
      date,
    });
    expect(transactionRequest(type, f, "en-GB").body).toMatchObject({
      type,
      settlement: "cash",
    });
  }
});

test("an income settles as chosen on a create and an edit, in its portfolio", () => {
  for (const settlement of ["external", "cash"] as const) {
    const f = form({
      accountId: "a1",
      portfolioId: "p1",
      settlement,
      amount: "12.30",
      currency: "USD",
      date,
    });
    const body = {
      type: "income" as const,
      accountId: "a1",
      portfolioId: "p1",
      date,
      ...noUnits,
      fees: null,
      amount: { amount: "12.30", currency: "USD" },
      settlement,
    };
    expect(transactionRequest("income", f, "en-GB")).toEqual({
      method: "POST",
      path: "/api/v1/transactions",
      body,
    });
    expect(
      transactionRequest("income", f, "en-GB", row("t1", "income")),
    ).toEqual({
      method: "PATCH",
      path: "/api/v1/transactions/t1",
      body,
    });
  }
});

test("a buy sends its units and fees, no amount, and no fees when none are typed", () => {
  const f = form({
    instrumentId: "i1",
    settlement: "cash",
    accountId: "a1",
    portfolioId: "",
    quantity: "2",
    price: "10.5",
    fees: "",
    date,
  });
  expect(transactionRequest("buy", f, "en-GB")).toEqual({
    method: "POST",
    path: "/api/v1/transactions",
    body: {
      type: "buy",
      accountId: "a1",
      portfolioId: null,
      date,
      instrumentId: "i1",
      quantity: "2",
      price: "10.5",
      fees: null,
      amount: null,
      settlement: "cash",
    },
  });
});

test("a buy's quantity, price and fees are read in the user's number format", () => {
  const f = form({
    instrumentId: "i1",
    settlement: "cash",
    accountId: "a1",
    portfolioId: "",
    quantity: "0,5",
    price: "1.234,56",
    fees: "",
    date,
  });
  expect(transactionRequest("buy", f, "de-DE").body).toMatchObject({
    quantity: "0.5",
    price: "1234.56",
    fees: null,
  });
});

test("a buy and a sell send their typed total as the amount, on a create and on an edit, changed or not", () => {
  for (const type of ["buy", "sell"] as const) {
    const f = form({
      instrumentId: "i1",
      settlement: "cash",
      accountId: "a1",
      portfolioId: "",
      quantity: "3",
      price: "33.33333333",
      fees: "",
      total: " 100 ",
      currency: "EUR",
      date,
    });
    const want = { type, amount: { amount: "100", currency: "EUR" } };
    const created = transactionRequest(type, f, "en-GB");
    expect(created.method).toBe("POST");
    expect(created.body).toMatchObject(want);
    const edited = transactionRequest(type, f, "en-GB", row("t1", type));
    expect(edited.method).toBe("PATCH");
    expect(edited.body).toMatchObject(want);
  }
});

test("a buy and a sell read their typed total in the user's number format, and without one send no amount", () => {
  const f = (total: string) =>
    form({
      instrumentId: "i1",
      settlement: "external",
      accountId: "a1",
      portfolioId: "",
      quantity: "2",
      price: "10",
      fees: "",
      ...(total ? { total } : {}),
      currency: "EUR",
      date,
    });
  for (const type of ["buy", "sell"] as const) {
    expect(
      transactionRequest(type, f(" 1.234,5 "), "de-DE").body.amount,
    ).toEqual({
      amount: "1234.5",
      currency: "EUR",
    });
    expect(transactionRequest(type, f(""), "de-DE").body.amount).toBeNull();
  }
});

test("an edit of a sell sends every field to the row", () => {
  const f = form({
    instrumentId: "i1",
    settlement: "external",
    accountId: "a2",
    portfolioId: "p1",
    quantity: "1",
    price: "20",
    fees: "0.99",
    date,
  });
  expect(transactionRequest("sell", f, "en-GB", row("t1", "sell"))).toEqual({
    method: "PATCH",
    path: "/api/v1/transactions/t1",
    body: {
      type: "sell",
      accountId: "a2",
      portfolioId: "p1",
      date,
      instrumentId: "i1",
      quantity: "1",
      price: "20",
      fees: "0.99",
      amount: null,
      settlement: "external",
    },
  });
});

test("an edit can change a row's type, and an empty portfolio removes it", () => {
  const f = form({
    accountId: "a1",
    portfolioId: "",
    amount: "5",
    currency: "EUR",
    date,
  });
  expect(
    transactionRequest("withdrawal", f, "en-GB", row("t1", "deposit")),
  ).toEqual({
    method: "PATCH",
    path: "/api/v1/transactions/t1",
    body: {
      type: "withdrawal",
      accountId: "a1",
      portfolioId: null,
      date,
      ...noUnits,
      fees: null,
      amount: { amount: "5", currency: "EUR" },
      settlement: "cash",
    },
  });
});

test("a transfer of cash is created from one place to another, with no settlement", () => {
  const f = form({
    "from.accountId": "a1",
    "from.portfolioId": "p1",
    "to.accountId": "a2",
    "to.portfolioId": "",
    amount: "100",
    currency: "EUR",
    date,
  });
  expect(transactionRequest("transfer", f, "en-GB")).toEqual({
    method: "POST",
    path: "/api/v1/transfers",
    body: {
      from: { accountId: "a1", portfolioId: "p1" },
      to: { accountId: "a2", portfolioId: null },
      date,
      amount: { amount: "100", currency: "EUR" },
      toAmount: null,
      ...noUnits,
      settlement: null,
    },
  });
});

test("a transfer of units sends its units and no amount; a price of zero is kept", () => {
  const f = form({
    instrumentId: "i1",
    "from.accountId": "a1",
    "to.accountId": "a2",
    quantity: "3",
    price: "0",
    date,
  });
  expect(transactionRequest("units", f, "en-GB")).toEqual({
    method: "POST",
    path: "/api/v1/transfers",
    body: {
      from: { accountId: "a1", portfolioId: null },
      to: { accountId: "a2", portfolioId: null },
      date,
      amount: null,
      toAmount: null,
      instrumentId: "i1",
      quantity: "3",
      price: "0",
      settlement: null,
    },
  });
});

test("an edit of a transfer's incoming row changes its own side, the to side", () => {
  // The other side's fieldset is disabled, so the browser leaves it out.
  const f = form({
    "to.accountId": "a2",
    "to.portfolioId": "p2",
    amount: "50",
    currency: "EUR",
    date,
  });
  expect(
    transactionRequest("transfer", f, "en-GB", row("t2", "transferIn")),
  ).toEqual({
    method: "PATCH",
    path: "/api/v1/transactions/t2",
    body: {
      type: null,
      accountId: "a2",
      portfolioId: "p2",
      date,
      amount: { amount: "50", currency: "EUR" },
      ...noUnits,
      settlement: null,
    },
  });
});

test("an edit of a transfer of units' outgoing row changes the from side", () => {
  const f = form({
    instrumentId: "i1",
    "from.accountId": "a1",
    "from.portfolioId": "",
    quantity: "4",
    price: "",
    date,
  });
  expect(
    transactionRequest("units", f, "en-GB", row("t3", "transferOut")),
  ).toEqual({
    method: "PATCH",
    path: "/api/v1/transactions/t3",
    body: {
      type: null,
      accountId: "a1",
      portfolioId: null,
      date,
      amount: null,
      instrumentId: "i1",
      quantity: "4",
      price: null,
      settlement: null,
    },
  });
});

test("a buy and a sell of an instrument its plugin values send the amount as typed, in the instrument's currency", () => {
  for (const type of ["buy", "sell"] as const) {
    const f = form({
      instrumentId: "b1",
      settlement: "cash",
      accountId: "a1",
      portfolioId: "",
      quantity: "10",
      price: "100.35",
      fees: "",
      amount: " 1,003.50 ",
      date,
    });
    expect(
      transactionRequest(type, f, "en-GB", undefined, {
        currency: "HUF",
        stored: "",
      }).body,
    ).toMatchObject({
      type,
      instrumentId: "b1",
      quantity: "10",
      price: "100.35",
      amount: { amount: "1003.50", currency: "HUF" },
    });
  }
});

test("a transfer of units of an instrument its plugin values sends what the units are worth, and none left empty", () => {
  const f = (amount: string) =>
    form({
      instrumentId: "b1",
      "from.accountId": "a1",
      "to.accountId": "a2",
      quantity: "4",
      price: "101",
      amount,
      date,
    });
  const valued = { currency: "EUR", stored: "" };
  expect(
    transactionRequest("units", f("410.2"), "en-GB", undefined, valued),
  ).toEqual({
    method: "POST",
    path: "/api/v1/transfers",
    body: {
      from: { accountId: "a1", portfolioId: null },
      to: { accountId: "a2", portfolioId: null },
      date,
      amount: { amount: "410.2", currency: "EUR" },
      toAmount: null,
      instrumentId: "b1",
      quantity: "4",
      price: "101",
      settlement: null,
    },
  });
  const blank = transactionRequest("units", f(" "), "en-GB", undefined, valued);
  expect(blank.body.amount).toBeNull();
});

test("an edit of a row of an instrument its plugin values sends its amount only when it changed", () => {
  const f = (amount: string) =>
    form({
      instrumentId: "b1",
      accountId: "a1",
      "to.accountId": "a2",
      "to.portfolioId": "",
      quantity: "5",
      price: "101",
      settlement: "cash",
      amount,
      date,
    });
  const valued = { currency: "EUR", stored: "410.20" };
  const edit = (amount: string, type: "units" | "buy") =>
    transactionRequest(
      type,
      f(amount),
      "en-GB",
      row("t4", type === "units" ? "transferIn" : "buy"),
      valued,
    ).body.amount;
  expect(edit("410.20", "units")).toBeNull();
  expect(edit("410.20", "buy")).toBeNull();
  expect(edit("512.75", "units")).toEqual({
    amount: "512.75",
    currency: "EUR",
  });
  // An amount typed for an equity, whose amount the server computes, is never sent.
  const equity = transactionRequest(
    "units",
    f("1"),
    "en-GB",
    row("t4", "transferIn"),
  );
  expect(equity.body.amount).toBeNull();
});

test("only a create sends the idempotency key", () => {
  expect(idempotencyHeaders("POST", "k1")).toEqual({ "Idempotency-Key": "k1" });
  expect(idempotencyHeaders("PATCH", "k1")).toBeUndefined();
  const f = form({
    accountId: "a1",
    portfolioId: "",
    amount: " 1.5 ",
    currency: "EUR",
    date,
  });
  expect(transactionRequest("deposit", f, "en-GB").method).toBe("POST");
  expect(
    transactionRequest("deposit", f, "en-GB", row("t1", "deposit")).method,
  ).toBe("PATCH");
});

/** A type's form spec with what most types share, overridden by over. */
const spec = (over: Partial<FormSpec>): FormSpec => ({
  trade: false,
  moves: false,
  twoRows: false,
  valued: undefined,
  priceHint: undefined,
  valuedMissing: "field.amount.worth.missing",
  ...over,
});

test("a type's form spec: its sections and labels", () => {
  const bond = {
    id: "b1",
    currency: "EUR",
    valuedByPlugin: true,
  } as Instrument;
  const equity = { id: "e1", currency: "EUR" } as Instrument;
  const cases: [
    string,
    Transaction | undefined,
    Instrument | undefined,
    FormSpec,
  ][] = [
    ["deposit", undefined, undefined, spec({})],
    ["withdrawal", undefined, undefined, spec({})],
    ["fee", undefined, undefined, spec({})],
    ["income", undefined, undefined, spec({})],
    [
      "income",
      { type: "income", settlement: "cash" } as Transaction,
      undefined,
      spec({}),
    ],
    [
      "buy",
      undefined,
      undefined,
      spec({
        trade: true,
        moves: true,
        valuedMissing: "field.amount.paid.missing",
      }),
    ],
    [
      "buy",
      { type: "buy", settlement: "cash" } as Transaction,
      undefined,
      spec({
        trade: true,
        moves: true,
        valuedMissing: "field.amount.paid.missing",
      }),
    ],
    [
      "sell",
      undefined,
      undefined,
      spec({
        trade: true,
        moves: true,
        valuedMissing: "field.amount.received.missing",
      }),
    ],
    [
      "sell",
      { type: "buy", settlement: "external" } as Transaction,
      undefined,
      spec({
        trade: true,
        moves: true,
        valuedMissing: "field.amount.received.missing",
      }),
    ],
    [
      "units",
      undefined,
      equity,
      spec({
        moves: true,
        twoRows: true,
        priceHint: "field.price.units",
      }),
    ],
    [
      "units",
      undefined,
      bond,
      spec({
        moves: true,
        twoRows: true,
        valued: { currency: "EUR", stored: "" },
      }),
    ],
    [
      "buy",
      undefined,
      bond,
      spec({
        trade: true,
        moves: true,
        valued: { currency: "EUR", stored: "" },
        valuedMissing: "field.amount.paid.missing",
      }),
    ],
    [
      "sell",
      undefined,
      bond,
      spec({
        trade: true,
        moves: true,
        valued: { currency: "EUR", stored: "" },
        valuedMissing: "field.amount.received.missing",
      }),
    ],
    ["transfer", undefined, undefined, spec({ twoRows: true })],
  ];
  for (const [type, tx, chosen, want] of cases)
    expect([type, formSpec(type, tx, chosen)]).toEqual([type, want]);
});

test("the fields a type's form shows an error on: the whole map, by type", () => {
  const bond = {
    id: "b1",
    currency: "EUR",
    valuedByPlugin: true,
  } as Instrument;
  const equity = { id: "e1", currency: "EUR" } as Instrument;
  const common: Record<string, FieldMessage> = {
    settlement: "field.settlement.invalid",
    date: "field.date.invalid",
    instrumentId: "field.instrument.invalid",
    quantity: "field.quantity.invalid",
    price: "field.price.invalid",
    fees: "field.fees.invalid",
  };
  const amount: Record<string, FieldMessage> = {
    "amount.amount": "field.amount.positive",
    "amount.currency": "field.currency.invalid",
  };
  const place: Record<string, FieldMessage> = {
    accountId: "field.account.gone",
    portfolioId: "field.portfolio.gone",
  };
  expect(errorFields(formSpec("deposit", undefined, undefined), false)).toEqual(
    { ...common, ...amount, ...place },
  );
  // A buy's amount is the server's to compute: no amount field where there is none.
  expect(errorFields(formSpec("buy", undefined, equity), false)).toEqual({
    ...common,
    ...place,
  });
  // A buy of an instrument its plugin values has one, whose missing message names what was paid.
  expect(errorFields(formSpec("buy", undefined, bond), false)).toEqual({
    ...common,
    "amount.amount": "field.amount.zeroOrMore",
    "amount.currency": "field.amount.instrumentCurrency",
    amount: "field.amount.paid.missing",
    ...place,
  });
  // A transfer's sides: the same place names both, and neither side names a place of its own.
  expect(errorFields(formSpec("transfer", undefined, undefined), true)).toEqual(
    {
      ...common,
      ...amount,
      to: "transfer.sameSides",
      accountId: "transfer.sameSides",
    },
  );
  expect(
    errorFields(formSpec("transfer", undefined, undefined), false),
  ).toEqual({ ...common, ...amount });
});
