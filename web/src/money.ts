import { currencies, type Money } from "./api.gen";

/**
 * money in the locale's way, from its exact decimal string: with the currency's minor unit of decimals (forints
 * none, euros two), and more only when the amount has more that are not trailing zeros, as the server sends it.
 */
export function formatMoney({ amount, currency }: Money, locale?: string) {
  const minor = currencies[currency] ?? 2;
  const decimals = (amount.split(".")[1] ?? "").replace(/0+$/, "").length;
  return new Intl.NumberFormat(locale, {
    style: "currency",
    currency,
    minimumFractionDigits: minor,
    maximumFractionDigits: Math.max(minor, decimals),
    // Intl formats a decimal string exactly (ECMA-402 since 2023); ES2022's types only know numbers.
  }).format(amount as unknown as number);
}

/** A quantity of units, from its exact decimal string, in the locale's way, with every decimal it has. */
export function formatQuantity(quantity: string, locale?: string) {
  return new Intl.NumberFormat(locale, { maximumFractionDigits: 8 }).format(
    quantity as unknown as number,
  );
}

/** A ledger date, YYYY-MM-DD, in the locale's way, such as "Jan 2, 2026". */
export function formatDate(date: string, locale?: string) {
  return new Intl.DateTimeFormat(locale, {
    dateStyle: "medium",
    timeZone: "UTC",
  }).format(new Date(`${date}T00:00:00Z`));
}

/** Today in timeZone, as YYYY-MM-DD: the latest date a transaction may have. */
export const todayIn = (timeZone: string, now = new Date()) =>
  now.toLocaleDateString("sv-SE", { timeZone });

/** The decimal and group separators of locale's numbers, such as "," and "." in de-DE. */
const separators = (locale: string) => {
  const part = (n: number, type: string) =>
    new Intl.NumberFormat(locale).formatToParts(n).find((p) => p.type === type)
      ?.value ?? "";
  return { decimal: part(1.5, "decimal"), group: part(12345, "group") };
};

/**
 * typed, a decimal as the user typed it in locale's number format, as an exact decimal string with a point, such as
 * "1234.5" from "1.234,5" in de-DE; null when it is not one, or has more than 8 decimals. Spaces are left out, as
 * groups are written with them in some locales; the group separator may separate groups of three digits of the
 * whole part; a point is a decimal point where groups are spaces, as nothing else can be meant. A minus may lead.
 */
export function readDecimal(typed: string, locale: string): string | null {
  const { decimal, group } = separators(locale);
  let s = typed.replace(/[\s  ]/g, "").replace(/^−/, "-");
  const sign = s.startsWith("-") ? "-" : "";
  s = s.slice(sign.length);
  const point = decimal === "," && !/[.,]/.test(group) && !s.includes(",");
  const [whole, fraction, more] = s.split(point ? "." : decimal);
  if (more !== undefined) return null;
  const grouped =
    /[.,]/.test(group) &&
    new RegExp(`^\\d{1,3}(\\${group}\\d{3})+$`).test(whole);
  const digits = grouped ? whole.split(group).join("") : whole;
  if (
    !/^\d*$/.test(digits) ||
    (fraction !== undefined && !/^\d{1,8}$/.test(fraction)) ||
    (digits === "" && fraction === undefined)
  )
    return null;
  const w = digits.replace(/^0+(?=\d)/, "") || "0";
  return `${sign}${w}${fraction === undefined ? "" : `.${fraction}`}`;
}

/** Whether a and b, exact decimal strings, are the same number: equal once a fraction's trailing zeros, and a trailing point, go. */
export function sameDecimal(a: string, b: string): boolean {
  const trimmed = (d: string) =>
    d.replace(/(\.\d*?)0+$/, "$1").replace(/\.$/, "");
  return trimmed(a) === trimmed(b);
}

/** A decimal string the API takes: digits, then at most 8 decimals. */
const decimal = /^\d+(\.\d{1,8})?$/;

/** d, a decimal string with an optional sign and at most scale decimals, as a whole number of 10^-scale. */
const scaled = (d: string, scale: number) => {
  const [whole, fraction = ""] = d.replace(/^-/, "").split(".");
  const n = BigInt(whole + fraction.padEnd(scale, "0"));
  return d.startsWith("-") ? -n : n;
};

/** n, a whole number of 10^-scale, as a decimal string with scale decimals. */
const unscaled = (n: bigint, scale: number) => {
  const digits = (n < 0n ? -n : n).toString().padStart(scale + 1, "0");
  const sign = n < 0n ? "-" : "";
  return scale
    ? `${sign}${digits.slice(0, -scale)}.${digits.slice(-scale)}`
    : `${sign}${digits}`;
};

/**
 * The amount the server gives a buy, a sell or a transfer of units, from decimal strings as typed and normalised:
 * quantity × price, plus fees for a buy and minus them for a sell (fees "" for none), rounded half away from zero to
 * minor decimals. Exact, in whole numbers. null while a value is not a decimal, or when the fees exceed the sale.
 */
export function tradeAmount(
  sell: boolean,
  quantity: string,
  price: string,
  fees: string,
  minor: number,
): string | null {
  if (![quantity, price, fees || "0"].every((d) => decimal.test(d)))
    return null;
  const fee = scaled(fees || "0", 16);
  const exact = scaled(quantity, 8) * scaled(price, 8) + (sell ? -fee : fee);
  if (exact < 0n) return null;
  const unit = 10n ** BigInt(16 - minor);
  return unscaled((exact + unit / 2n) / unit, minor);
}

/**
 * The unit price of a trade from its typed total and fees, as a decimal string: (total − fees) ÷ quantity for a buy and
 * (total + fees) ÷ quantity for a sell, rounded half away from zero to 8 decimals, trailing zeros dropped. Exact, in
 * whole numbers. null while a value is not a decimal, the quantity is zero, or the price would be negative.
 */
export function tradePrice(
  sell: boolean,
  quantity: string,
  total: string,
  fees: string,
): string | null {
  if (![quantity, total, fees || "0"].every((d) => decimal.test(d)))
    return null;
  const q = scaled(quantity, 8);
  if (q === 0n) return null;
  const fee = scaled(fees || "0", 8);
  const net = scaled(total, 8) + (sell ? fee : -fee);
  if (net < 0n) return null;
  const price = (net * 10n ** 8n + q / 2n) / q;
  return unscaled(price, 8).replace(/\.?0+$/, "");
}
