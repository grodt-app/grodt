import type {
  BatchItem,
  Money,
  Transaction,
  TransactionBatch,
  TransactionUpdate,
} from "../api.gen";
import { currencies } from "../api.gen";
import { t } from "../messages";
import { readDecimal, sameDecimal } from "../money";

/** Whether tx is a row of an exchange: a transfer of cash whose counterpart is in another currency. */
export function isExchange(tx: Transaction): boolean {
  return (
    (tx.type === "transferIn" || tx.type === "transferOut") &&
    !!tx.counterpart &&
    !tx.instrumentId &&
    tx.counterpart.amount.currency !== tx.amount.currency
  );
}

/** What the exchange form has typed, its currencies and places, kept above its fields. */
export type ExchangeDraft = {
  paid: string;
  paidCurrency: string;
  got: string;
  gotCurrency: string;
  fee: string;
  fromAccountId: string;
  toAccountId: string;
};

/** One side of an exchange: its row's id, account and amount. */
export type ExchangeRow = {
  id: string;
  accountId: string;
  amount: Money;
};

/** The out and in sides of a transaction and its counterpart. */
export type ExchangeSides = { out: ExchangeRow; in: ExchangeRow };

/** tx and its counterpart as the exchange's out row and in row; undefined when tx has no counterpart. */
export function exchangeSides(tx: Transaction): ExchangeSides | undefined {
  const counterpart = tx.counterpart;
  if (!counterpart) return undefined;
  const own = { id: tx.id, accountId: tx.accountId, amount: tx.amount };
  const other = {
    id: counterpart.id,
    accountId: counterpart.accountId,
    amount: counterpart.amount,
  };
  return tx.type === "transferOut"
    ? { out: own, in: other }
    : { out: other, in: own };
}

/** The other currency the exchange form starts with: EUR for HUF, otherwise the first that differs from paid. */
export function otherCurrency(paid: string): string {
  if (paid === "HUF") return "EUR";
  return Object.keys(currencies).find((currency) => currency !== paid) ?? "";
}

/** Whether both sides of an exchange are in the same currency. */
export function sameCurrency(
  paidCurrency: string,
  gotCurrency: string,
): boolean {
  return paidCurrency === gotCurrency;
}

/** text typed in locale as an exact decimal string; "" when empty or not a decimal in that locale. */
export function readExchangeAmount(text: string, locale: string): string {
  const raw = text.trim();
  return raw === "" ? "" : (readDecimal(raw, locale) ?? "");
}

const decimal = /^\d+(?:\.\d+)?$/;

/** Whether d, an exact decimal string, is above zero, compared as text. */
const positive = (d: string) => decimal.test(d) && /[1-9]/.test(d);

/** d, an exact decimal string of at most 8 decimals, as a whole number of 10^-scale. */
const scaled = (d: string, scale: number) => {
  const [whole, fraction = ""] = d.split(".");
  return BigInt(whole + fraction.padEnd(scale, "0"));
};

/** n, a whole number of 10^-scale, as an exact decimal string with scale decimals. */
const unscaled = (n: bigint, scale: number) => {
  const digits = n.toString().padStart(scale + 1, "0");
  return scale ? `${digits.slice(0, -scale)}.${digits.slice(-scale)}` : digits;
};

/**
 * The exchange's rate line, such as "1 EUR = 399.52 HUF", when both amounts are above zero: paid ÷ got, exact and
 * rounded half away from zero to two decimals, in the user's locale.
 */
