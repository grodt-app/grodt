import { decimalPattern, decimalText } from "@grodt/piggybank";
import { expect, test } from "vitest";
import {
  formatDate,
  formatMoney,
  readDecimal,
  sameDecimal,
  todayIn,
  tradeAmount,
  tradePrice,
} from "./money";

const decimalCases: [locale: string, typed: string, want: string | null][] = [
  ["en-GB", "1234.5", "1234.5"],
  ["en-GB", "1,234.5", "1234.5"],
  ["en-GB", "1,234,567.891", "1234567.891"],
  ["en-GB", "  42 ", "42"],
  ["en-GB", "1 234.50", "1234.50"],
  ["en-GB", ".5", "0.5"],
  ["en-GB", "007", "7"],
  ["en-GB", "-3.5", "-3.5"],
  ["en-GB", "−3.5", "-3.5"],
  ["en-GB", "0.12345678", "0.12345678"],
  ["en-GB", "0.123456789", null], // the ledger keeps 8 decimals
  ["en-GB", "12,50", null], // a group of two is not a group: a decimal comma, which en-GB does not write
  ["en-GB", "1,2345", null],
  ["en-GB", "1.2.3", null],
  ["en-GB", "5.", null],
  ["en-GB", "", null],
  ["en-GB", "abc", null],
  ["en-GB", "1e3", null],
  ["en-US", "1,000", "1000"],
  ["de-DE", "1.234,5", "1234.5"],
  ["de-DE", "12,50", "12.50"],
  ["de-DE", "1234", "1234"],
  ["de-DE", "12.50", null], // a group of two: not a German decimal point
  ["hu-HU", "1 234,5", "1234.5"],
  ["hu-HU", "1 234,5", "1234.5"],
  ["hu-HU", "12,5", "12.5"],
  ["hu-HU", "1234.5", "1234.5"], // groups are spaces, so a point can only be a decimal point
  ["hu-HU", "1.234,5", null],
  ["fr-FR", "1 234,5", "1234.5"],
  ["fr-FR", "99,995", "99.995"],
];

test("a decimal typed in the user's number format is read as an exact decimal string, or null", () => {
  for (const [locale, typed, want] of decimalCases)
    expect([locale, typed, readDecimal(typed, locale)]).toEqual([
      locale,
      typed,
      want,
    ]);
});

test("a decimal's pattern accepts exactly what readDecimal reads, within its decimals", () => {
  const more: [locale: string, typed: string][] = [
    ["en-GB", "12.123456789"],
    ["de-DE", "0,12345"],
    ["hu-HU", "0.12345"],
  ];
  for (const [locale, typed] of [...decimalCases, ...more])
    for (const decimals of [8, 4]) {
      const r = readDecimal(typed, locale);
      const read =
        r !== null &&
        !r.startsWith("-") &&
        (r.split(".")[1] ?? "").length <= decimals;
      const pattern = new RegExp(
        `^(?:${decimalPattern(locale, decimals)})$`,
        "v",
      );
      expect(
        pattern.test(typed),
        `${locale} "${typed}" with ${decimals} decimals`,
      ).toBe(read);
    }
});

test("two exact decimals are equal once trailing zeros go", () => {
  expect(sameDecimal("0.6", "0.60")).toBe(true);
  expect(sameDecimal("1", "1.0000")).toBe(true);
  expect(sameDecimal("0", "0.0")).toBe(true);
  expect(sameDecimal("0.6", "0.65")).toBe(false);
  expect(sameDecimal("10", "1")).toBe(false);
  expect(sameDecimal("100", "1")).toBe(false);
});

test("a decimal is shown for typing in the user's number format, without groups, and read back as it was", () => {
  expect(decimalText("1234.5", "de-DE")).toBe("1234,5");
  expect(decimalText("1234.5", "en-GB")).toBe("1234.5");
  expect(decimalText("-0.125", "hu-HU")).toBe("-0,125");
  for (const locale of ["en-GB", "en-US", "fr-FR", "de-DE", "hu-HU"])
    for (const d of ["100", "95.5", "0.00000001", "1234567.89"])
      expect(readDecimal(decimalText(d, locale), locale)).toBe(d);
});

