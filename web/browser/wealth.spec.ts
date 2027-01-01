import { execFileSync } from "node:child_process";
import { expect, test } from "@playwright/test";
import type { Account, Brokerage, Portfolio } from "../src/api.gen";
import { logIn } from "./session";

// Wealth shows the strings of its one endpoint, GET /api/v1/screens/wealth, in the user's number format.

test("Wealth shows the total and every portfolio and brokerage, and the Holdings tab its holdings, as the server wrote them", async ({
  page,
}) => {
  await logIn(page.request);
  const post = async <T>(path: string, data: unknown): Promise<T> => {
    const res = await page.request.post(path, { data });
    expect(res.status()).toBe(201);
    return res.json();
  };
  const b = await post<Brokerage>("/api/v1/brokerages", { name: "Erste" });
  const a = await post<Account>("/api/v1/accounts", {
    name: "Main",
    brokerageId: b.id,
    currency: "EUR",
  });
  const kids = await post<Portfolio>("/api/v1/portfolios", {
    name: "Kids",
    currency: "EUR",
    longTerm: false,
  });
  const equity = execFileSync(
    process.env.GRODT_BIN ?? "",
    ["create-instrument", "equity", "ASML", "XAMS", "EUR", "ASML Holding"],
    { encoding: "utf8" },
  ).trim();
  await post("/api/v1/transactions", {
    type: "deposit",
    accountId: a.id,
    date: "2026-11-02",
    amount: { amount: "1500", currency: "EUR" },
  });
  await post("/api/v1/transactions", {
    type: "deposit",
    accountId: a.id,
    portfolioId: kids.id,
    date: "2026-11-02",
    amount: { amount: "250", currency: "EUR" },
  });
  for (const [date, price] of [
    ["2026-11-03", "100"],
    ["2026-11-04", "110"],
  ])
    await post("/api/v1/transactions", {
      type: "buy",
      accountId: a.id,
      date,
      instrumentId: equity,
      quantity: "2",
      price,
      settlement: "cash",
    });

  await page.goto("/wealth");
  // 1750 paid in: 1330 cash and four units at the latest trade's 110; every portfolio counts.
  const hero = page.getByRole("region", { name: "Total" });
  await expect(hero).toContainText("€1,770.00");
  await expect(hero).toContainText("+€20.00");
  await expect(hero).toContainText("(+1.14%)");
  await expect(hero).toContainText("since the start");
  await hero
    .getByRole("button", { name: "How the profit is worked out" })
    .click();
  const explain = page.getByRole("dialog", { name: "Profit since the start" });
  await expect(explain).toContainText("Paid in");
  await expect(explain).toContainText("−€1,750.00");
  await page.keyboard.press("Escape");
  await expect(explain).toBeHidden();
  const kidsRow = page
    .getByRole("region", { name: "Portfolios" })
    .getByRole("link", { name: /Kids/ });
  await expect(kidsRow).not.toContainText("Excluded");
  await expect(kidsRow).toContainText("€250.00");
  // A flat return says which way it went, rather than by a colour.
  await expect(kidsRow.getByText("0.00% Unchanged")).toBeVisible();
  const erste = page
    .getByRole("region", { name: "Brokerages" })
    .getByRole("link", { name: /Erste/ });
  for (const text of ["1 account", "€1,770.00", "+1.14%"])
    await expect(erste).toContainText(text);
  const nav = page.getByRole("navigation", { name: "Main" });
  await nav.getByRole("link", { name: "Holdings" }).click();
  const holding = page
    .getByRole("region", { name: "Holdings" })
    .getByRole("link", { name: /ASML Holding/ });
  await expect(holding).toContainText("4 × ASML");
  await expect(holding).toContainText("€440.00");
  await expect(holding).toContainText("+€20.00");
  await nav.getByRole("link", { name: "Wealth" }).click();

  const patch = await page.request.patch("/api/v1/me", {
    data: { locale: "hu-HU" },
  });
  expect(patch.status()).toBe(200);
  await page.reload();
  await expect(hero).toContainText("1770,00 EUR");
  await nav.getByRole("link", { name: "Holdings" }).click();
  await expect(holding).toContainText("20,00 EUR");

  await holding.click();
  await expect(page).toHaveURL(/\/holdings\/[0-9a-f-]+\?$/);
});
