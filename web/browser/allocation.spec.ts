import { execFileSync } from "node:child_process";
import { expect, test } from "@playwright/test";
import type { Account, Brokerage, Portfolio } from "../src/api.gen";
import { logIn } from "./session";

test.beforeEach(({ page }) => logIn(page.request));

test("a portfolio's allocation shows a donut and its legend, by instrument and by asset class", async ({
  page,
}) => {
  const instrument = (symbol: string, name: string) =>
    execFileSync(
      process.env.GRODT_BIN ?? "",
      ["create-instrument", "equity", symbol, "XETR", "EUR", name],
      { encoding: "utf8" },
    ).trim();
  const post = async <T>(path: string, data: object): Promise<T> => {
    const response = await page.request.post(path, { data });
    expect(response.status()).toBe(201);
    return response.json();
  };
  const b = await post<Brokerage>("/api/v1/brokerages", { name: "Lynx" });
  const a = await post<Account>("/api/v1/accounts", {
    name: "Trading",
    brokerageId: b.id,
    currency: "EUR",
  });
  const p = await post<Portfolio>("/api/v1/portfolios", {
    name: "Core",
    currency: "EUR",
  });
  const place = { accountId: a.id, portfolioId: p.id, date: "2026-11-02" };
  await post("/api/v1/transactions", {
    ...place,
    type: "deposit",
    amount: { amount: "1000", currency: "EUR" },
  });
  const fund = instrument("MIX", "Mixed Fund");
  for (const [id, price] of [
    [fund, "600"],
    [instrument("VWCE", "Vanguard All-World"), "300"],
  ])
    await post("/api/v1/transactions", {
      ...place,
      type: "buy",
      instrumentId: id,
      quantity: "1",
      price,
      settlement: "cash",
    });
  const patch = await page.request.patch(`/api/v1/instruments/${fund}`, {
    data: { stockShare: "0.5" },
  });
  expect(patch.status()).toBe(200);

  await page.goto(`/portfolios/${p.id}`);
  await page.getByRole("button", { name: "Show allocation" }).click();
  const allocation = page.getByRole("region", { name: "Allocation" });
  await expect(page.getByRole("region", { name: "Holdings" })).toBeHidden();
  const rows = allocation.getByRole("listitem");
  await expect(rows).toHaveText([
    "Mixed Fund60.00%€600.00",
    "Vanguard All-World30.00%€300.00",
    "Cash10.00%€100.00",
  ]);
  // The accessible legend's three list items are the donut's three slices.
  await expect(rows).toHaveCount(3);

  await page.getByRole("radio", { name: "By asset class" }).check();
  await expect(rows).toHaveText([
    "Stocks60.00%€600.00",
    "Bonds30.00%€300.00",
    "Cash10.00%€100.00",
  ]);

  // The heading ends in a list button that brings the holdings back, and a pie that returns to the allocation.
  await expect(
    page.getByRole("button", { name: "Show holdings" }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Show allocation" }),
  ).toHaveCount(0);
  await page.getByRole("button", { name: "Show holdings" }).click();
  await expect(page.getByRole("region", { name: "Holdings" })).toBeVisible();
  await expect(page.getByRole("region", { name: "Allocation" })).toBeHidden();
  await expect(
    page.getByRole("button", { name: "Show allocation" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Show allocation" }).click();

  // An instrument of the legend opens its holding in the portfolio.
  await page.getByRole("radio", { name: "By instrument" }).check();
  await allocation.getByRole("link", { name: /Mixed Fund/ }).click();
  await expect(page).toHaveURL(`/holdings/${fund}?portfolioId=${p.id}`);
});
