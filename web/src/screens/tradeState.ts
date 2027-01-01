import { decimalText } from "@grodt/piggybank";
import type { Account, Transaction } from "../api.gen";
import type { TradeMode } from "./tradeFigures";
import { tradeMode } from "./tradeFigures";

/** What the user has typed into a form that has pages above it, kept there across pages. */
export type TradeState = {
  quantity: string;
  fees: string;
  /** The big number: the total, the unit price, or a plugin-valued instrument's amount. */
  big: string;
  /** A plugin-valued instrument's row for its unit price, or a transfer of units' unit price. */
  price: string;
  /** A plugin-valued transfer of units' worth. */
  amount: string;
  mode: TradeMode;
  /** Empty on a create until a day is picked, when today is used. */
  date: string;
  place: { accountId: string; portfolioId: string };
  cashOn: boolean;
};

/** A sale a create opens on: the instrument, its quantity and its day. */
export type TradeSale = {
  instrumentId: string;
  quantity: string;
  date: string;
};

/** The form's first state: an edit's row, or an empty create; a sale fills its quantity and day. */
export function initialTradeState({
  transaction: tx,
  type,
  account,
  portfolioId,
  locale,
  valued,
  sale,
}: {
  transaction?: Transaction;
  type: string | null;
  account: Account;
  portfolioId?: string;
  locale: string;
  valued: boolean;
  sale?: TradeSale;
}): TradeState {
  const trade = type === "buy" || type === "sell";
  const units = type === "units";
  const mode = tx && trade && !valued ? tradeMode(tx) : "total";
  const big =
    tx && trade
      ? decimalText(
          valued
            ? tx.amount.amount
            : mode === "total"
              ? tx.amount.amount
              : (tx.price ?? ""),
          locale,
        )
      : "";
  const fromSale = tx ? undefined : sale;
  return {
    quantity: decimalText(fromSale?.quantity ?? tx?.quantity ?? "", locale),
    fees: decimalText(tx?.fees ?? "", locale),
    big,
    price: decimalText(tx?.price ?? "", locale),
    amount: units && valued && tx ? decimalText(tx.amount.amount, locale) : "",
    mode,
    date: tx?.date ?? fromSale?.date ?? "",
    place: {
      accountId: tx?.accountId ?? account.id,
      portfolioId: (tx ? tx.portfolioId : portfolioId) ?? "",
    },
    cashOn: !!tx && tx.type === type && tx.settlement === "cash",
  };
}

/** The amounts cleared, as when another instrument is picked. */
export function clearedAmounts(state: TradeState): TradeState {
  return {
    ...state,
    quantity: "",
    fees: "",
    big: "",
    price: "",
    amount: "",
    mode: "total",
  };
}
