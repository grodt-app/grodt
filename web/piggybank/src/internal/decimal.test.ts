// @vitest-environment node
import { expect, test } from "vitest";
import { decimalExample, decimalPattern, decimalText } from "./decimal";

/** Whether pattern, the value of an HTML pattern attribute, accepts text whole. */
const accepts = (text: string, pattern: string) =>
  new RegExp(`^(?:${pattern})$`).test(text);

test("a decimal is written with the locale's decimal separator", () => {
  expect(decimalText("12.50", "en-GB")).toBe("12.50");
  expect(decimalText("12.50", "de-DE")).toBe("12,50");
  expect(decimalText("1.5", "hu-HU")).toBe("1,5");
});

test("the example writes 12.50 in the locale's number format", () => {
  const table: [locale: string, example: string][] = [
    ["en-GB", "12.50"],
    ["de-DE", "12,50"],
    ["hu-HU", "12,50"],
  ];
  for (const [locale, example] of table) {
    expect(decimalExample(locale)).toBe(example);
  }
});

test("the pattern accepts the decimals the locale writes", () => {
  expect(accepts("1234", decimalPattern("en-GB", 8))).toBe(true);
  expect(accepts("1,234.5", decimalPattern("en-GB", 8))).toBe(true);
  expect(accepts(".5", decimalPattern("en-GB", 8))).toBe(true);
  expect(accepts("1234,5", decimalPattern("de-DE", 8))).toBe(true);
  expect(accepts("1.234,5", decimalPattern("de-DE", 8))).toBe(true);
});

test("the pattern refuses what is not a decimal in the locale", () => {
  expect(accepts("", decimalPattern("en-GB", 8))).toBe(false);
  expect(accepts("abc", decimalPattern("en-GB", 8))).toBe(false);
  expect(accepts("-5", decimalPattern("en-GB", 8))).toBe(false);
  expect(accepts("1.234,5", decimalPattern("en-GB", 8))).toBe(false);
  expect(accepts("1.123456789", decimalPattern("en-GB", 8))).toBe(false);
});
