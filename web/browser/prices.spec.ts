import { expect, type Page, test } from "@playwright/test";
import { enableMarket } from "./market";
import { logIn } from "./session";

// The prices job, with the test plugin as the market-data providers First Market and Second Market
// (acceptance/testdata/market): an equity no provider can map needs a symbol until a user sets a provider code.

test.beforeEach(({ page }) => logIn(page.request));

const needsSymbol = async (page: Page) =>
  (await (await page.request.get("/api/v1/data-status")).json()).needsSymbol;

test("an equity no provider can map needs a symbol until a user sets a provider code", async ({
  page,
}) => {
  await enableMarket(page);
  const added = await page.request.post("/api/v1/instruments", {
    data: {
      symbol: "OTC",
      exchange: "XXXX",
      currency: "EUR",
      name: "Over the counter",
    },
  });
  expect(added.status()).toBe(200);
  await expect.poll(() => needsSymbol(page)).toBe(1);

  await page.goto("/settings/jobs");
  const data = page.getByRole("region", { name: "Data" });
  // Added, not held: it has no say in how fresh the prices are, but still needs a symbol.
  await expect(data).toContainText("Equities you hold: no prices stored yet");
  await expect(data).toContainText("Equities needing a symbol: OTC · XXXX.");

  await page.goto("/settings/market-data");
  const row = page
    .getByRole("region", { name: "Provider codes" })
    .getByRole("listitem")
    .filter({ hasText: "OTC · XXXX" });
  await expect(row).toContainText("Needs a symbol");
  await row
    .getByRole("button", { name: "Set a provider code for OTC" })
    .click();
  const sheet = page.getByRole("dialog", {
    name: "Provider code for OTC · XXXX",
  });
  await sheet
    .getByLabel("Market-data provider")
    .selectOption({ label: "Second Market" });
  await sheet.getByLabel("Code").fill("OTC.LISTED");
  await sheet.getByRole("button", { name: "Save" }).click();
  await expect(sheet).toBeHidden();
  await expect(row).toContainText("Second Market: OTC.LISTED");

  // The prices job runs for it with the code, so it no longer needs one.
  await expect.poll(() => needsSymbol(page)).toBe(0);
  await page.reload();
  await expect(row).toContainText("Second Market: OTC.LISTED");
  await expect(row).not.toContainText("Needs a symbol");
  await page.goto("/settings/jobs");
  await expect(data).toContainText("Equities you hold: no prices stored yet");
  await expect(data).not.toContainText("needing a symbol");
});
