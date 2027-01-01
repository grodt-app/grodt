import type { Transaction } from "../api.gen";
import { sameDecimal, tradeAmount, tradePrice } from "../money";

/** How the big number of a buy or a sell is taken: as the total or as the price of one unit. */
export type TradeMode = "total" | "unit";

/** The stored figures of the row an edit starts from. */
export type TradeStored = {
  quantity: string;
  price: string;
  fees: string;
  amount: string;
};

/** What a trade's form has typed, read as exact decimal strings ("" for empty, null for not a number). */
export type TradeFiguresInput = {
  sell: boolean;
  mode: TradeMode;
  quantity: string | null;
  big: string | null;
  fees: string | null;
  minor: number;
  stored?: TradeStored;
};

/** The worked-out figures of a trade's form, and what keeps it from being recorded. */
export type TradeFigures = {
  price: string | null;
  total: string | null;
  quantityZero: boolean;
  feesTooHigh: boolean;
};

/** Whether d was read as a decimal: neither empty nor unreadable. */
const given = (d: string | null): d is string => d !== null && d !== "";

/** Whether two fees are equal, an empty fee being zero. */
function sameFees(a: string, b: string) {
  const x = a === "" ? "0" : a;
  const y = b === "" ? "0" : b;
  return sameDecimal(x, y);
}

/**
 * The worked-out price and total of a buy or a sell: in unit mode the big number is the price and the total comes
 * from tradeAmount; in total mode the big number is the total and the price comes from tradePrice, but an edit
 * whose total, quantity and fees are the stored ones keeps its stored price.
 */
export function tradeFigures({
  sell,
  mode,
  quantity,
  big,
  fees,
  minor,
  stored,
}: TradeFiguresInput): TradeFigures {
  const fee = fees === "" ? "0" : fees;
  const number = big === "" ? null : big;
  const quantityZero = quantity !== null && /^-?0+(?:\.0*)?$/.test(quantity);
  if (mode === "unit") {
    const price = number;
    const total =
      price !== null && quantity !== null && fee !== null
        ? tradeAmount(sell, quantity, price, fee, minor)
        : null;
    let feesTooHigh = false;
    if (sell && given(quantity) && given(price) && given(fees))
      feesTooHigh = tradeAmount(true, quantity, price, fees, minor) === null;
    return { price, total, quantityZero, feesTooHigh };
  }
  const total = number;
  let price: string | null = null;
  if (total !== null) {
    if (
      stored &&
      quantity !== null &&
      fee !== null &&
      sameDecimal(total, stored.amount) &&
      sameDecimal(quantity, stored.quantity) &&
      sameFees(fee, stored.fees)
    )
      price = stored.price === "" ? null : stored.price;
    else if (quantity !== null && fee !== null)
      price = tradePrice(sell, quantity, total, fee);
  }
  let feesTooHigh = false;
  if (!sell && given(quantity) && given(total) && given(fees))
    feesTooHigh = tradePrice(false, "1", total, fees) === null;
  return { price, total, quantityZero, feesTooHigh };
}

/**
 * How an edit of tx opens: "total" when its stored amount differs from what quantity × price ± fees gives, else
 * "unit"; a create opens in "total".
 */
export function tradeMode(tx: Transaction | undefined): TradeMode {
  if (!tx) return "total";
  // Compared exact, before the currency rounds it, so a typed total whose price was rounded still opens in total.
  const computed = tradeAmount(
    tx.type === "sell",
    tx.quantity ?? "",
    tx.price ?? "",
    tx.fees ?? "",
    16,
  );
  return computed === null || !sameDecimal(tx.amount.amount, computed)
    ? "total"
    : "unit";
}
