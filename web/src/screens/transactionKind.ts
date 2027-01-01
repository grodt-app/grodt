import type {
  Instrument,
  Transaction,
  TransactionCreate,
  TransactionUpdate,
  TransferCreate,
} from "../api.gen";
import type { FieldMessage } from "../formErrors";
import type { MessageKey } from "../messages";
import { readDecimal } from "../money";
import type { Type } from "./transactionTypes";

/** What a type's form does: a trade moves units of an instrument, and a transfer or units takes two rows. */
export function kindOf(type: string): {
  trade: boolean;
  moves: boolean;
  twoRows: boolean;
} {
  const trade = type === "buy" || type === "sell";
  return {
    trade,
    moves: trade || type === "units",
    twoRows: type === "transfer" || type === "units" || type === "exchange",
  };
}

/**
 * The currency of the units a plugin values, and the amount the row edited stored ("" for another instrument's, which
 * is another amount): units of a bond, say, carry the amount typed.
 */
export function valuedBy(
  moves: boolean,
  chosen: Instrument | undefined,
  tx: Transaction | undefined,
): { currency: string; stored: string } | undefined {
  return moves && chosen?.valuedByPlugin
    ? {
        currency: chosen.currency,
        stored: tx?.instrumentId === chosen.id ? tx.amount.amount : "",
      }
    : undefined;
}

/** A form field's text, "" when the form leaves it out: never the word "null". */
export const text = (f: FormData, name: string) => String(f.get(name) ?? "");

/**
 * The request a submitted transaction form f of type sends: a create of one row, an edit of one (transaction, when
 * given), a create of a transfer, or an edit of the side of a transfer that transaction is. A POST also sends the
 * form's Idempotency-Key. valued, for units of an instrument its plugin values, is that instrument's currency and the
 * amount the form's amount field started with ("" for none): such units send the amount typed, in that currency, unless
 * it is empty or, on an edit, unchanged, when the server keeps the row's.
 */
export function transactionRequest(
  type: Type,
  f: FormData,
  locale: string,
  tx?: Transaction,
  valued?: { currency: string; stored: string },
): {
  method: "POST" | "PATCH";
  path: string;
  body: TransactionCreate | TransactionUpdate | TransferCreate;
} {
  const { trade, moves, twoRows } = kindOf(type);
  const read = (name: string) => {
    const raw = text(f, name).trim();
    return raw ? (readDecimal(raw, locale) ?? raw) : "";
  };
  const amountText = text(f, "amount").trim();
  const typed = amountText
    ? (readDecimal(amountText, locale) ?? amountText)
    : "";
  const amount = !moves
    ? { amount: typed, currency: text(f, "currency") }
    : valued
      ? typed && typed !== valued.stored
        ? { amount: typed, currency: valued.currency }
        : null
      : trade && f.get("total") !== null
        ? { amount: read("total"), currency: text(f, "currency") }
        : null;
  const decimal = (name: string) => {
    if (!moves) return null;
    const raw = text(f, name).trim();
    return raw ? (readDecimal(raw, locale) ?? raw) : null;
  };
  const units = {
    instrumentId: moves ? text(f, "instrumentId") : null,
    quantity: decimal("quantity"),
    price: decimal("price"),
  };
  const date = text(f, "date");
  const place = (prefix: string) => ({
    accountId: text(f, `${prefix}accountId`),
    portfolioId: f.get(`${prefix}portfolioId`)
      ? text(f, `${prefix}portfolioId`)
      : null,
  });
  if (twoRows && tx) {
    // The side of a transfer that an edit changes: its own row's. The pair shares the rest.
    const own = tx.type === "transferIn" ? "to" : "from";
    const body: TransactionUpdate = {
      type: null,
      ...place(`${own}.`),
      date,
      amount,
      ...units,
      settlement: null,
    };
    return { method: "PATCH", path: `/api/v1/transactions/${tx.id}`, body };
  }
  if (twoRows) {
    const body: TransferCreate = {
      from: place("from."),
      to: place("to."),
      date,
      amount,
      toAmount: null,
      ...units,
      settlement: null,
    };
    return { method: "POST", path: "/api/v1/transfers", body };
  }
  // An amount is sent for an instrument its plugin values, and for a buy or sell typed as a total; a trade typed per
  // unit sends none, and the server computes it.
  const body: TransactionCreate = {
    type,
    ...place(""),
    date,
    ...units,
    fees: trade ? decimal("fees") : null,
    amount,
    // Only an income, a buy and a sell ask; the others always settle in cash.
    settlement: type === "income" || trade ? text(f, "settlement") : "cash",
  };
  // An edit sends every field: a null portfolio removes it.
  return tx
    ? { method: "PATCH", path: `/api/v1/transactions/${tx.id}`, body }
    : { method: "POST", path: "/api/v1/transactions", body };
}

/**
 * The headers of a transaction's request: only a create (POST) sends the form's idempotency key, so that a double
 * submit or a retry records one transaction.
 */
export const idempotencyHeaders = (method: string, key: string) =>
  method === "POST" ? { "Idempotency-Key": key } : undefined;

/** What a type's form shows, and the labels it gives them, from its type, the row and the instrument. */
export type FormSpec = {
  trade: boolean;
  moves: boolean;
  twoRows: boolean;
  valued: { currency: string; stored: string } | undefined;
  priceHint: MessageKey | undefined;
  valuedMissing: MessageKey;
};

/** A type's form, from type, the transaction an edit starts from (none for a create) and the instrument chosen. */
export function formSpec(
  type: string,
  tx: Transaction | undefined,
  chosen: Instrument | undefined,
): FormSpec {
  const { trade, moves, twoRows } = kindOf(type);
  const valued = valuedBy(moves, chosen, tx);
  return {
    trade,
    moves,
    twoRows,
    valued,
    priceHint: type === "units" && !valued ? "field.price.units" : undefined,
    valuedMissing:
      type === "buy"
        ? "field.amount.paid.missing"
        : type === "sell"
          ? "field.amount.received.missing"
          : "field.amount.worth.missing",
  };
}

/** The message each field of a type's form shows for a refused request, by the name the server gives it. */
export function errorFields(
  spec: FormSpec,
  sameSides: boolean,
): Record<string, FieldMessage> {
  return {
    settlement: "field.settlement.invalid",
    // Units have an amount field only of an instrument its plugin values, which a missing amount names.
    ...(!spec.moves || spec.valued
      ? {
          "amount.amount": spec.valued
            ? "field.amount.zeroOrMore"
            : "field.amount.positive",
          "amount.currency": spec.valued
            ? "field.amount.instrumentCurrency"
            : "field.currency.invalid",
        }
      : {}),
    ...(spec.valued ? { amount: spec.valuedMissing } : {}),
    date: "field.date.invalid",
    instrumentId: "field.instrument.invalid",
    quantity: "field.quantity.invalid",
    price: "field.price.invalid",
    fees: "field.fees.invalid",
    ...(spec.twoRows
      ? // The side sameSides names: only so that the alert stays silent, as today's list did.
        sameSides
        ? { to: "transfer.sameSides", accountId: "transfer.sameSides" }
        : {}
      : {
          accountId: "field.account.gone",
          portfolioId: "field.portfolio.gone",
        }),
  };
}
