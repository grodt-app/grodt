import { expect, test } from "vitest";
import { currencies } from "./api.gen";
import { currencyName, currencyOptions } from "./currency";

test("a currency code gets its browser name, and an unknown one stays its code", () => {
  expect(currencyName("EUR")).toBe("Euro");
  expect(currencyName("ZZZ")).toBe("ZZZ");
});

test("the options are every supported currency, each its code and name", () => {
  expect(currencyOptions).toHaveLength(Object.keys(currencies).length);
  expect(currencyOptions).toContainEqual(["EUR", "EUR · Euro"]);
});