export function exchangeRateLine(
  paid: string,
  paidCurrency: string,
  received: string,
  receivedCurrency: string,
  locale: string,
): string | undefined {
  if (
    sameCurrency(paidCurrency, receivedCurrency) ||
    !positive(paid) ||
    !positive(received)
  )
    return undefined;
  const p = scaled(paid, 8);
  const g = scaled(received, 8);
  // paid ÷ received to hundredths, rounded half away from zero.
  const hundredths = (2n * p * 100n + g) / (2n * g);
  const rate = new Intl.NumberFormat(locale, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(unscaled(hundredths, 2) as unknown as number);
  return t("exchange.rate", {
    received: receivedCurrency,
    rate,
    paid: paidCurrency,
  });
}

/**
 * The batch a create of an exchange sends: item 0 the transfer from the From account to the To account, in the one
 * portfolio, with what was paid and what was got; item 1 a fee in the paid currency, when one is typed.
 */
export function exchangeBatch(
  draft: ExchangeDraft,
  portfolioId: string,
  date: string,
  locale: string,
): TransactionBatch {
  const portfolio = portfolioId || null;
  const items: BatchItem[] = [
    {
      transaction: null,
      transfer: {
        from: { accountId: draft.fromAccountId, portfolioId: portfolio },
        to: { accountId: draft.toAccountId, portfolioId: portfolio },
        date,
        amount: {
          amount: readExchangeAmount(draft.paid, locale),
          currency: draft.paidCurrency,
        },
        toAmount: {
          amount: readExchangeAmount(draft.got, locale),
          currency: draft.gotCurrency,
        },
        instrumentId: null,
        quantity: null,
        price: null,
        settlement: null,
      },
    },
  ];
  if (draft.fee.trim() !== "")
    items.push({
      transaction: {
        type: "fee",
        accountId: draft.fromAccountId,
        portfolioId: portfolio,
        date,
        instrumentId: null,
        quantity: null,
        price: null,
        fees: null,
        amount: {
          amount: readExchangeAmount(draft.fee, locale),
          currency: draft.paidCurrency,
        },
        settlement: "cash",
      },
      transfer: null,
    });
  return { items };
}

/** Which row of an exchange an edit's PATCH was sent for. */
export type ExchangeSide = "out" | "in";

/**
 * The exchange form field a refusal's request field names: the transfer's amount is You paid, its toAmount is You
 * got, the fee row's amount is Fee, and any other field of the transfer is the form field of the same name. A bare
 * field of an edit's PATCH is the form field of the side that was PATCHed.
 */
export function exchangeField(
  path: string,
  side: ExchangeSide = "out",
): string | undefined {
  if (path.startsWith("items.0.transfer.amount."))
    return path.endsWith(".currency") ? "amount.currency" : "amount.amount";
  if (path.startsWith("items.0.transfer.toAmount."))
    return path.endsWith(".currency") ? "got.currency" : "got.amount";
  if (path.startsWith("items.0.transfer."))
    return path.slice("items.0.transfer.".length);
  if (path.startsWith("items.1.transaction.amount.")) return "fee";
  if (path.startsWith("items.1.transaction."))
    return path.slice("items.1.transaction.".length);
  // items.0 and items.1 are a shortfall's placeholders, not form fields.
  if (path === "items.0" || path === "items.1") return undefined;
  switch (path) {
    case "date":
    case "portfolioId":
    case "toAccountId":
    case "got.amount":
    case "got.currency":
      return path;
    case "accountId":
      return side === "in" ? "toAccountId" : "accountId";
    case "amount.amount":
      return side === "in" ? "got.amount" : "amount.amount";
    case "amount.currency":
      return side === "in" ? "got.currency" : "amount.currency";
    default:
      return undefined;
  }
}

/** A refusal's fields keyed by the exchange form field each shows on, ignoring any the form does not show. */
export function exchangeFields(
  fields: Record<string, string> | null | undefined,
  side: ExchangeSide = "out",
): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [path, message] of Object.entries(fields ?? {})) {
    const field = exchangeField(path, side);
    if (field && !(field in out)) out[field] = message;
  }
  return out;
}

/** The rows an edit of an exchange starts from: the out row's and the in row's id, account and amount. */
export type ExchangeOriginal = {
  date: string;
  out: ExchangeRow;
  in: ExchangeRow;
};

/** What an edit of an exchange has typed: its date, the out row's account and paid amount, the in row's account and got amount. */
export type ExchangeEdited = {
  date: string;
  out: { accountId: string; amount: Money };
  in: { accountId: string; amount: Money };
};

/** One PATCH an edit of an exchange sends. */
export type ExchangePatch = {
  side: ExchangeSide;
  method: "PATCH";
  path: string;
  body: Partial<TransactionUpdate>;
};

/**
 * The PATCH requests an edit of an exchange sends: the out row first with the date, account and amount that changed,
 * then the in row with the account and amount that changed; rows with nothing changed send none.
 */
export function exchangePatches(
  original: ExchangeOriginal,
  edited: ExchangeEdited,
): ExchangePatch[] {
  const sameMoney = (a: Money, b: Money) =>
    a.currency === b.currency && sameDecimal(a.amount, b.amount);
  const patches: ExchangePatch[] = [];
  const out: Partial<TransactionUpdate> = {};
  if (edited.date !== original.date) out.date = edited.date;
  if (edited.out.accountId !== original.out.accountId)
    out.accountId = edited.out.accountId;
  if (!sameMoney(edited.out.amount, original.out.amount))
    out.amount = edited.out.amount;
  if (Object.keys(out).length > 0)
    patches.push({
      side: "out",
      method: "PATCH",
      path: `/api/v1/transactions/${original.out.id}`,
      body: out,
    });
  const inn: Partial<TransactionUpdate> = {};
  if (edited.in.accountId !== original.in.accountId)
    inn.accountId = edited.in.accountId;
  if (!sameMoney(edited.in.amount, original.in.amount))
    inn.amount = edited.in.amount;
  if (Object.keys(inn).length > 0)
    patches.push({
      side: "in",
      method: "PATCH",
      path: `/api/v1/transactions/${original.in.id}`,
      body: inn,
    });
  return patches;
}
