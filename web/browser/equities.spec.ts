import { expect, type Page, test } from "@playwright/test";
import type { Account, Brokerage, Instrument } from "../src/api.gen";
import { todayIn } from "../src/money";
import { chooseType } from "./chooser";
import { enableMarket, logIn } from "./session";

// The buy form's instrument picker, with the test plugin as the market-data providers First Market and
// Second Market (acceptance/testdata/market), which find fixed listings.

test.beforeEach(({ page }) => logIn(page.request));

/** Opens a buy in the Add transaction sheet of a new account, at a new brokerage, as names are unique, and searches for asml in its picker. */
async function searchInBuy(page: Page) {
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", {
      data: { name: `Erste ${crypto.randomUUID()}` },
    })
  ).json();
  const a: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Main", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  await page.goto(`/accounts/${a.id}`);
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Add transaction" }).click();
  const sheet = page.getByRole("dialog", { name: "Add transaction" });
  await chooseType(sheet, "Buy");
  // A buy opens on its picker page in the same sheet.
  await sheet.getByLabel("Search your instruments or the market").fill("asml");
  return { sheet, picker: sheet };
}

// First in this file: the tests after it enable the providers.
test("without a market-data provider, the search says so", async ({ page }) => {
  const { picker } = await searchInBuy(page);
  await expect(picker.getByRole("alert")).toHaveText(
    "No market-data provider is enabled, so equities cannot be searched. Enable one on the Plugins page.",
  );
});

test("a search lists each listing with the provider that found it, and adds one as the instrument", async ({
  page,
}) => {
  await enableMarket(page.request);

  const { sheet, picker } = await searchInBuy(page);
  await expect(picker).toContainText("Found by First Market");
  const rows = picker.getByRole("listitem");
  await expect(rows).toHaveCount(2);
  await expect(rows.first()).toContainText("ASML · XAMS");
  await expect(rows.first()).toContainText("EUR");
  await expect(rows.first()).toContainText("ASML Holding");
  await expect(rows.nth(1)).toContainText("ASML · XNAS");
  await picker.getByRole("button", { name: "Add ASML on XAMS in EUR" }).click();
  await expect(
    sheet.getByRole("heading", { name: "Buy ASML", exact: true }),
  ).toBeVisible();
  await expect(sheet).toContainText("ASML Holding · XAMS");
});

test("a user orders the market-data providers on Market data, and search follows the order", async ({
  page,
}) => {
  await page.goto("/settings/market-data");
  const section = page.getByRole("region", { name: "Search order" });
  const rows = section.getByRole("listitem");
  await expect(rows).toHaveText([/1\. First Market/, /2\. Second Market/]);
  await section.getByRole("button", { name: "Move First Market down" }).click();
  await expect(rows).toHaveText([/1\. Second Market/, /2\. First Market/]);
  await page.reload();
  await expect(rows).toHaveText([/1\. Second Market/, /2\. First Market/]);

  const { picker } = await searchInBuy(page);
  await expect(picker).toContainText("Found by Second Market");
});

test("Settings leads to Market data", async ({ page }) => {
  await page.goto("/settings");
  await page.getByRole("link", { name: /Market data/ }).click();
  await expect(
    page.getByRole("heading", { name: "Market data" }),
  ).toBeVisible();
  await expect(
    page.getByRole("region", { name: "Search order" }),
  ).toBeVisible();
});

