import { join } from "node:path";
import {
  type APIRequestContext,
  expect,
  type Locator,
  type Page,
  test,
} from "@playwright/test";
import type { Account, Brokerage, Instrument } from "../src/api.gen";
import { logIn } from "./session";
import { shot } from "./shot";

// Tall enough that the screenshots show the whole sheet.
test.use({ viewport: { width: 1280, height: 1400 } });

test.beforeEach(({ page }) => logIn(page.request));

const testdata = (name: string) => join("browser", "testdata", name);

/** A new brokerage and an account in EUR, named name. */
async function newAccount(
  request: APIRequestContext,
  brokerage: string,
  name: string,
) {
  const b: Brokerage = await (
    await request.post("/api/v1/brokerages", { data: { name: brokerage } })
  ).json();
  const res = await request.post("/api/v1/accounts", {
    data: { name, brokerageId: b.id, currency: "EUR" },
  });
  expect(res.status()).toBe(201);
  return (await res.json()) as Account;
}

/** Opens the Import transactions sheet from the account's More menu. */
async function openImport(page: Page, accountId: string) {
  await page.goto(`/accounts/${accountId}`);
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Import transactions" }).click();
  const sheet = page.getByRole("dialog", { name: "Import transactions" });
  await expect(sheet).toBeVisible();
  return sheet;
}

/** Chooses the file name in the File page of sheet. */
async function chooseFile(sheet: Locator, name: string) {
  await sheet.getByLabel("Choose a file").setInputFiles(testdata(name));
}

let main: Account;

test("an English deposit-and-buy file is imported step by step and the saved mapping goes straight to the preview next time", async ({
  page,
}) => {
  const instrument: Instrument = await (
    await page.request.post("/api/v1/instruments", {
      data: {
        symbol: "VWCE",
        exchange: "XETR",
        currency: "EUR",
        name: "Vanguard FTSE All-World",
      },
    })
  ).json();
  expect(instrument.symbol).toBe("VWCE");
  main = await newAccount(page.request, "Erste", "Main");

  const sheet = await openImport(page, main.id);
  await chooseFile(sheet, "deposit-buy.csv");

  await expect(sheet.getByRole("heading", { name: "Columns" })).toBeVisible();
  await expect(sheet.getByLabel("Date")).toHaveValue("Date");
  await expect(sheet.getByLabel("Type")).toHaveValue("Type");
  await expect(sheet.getByLabel("Instrument")).toHaveValue("Symbol");
  await expect(sheet.getByLabel("Quantity")).toHaveValue("Quantity");
  await expect(sheet.getByLabel("Price")).toHaveValue("Price");
  await expect(sheet.getByLabel("Amount")).toHaveValue("Amount");
  await expect(sheet.getByLabel("Fee")).toHaveValue("Fee");
  await expect(sheet.getByLabel("Currency")).toHaveValue("Currency");
  await expect(sheet.getByLabel("Dates")).toHaveCount(0);
  await shot(page, "import-columns");
  await sheet.getByRole("button", { name: "Next" }).click();

  await expect(sheet.getByRole("heading", { name: "Types" })).toBeVisible();
  await expect(sheet.getByLabel("Deposit")).toHaveValue("deposit");
  await expect(sheet.getByLabel("Buy", { exact: true })).toHaveValue("buy");
  await shot(page, "import-types");
  await sheet.getByRole("button", { name: "Next" }).click();

  await expect(sheet.getByRole("heading", { name: "Preview" })).toBeVisible();
  await expect(sheet.getByText("3 to import")).toBeVisible();
  await expect(
    sheet.getByText("Buys and sells use this account's cash."),
  ).toBeVisible();
  await expect(sheet.getByRole("listitem")).toHaveCount(3);
  await shot(page, "import-preview");
  await sheet.getByRole("button", { name: "Import 3 transactions" }).click();

  await expect(sheet.getByRole("heading", { name: "Done" })).toBeVisible();
  await expect(
    sheet.getByText(
      "3 transactions imported. Next time, this account's columns are remembered.",
    ),
  ).toBeVisible();
  await shot(page, "import-done");
  await sheet.getByRole("button", { name: "Done", exact: true }).click();
  await expect(sheet).toBeHidden();

  const transactions = page.getByRole("region", { name: "Transactions" });
  await expect(transactions.getByRole("listitem")).toHaveCount(3);
  await expect(
    transactions.getByRole("listitem").filter({ hasText: "Buy" }),
  ).toContainText("VWCE");
  await expect(
    transactions.getByRole("listitem").filter({ hasText: "Deposit" }),
  ).toHaveCount(2);

  // The same file again: the saved mapping is used, so the file page goes straight to the preview.
  const second = await openImport(page, main.id);
  await chooseFile(second, "deposit-buy.csv");
  await expect(second.getByRole("heading", { name: "Preview" })).toBeVisible();
  await expect(second.getByText("3 already in Grodt")).toBeVisible();
  await expect(
    second.getByRole("button", { name: "Import 0 transactions" }),
  ).toBeDisabled();
});

test("an unknown symbol is listed on the Instruments page and skipping it counts its rows as skipped", async ({
  page,
}) => {
  const account = await newAccount(page.request, "Unknown Broker", "Main");
  const sheet = await openImport(page, account.id);
  await chooseFile(sheet, "unknown-symbol.csv");

  await expect(sheet.getByRole("heading", { name: "Columns" })).toBeVisible();
  await sheet.getByRole("button", { name: "Next" }).click();
  await expect(sheet.getByRole("heading", { name: "Types" })).toBeVisible();
  await sheet.getByRole("button", { name: "Next" }).click();

  await expect(
    sheet.getByRole("heading", { name: "Instruments" }),
  ).toBeVisible();
  await expect(
    sheet.getByRole("button", { name: "UNKN 1 rows" }),
  ).toBeVisible();
  await sheet.getByRole("button", { name: "UNKN 1 rows" }).click();
  await sheet.getByRole("button", { name: "Skip these 1 rows" }).click();
  await expect(
    sheet.getByRole("button", { name: "UNKN Skipped" }),
  ).toBeVisible();
  await expect(sheet.getByRole("button", { name: "Next" })).toBeEnabled();
  await sheet.getByRole("button", { name: "Next" }).click();

  await expect(sheet.getByRole("heading", { name: "Preview" })).toBeVisible();
  await expect(sheet.getByText("1 skipped")).toBeVisible();
  await expect(
    sheet.getByRole("button", { name: "Import 0 transactions" }),
  ).toBeDisabled();
});

test("an unreadable file shows its refusal on the File page", async ({
  page,
}) => {
  const account = await newAccount(page.request, "Unreadable Broker", "Main");
  const sheet = await openImport(page, account.id);
  await chooseFile(sheet, "no-separator.txt");

  await expect(sheet.getByRole("alert")).toHaveText(
    "This file has no columns Grodt can read. Export a CSV from your broker.",
  );
  await expect(sheet.getByRole("heading", { name: "File" })).toBeVisible();
  await shot(page, "import-file-error");
});