test("money has the currency's minor unit, and every digit of the amount", () => {
  const f = (amount: string, currency: string) =>
    formatMoney({ amount, currency }, "en-US");
  expect(f("1234.50", "EUR")).toBe("€1,234.50");
  expect(f("1234.5", "EUR")).toBe("€1,234.50");
  expect(f("0", "EUR")).toBe("€0.00");
  expect(f("1000", "HUF")).toBe("HUF\u00a01,000");
  expect(f("1000.00", "HUF")).toBe("HUF\u00a01,000");
  expect(f("0.12345678", "USD")).toBe("$0.12345678");
  // More digits than a binary floating-point number holds.
  expect(f("99999999999999999999.12345678", "USD")).toBe(
    "$99,999,999,999,999,999,999.12345678",
  );
  expect(f("0.30", "EUR")).toBe("€0.30");
  expect(f("-12.3", "EUR")).toBe("-€12.30");
});

test("a ledger date is the same day in every time zone", () => {
  expect(formatDate("2026-01-02", "en-US")).toBe("Jan 2, 2026");
  expect(formatDate("2025-12-31", "en-US")).toBe("Dec 31, 2025");
});

test("today is the date in the user's time zone", () => {
  const now = new Date("2026-11-20T23:30:00Z");
  expect(todayIn("Europe/Budapest", now)).toBe("2026-11-21");
  expect(todayIn("America/New_York", now)).toBe("2026-11-20");
});

test("a trade's amount follows the server's rule: quantity × price ± fees, rounded half away from zero", () => {
  expect(tradeAmount(false, "3", "120.5", "1.5", 2)).toBe("363.00");
  expect(tradeAmount(true, "2", "130", "", 2)).toBe("260.00");
  expect(tradeAmount(true, "2", "130", "0.5", 2)).toBe("259.50");
  // Half a cent rounds away from zero; less than half rounds down.
  expect(tradeAmount(false, "1", "0.005", "", 2)).toBe("0.01");
  expect(tradeAmount(false, "1", "0.00499999", "", 2)).toBe("0.00");
  expect(tradeAmount(false, "0.12345678", "0.12345678", "", 2)).toBe("0.02");
  expect(tradeAmount(false, "3", "100.5", "", 0)).toBe("302");
  expect(tradeAmount(false, "1", "1", "", 3)).toBe("1.000");
  // More digits than a binary floating-point number holds.
  expect(tradeAmount(false, "12345678901234567", "1.00000001", "", 2)).toBe(
    "12345679024691356.01",
  );
  // Not a decimal yet, or fees above what the sale brings in.
  expect(tradeAmount(false, "", "1", "", 2)).toBeNull();
  expect(tradeAmount(false, "1.", "1", "", 2)).toBeNull();
  expect(tradeAmount(false, "1", "1", "x", 2)).toBeNull();
  expect(tradeAmount(true, "1", "1", "2", 2)).toBeNull();
});

test("a trade's unit price follows the server's rule: (total ∓ fees) ÷ quantity, rounded half away from zero", () => {
  const cases: [
    sell: boolean,
    quantity: string,
    total: string,
    fees: string,
    want: string | null,
  ][] = [
    [false, "10", "1126.50", "1.50", "112.5"],
    [true, "2", "240", "1", "120.5"],
    [false, "3", "100", "", "33.33333333"],
    [false, "3", "200", "", "66.66666667"],
    [false, "10.00", "100.00", "0", "10"],
    [false, "1", "5", "5", "0"],
    [false, "1", "5", "5.01", null],
    [true, "1", "0", "1", "1"],
    [false, "0", "5", "", null],
    [false, "0.00000001", "1", "", "100000000"],
    [false, "100000000", "0.01", "", "0"],
    [false, "", "5", "", null],
    [false, "1", "", "", null],
    [false, "1", "5", "x", null],
  ];
  for (const [sell, quantity, total, fees, want] of cases)
    expect([
      sell,
      quantity,
      total,
      fees,
      tradePrice(sell, quantity, total, fees),
    ]).toEqual([sell, quantity, total, fees, want]);
});
