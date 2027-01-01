import { execFileSync } from "node:child_process";
import { expect, type Page, test } from "@playwright/test";
import type { Account, Brokerage } from "../src/api.gen";
import { todayIn } from "../src/money";
import { logIn } from "./session";

const up = (page: Page) =>
  page.getByRole("navigation", { name: "Breadcrumb" }).getByRole("link").last();

test.beforeEach(({ page }) => logIn(page.request));

test("an account lists its holdings, and a holding opens with its figures, its price and its lots", async ({
  page,
}) => {
  // No market-data provider: valued at the latest trade's price.
  const instrumentId = execFileSync(
    process.env.GRODT_BIN ?? "",
    [
      "create-instrument",
      "equity",
      "VWCE",
      "XETR",
      "EUR",
      "Vanguard All-World",
    ],
    { encoding: "utf8" },
  ).trim();
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", { data: { name: "Lynx" } })
  ).json();
  const a: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Trading", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  const buy = async (date: string, quantity: string, price: string) =>
    expect(
      (
        await page.request.post("/api/v1/transactions", {
          data: {
            type: "buy",
            accountId: a.id,
            date,
            instrumentId,
            quantity,
            price,
            settlement: "external",
          },
        })
      ).status(),
    ).toBe(201);
  expect(
    (
      await page.request.post("/api/v1/transactions", {
        data: {
          type: "deposit",
          accountId: a.id,
          date: "2026-11-02",
          amount: { amount: "50", currency: "EUR" },
        },
      })
    ).status(),
  ).toBe(201);
  await buy("2026-11-02", "4", "100");
  await buy(todayIn("Europe/Budapest"), "2", "130");

  await page.goto(`/holdings?accountId=${a.id}`);
  const holdings = page.getByRole("region", { name: "Holdings" });
  const row = holdings.getByRole("link", { name: /Vanguard All-World/ });
  await expect(row).toContainText("6 × VWCE");
  await expect(row).toContainText("€780.00");
  await expect(row).toContainText("+€120.00");

  await row.click();
  await expect(page).toHaveURL(`/holdings/${instrumentId}?accountId=${a.id}`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(
    "Vanguard All-World",
  );
  const figures = page.getByRole("region", { name: "Value" });
  await expect(figures).toContainText("Value€780.00");
  await expect(figures).toContainText("Quantity6");
  await expect(figures).toContainText("Cost€660.00");
  await expect(figures).toContainText("Avg. price€110.00");
  await expect(figures).toContainText("+€120.00");
  await expect(figures).toContainText("Last trade");
  await expect(figures).not.toContainText("Stale");
  const lots = page.getByRole("region", { name: "Lots" });
  await expect(lots.getByRole("listitem")).toHaveCount(2);
  await expect(lots.getByRole("listitem").first()).toContainText(
    "4 at €100.00",
  );
  await expect(
    page.getByRole("region", { name: "Transactions" }).getByRole("link"),
  ).toHaveCount(3); // two buys and "See all"

  // See all lists the holding's transactions only, not the account's deposit, and goes back to the holding.
  await page
    .getByRole("region", { name: "Transactions" })
    .getByRole("link", { name: "See all" })
    .click();
  await expect(page).toHaveURL(
    `/transactions?instrumentId=${instrumentId}&accountId=${a.id}`,
  );
  const listed = page
    .getByRole("main")
    .getByRole("region")
    .getByRole("listitem");
  await expect(listed).toHaveCount(2);
  await expect(listed.filter({ hasText: "Buy" })).toHaveCount(2);
  await up(page).click();
  await expect(page).toHaveURL(`/holdings/${instrumentId}?accountId=${a.id}`);

  await up(page).click();
  await expect(page).toHaveURL(`/accounts/${a.id}`);

  // The screens show their endpoints' strings, in the user's number format.
  const patch = await page.request.patch("/api/v1/me", {
    data: { locale: "hu-HU" },
  });
  expect(patch.status()).toBe(200);
  await page.goto(`/holdings?accountId=${a.id}`);
  await expect(row).toContainText("780,00 EUR");
  await row.click();
  await expect(figures).toContainText("Avg. price110,00 EUR");
  await expect(lots.getByRole("listitem").first()).toContainText(
    "4 at 100,00 EUR",
  );
});

test("the Holdings tab lists every holding, and an account's holdings by its scope", async ({
  page,
}) => {
  const instrumentId = execFileSync(
    process.env.GRODT_BIN ?? "",
    ["create-instrument", "equity", "EMIM", "XETR", "EUR", "iShares Core MSCI"],
    { encoding: "utf8" },
  ).trim();
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", { data: { name: "Saxo" } })
  ).json();
  const a: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Growth", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  for (const data of [
    { type: "deposit", amount: { amount: "500", currency: "EUR" } },
    {
      type: "buy",
      instrumentId,
      quantity: "2",
      price: "100",
      settlement: "cash",
    },
  ])
    expect(
      (
        await page.request.post("/api/v1/transactions", {
          data: { ...data, accountId: a.id, date: "2026-11-02" },
        })
      ).status(),
    ).toBe(201);

  await page.goto("/");
  await page
    .getByRole("navigation", { name: "Main" })
    .getByRole("link", { name: "Holdings" })
    .click();
  await expect(page).toHaveURL("/holdings");
  await expect(
    page.getByRole("heading", { level: 1, name: "Holdings" }),
  ).toBeVisible();
  const all = page.getByRole("region", { name: "Holdings" });
  await expect(
    all.getByRole("link", { name: /iShares Core MSCI/ }),
  ).toContainText("2 × EMIM");

  await page.goto(`/holdings?accountId=${a.id}`);
  const scoped = page.getByRole("region", { name: "Holdings" });
  await expect(
    scoped.getByRole("link", { name: /iShares Core MSCI/ }),
  ).toContainText("2 × EMIM");
  await expect(page.locator("p", { hasText: /^Growth$/ })).toBeVisible();
  await up(page).click();
  await expect(page).toHaveURL(`/accounts/${a.id}`);
});