test("the picker lists yours first, adds from the market, and edits the list", async ({
  page,
}) => {
  await enableMarket(page.request);
  // The specs share one user, so what an earlier test added is removed: this test's list is its own.
  const listed = await (await page.request.get("/api/v1/instruments")).json();
  for (const i of listed.items as Instrument[])
    expect(
      (
        await page.request.delete(`/api/v1/instruments/${i.id}`, {
          headers: { "Content-Type": "application/json" },
        })
      ).status(),
    ).toBe(204);
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", {
      data: { name: "Scalable Capital" },
    })
  ).json();
  const a: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Main", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  const addInstrument = async (data: Record<string, string>) => {
    const res = await page.request.post("/api/v1/instruments", { data });
    expect(res.status()).toBe(200);
    return (await res.json()) as Instrument;
  };
  const vwceInstrument = await addInstrument({
    symbol: "VWCE",
    exchange: "XETR",
    currency: "EUR",
    name: "Vanguard FTSE All-World UCITS ETF",
  });
  await addInstrument({
    symbol: "EUNL",
    exchange: "XETR",
    currency: "EUR",
    name: "iShares Core MSCI World UCITS ETF",
  });
  const iwdaInstrument = await addInstrument({
    symbol: "IWDA",
    exchange: "XAMS",
    currency: "EUR",
    name: "iShares Core MSCI World UCITS ETF",
  });
  const trade = async (
    type: string,
    instrumentId: string,
    quantity: string,
    price: string,
  ) => {
    const res = await page.request.post("/api/v1/transactions", {
      data: {
        type,
        accountId: a.id,
        date: todayIn("Europe/Budapest"),
        instrumentId,
        quantity,
        price,
        settlement: "external",
      },
    });
    expect(res.status()).toBe(201);
  };
  await trade("buy", iwdaInstrument.id, "1", "100");
  await trade("sell", iwdaInstrument.id, "1", "110");
  const bought = await page.request.post("/api/v1/transactions", {
    data: {
      type: "buy",
      accountId: a.id,
      date: todayIn("Europe/Budapest"),
      instrumentId: vwceInstrument.id,
      quantity: "2",
      price: "100",
      settlement: "external",
    },
  });
  expect(bought.status()).toBe(201);

  await page.goto(`/accounts/${a.id}`);
  await page
    .getByRole("region", { name: "Transactions" })
    .getByRole("button", { name: "Add transaction" })
    .click();
  const sheet = page.getByRole("dialog", { name: "Add transaction" });
  await chooseType(sheet, "Buy");

  // 1. The pick page lists what is held first, then what was used, then what was never traded.
  await expect(sheet.getByRole("heading", { name: "Buy" })).toBeVisible();
  const yours = sheet.getByRole("listitem");
  await expect(yours).toHaveCount(3);
  await expect(yours.nth(0)).toContainText("VWCE · XETR");
  await expect(yours.nth(0)).toContainText("You hold 2");
  await expect(yours.nth(0)).toContainText("Held");
  await expect(yours.nth(1)).toContainText("IWDA · XAMS");
  await expect(yours.nth(1)).toContainText("Last used");
  await expect(yours.nth(2)).toContainText("EUNL · XETR");
  await expect(yours.nth(2)).toContainText("Never traded");

  // Edit list and Done keep what was typed in the search.
  const searchField = sheet.getByLabel("Search your instruments or the market");
  await searchField.fill("eunl");
  await sheet.getByRole("button", { name: "Edit list" }).click();
  await expect(searchField).toHaveValue("eunl");
  await sheet.getByRole("button", { name: "Done" }).click();
  await expect(searchField).toHaveValue("eunl");
  await searchField.fill("");

  // 2. Typing searches the market in the same box.
  await sheet.getByLabel("Search your instruments or the market").fill("asml");
  await expect(sheet.getByText("None of yours match “asml”.")).toBeVisible();
  const market = sheet.getByRole("listitem");
  await expect(market.first()).toContainText("ASML · XAMS");
  await expect(market.first()).toContainText("New");
  await expect(market.nth(1)).toContainText("ASML · XNAS");
  await sheet.getByRole("button", { name: "Add ASML on XAMS in EUR" }).click();
  await expect(
    sheet.getByRole("heading", { name: "Buy ASML", exact: true }),
  ).toBeVisible();
  await expect(sheet).toContainText("ASML Holding · XAMS");

  // 3. Edit mode removes what was never traded, refuses to hide what is held, and takes Remove back.
  await sheet.getByRole("button", { name: "Back" }).click();
  await expect(sheet.getByRole("heading", { name: "Buy" })).toBeVisible();
  await sheet.getByRole("button", { name: "Edit list" }).click();
  await expect(
    sheet.getByRole("heading", { name: "Your instruments", level: 2 }),
  ).toBeVisible();
  const vwceRow = sheet
    .getByRole("listitem")
    .filter({ hasText: "VWCE · XETR" });
  const eunlRow = sheet
    .getByRole("listitem")
    .filter({ hasText: "EUNL · XETR" });
  await expect(
    vwceRow.getByRole("button", { name: "Hide VWCE · XETR · EUR" }),
  ).toBeVisible();
  await expect(
    eunlRow.getByRole("button", { name: "Remove EUNL · XETR · EUR" }),
  ).toBeVisible();
  await vwceRow.getByRole("button", { name: "Hide VWCE · XETR · EUR" }).click();
  await expect(vwceRow).toContainText(
    "You still hold this instrument. Sell it first; then you can hide it.",
  );
  await eunlRow
    .getByRole("button", { name: "Remove EUNL · XETR · EUR" })
    .click();
  await expect(sheet.getByText("Removed EUNL.")).toBeVisible();
  await expect(
    sheet.getByRole("listitem").filter({ hasText: "EUNL · XETR" }),
  ).toHaveCount(0);
  await sheet.getByRole("button", { name: "Undo" }).click();
  await expect(
    sheet.getByRole("listitem").filter({ hasText: "EUNL · XETR" }),
  ).toBeVisible();

  // 4. Hiding keeps the history and takes the instrument off the list until a search finds it again.
  await sheet.getByRole("button", { name: "Hide IWDA · XAMS · EUR" }).click();
  await expect(sheet.getByText("Hid IWDA. Its history stays.")).toBeVisible();
  await expect(
    sheet.getByRole("button", { name: "Show IWDA · XAMS · EUR" }),
  ).toBeVisible();
  await sheet.getByRole("button", { name: "Done" }).click();
  await expect(sheet.getByRole("heading", { name: "Buy" })).toBeVisible();
  await expect(sheet.getByText("1 hidden: search finds them.")).toBeVisible();
  await expect(
    sheet.getByRole("listitem").filter({ hasText: "IWDA · XAMS" }),
  ).toHaveCount(0);
  await sheet.getByLabel("Search your instruments or the market").fill("iwda");
  await expect(sheet.getByText("None of yours match “iwda”.")).toBeVisible();
  const hiddenRow = sheet
    .getByRole("listitem")
    .filter({ hasText: "IWDA · XAMS" });
  await expect(hiddenRow).toContainText("Hidden; choosing it shows it again");
  await sheet.getByRole("button", { name: "Choose IWDA · XAMS · EUR" }).click();
  await expect(
    sheet.getByRole("heading", { name: "Buy IWDA", exact: true }),
  ).toBeVisible();
  // Chosen, it is shown again and back among the user's own.
  await sheet.getByRole("button", { name: "Back" }).click();
  await expect(
    sheet.getByRole("heading", { name: "Buy", exact: true }),
  ).toBeVisible();
  const own = sheet.getByRole("listitem").filter({ hasText: "IWDA · XAMS" });
  await expect(own).toBeVisible();
  await expect(own).toContainText("Last used");
});
