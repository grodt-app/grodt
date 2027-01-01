import { currencies } from "./api.gen";

const currencyNames = new Intl.DisplayNames([], { type: "currency" });

/** The name of a currency code in the browser's language, such as "Euro". */
export const currencyName = (code: string) => currencyNames.of(code) ?? code;

/** The options of a currency select: every supported currency, such as "EUR · Euro". */
export const currencyOptions = Object.keys(currencies).map(
  (c): [string, string] => [c, `${c} · ${currencyName(c)}`],
);