test("the Holdings screen finds and sorts holdings", async ({ page }) => {
  const instrument = (symbol: string, name: string) =>
    execFileSync(
      process.env.GRODT_BIN ?? "",
      ["create-instrument", "equity", symbol, "XETR", "EUR", name],
      { encoding: "utf8" },
    ).trim();
  const alpha = instrument("ALPH", "Alpha Fund");
  const beta = instrument("BETA", "Beta Corp");
  const gamma = instrument("GAMM", "iShares Gamma");
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", { data: { name: "Sorted" } })
  ).json();
  const a: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Searching", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  expect(
    (
      await page.request.post("/api/v1/transactions", {
        data: {
          type: "deposit",
          accountId: a.id,
          date: "2026-11-02",
          amount: { amount: "2000", currency: "EUR" },
        },
      })
    ).status(),
  ).toBe(201);
  for (const [instrumentId, quantity, price] of [
    [alpha, "1", "300"],
    [beta, "5", "10"],
    [gamma, "2", "100"],
  ])
    expect(
      (
        await page.request.post("/api/v1/transactions", {
          data: {
            type: "buy",
            accountId: a.id,
            date: "2026-11-02",
            instrumentId,
            quantity,
            price,
            settlement: "cash",
          },
        })
      ).status(),
    ).toBe(201);

  await page.goto(`/holdings?accountId=${a.id}`);
  const rows = page.getByRole("region", { name: "Holdings" }).getByRole("link");
  // By value, high to low, by default.
  await expect(rows).toHaveText([/Alpha Fund/, /iShares Gamma/, /Beta Corp/]);

  // The search finds a holding by its name or its symbol; clearing it brings the others back.
  const search = page.getByRole("searchbox", { name: "Search holdings" });
  await search.fill("gamma");
  await expect(rows).toHaveCount(1);
  await expect(rows).toHaveText([/iShares Gamma/]);

  // A search that finds nothing says so, and its Clear empties it.
  await search.fill("tesla");
  await expect(page.getByText("No holdings match “tesla”.")).toBeVisible();
  await page.getByRole("button", { name: "Clear" }).click();
  await expect(rows).toHaveCount(3);
  await expect(search).toBeEmpty();

  // Choosing the chosen key flips its order, kept in the address.
  await page.getByRole("button", { name: "Sort: Value, High to low" }).click();
  await page.getByRole("menuitemradio", { name: "Value" }).click();
  await expect(rows).toHaveText([/Beta Corp/, /iShares Gamma/, /Alpha Fund/]);
  await expect(page).toHaveURL(/\/holdings\?accountId=[^&]+&order=asc$/);

  // Another key takes its own: a name reads from A to Z.
  await page.getByRole("button", { name: "Sort: Value, Low to high" }).click();
  await page.getByRole("menuitemradio", { name: "Name" }).click();
  await expect(rows).toHaveText([/Alpha Fund/, /Beta Corp/, /iShares Gamma/]);
});

test("a holding with more than 8 lots ends in See all, which opens its lots", async ({
  page,
}) => {
  const instrumentId = execFileSync(
    process.env.GRODT_BIN ?? "",
    ["create-instrument", "equity", "NINE", "XETR", "EUR", "Nine Lots Fund"],
    { encoding: "utf8" },
  ).trim();
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", { data: { name: "Nine" } })
  ).json();
  const a: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Nine Trading", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  for (let i = 0; i < 9; i++)
    expect(
      (
        await page.request.post("/api/v1/transactions", {
          data: {
            type: "buy",
            accountId: a.id,
            date: "2026-11-02",
            instrumentId,
            quantity: "1",
            price: String(100 + i),
            settlement: "external",
          },
        })
      ).status(),
    ).toBe(201);

  await page.goto(`/holdings/${instrumentId}?accountId=${a.id}`);
  const lots = page.getByRole("region", { name: "Lots" });
  await expect(lots.getByRole("listitem")).toHaveCount(8);
  const seeAll = lots.getByRole("link", { name: "See all" });
  await seeAll.click();
  await expect(page).toHaveURL(
    `/holdings/${instrumentId}/lots?accountId=${a.id}`,
  );
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Lots");
  await expect(
    page.getByRole("region", { name: "Nine Lots Fund" }).getByRole("listitem"),
  ).toHaveCount(9);

  await up(page).click();
  await expect(page).toHaveURL(`/holdings/${instrumentId}?accountId=${a.id}`);
});
