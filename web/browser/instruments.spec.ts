import { execFileSync } from "node:child_process";
import { expect, test } from "@playwright/test";
import type { Account, Brokerage, Transaction } from "../src/api.gen";
import { todayIn } from "../src/money";
import { logIn } from "./session";

test.beforeEach(({ page }) => logIn(page.request));

test("the instrument sheet of a transaction renames the instrument and sets its stock share, and clears each", async ({
  page,
}) => {
  const instrumentId = execFileSync(
    process.env.GRODT_BIN ?? "",
    [
      "create-instrument",
      "equity",
      "VWCE",
      "XETR",
      "EUR",
      "Vanguard FTSE All-World",
    ],
    { encoding: "utf8" },
  ).trim();
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", { data: { name: "Erste" } })
  ).json();
  const a: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Main", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  const res = await page.request.post("/api/v1/transactions", {
    data: {
      type: "buy",
      accountId: a.id,
      date: todayIn("Europe/Budapest"),
      instrumentId,
      quantity: "2",
      price: "100",
      settlement: "external",
    },
  });
  expect(res.status()).toBe(201);
  const buy: Transaction = await res.json();

  await page.goto(`/transactions/${buy.id}`);
  const details = page.getByRole("region", { name: "Details" });
  await details
    .getByRole("button", { name: /VWCE · Vanguard FTSE All-World/ })
    .click();
  let sheet = page.getByRole("dialog", { name: "Instrument" });
  await expect(sheet.getByLabel("Stock share")).toHaveValue("1");
  await expect(
    sheet.getByRole("button", { name: "Use its own name" }),
  ).toHaveCount(0);
  const stockShare = sheet.getByLabel("Stock share");
  const save = sheet.getByRole("button", { name: "Save" });
  // Above 1 is the server's check: the browser lets it through, and the refusal names the field.
  await stockShare.fill("1.5");
  await expect(save).toBeEnabled();
  await save.click();
  await expect(sheet).toBeVisible();
  await expect(stockShare).toHaveAccessibleDescription(
    /Enter a number from 0 to 1 with at most four decimals, such as 0\.6\./,
  );
  // en-GB has no decimal comma: the browser refuses it.
  await stockShare.fill("0,95");
  await expect(save).toBeDisabled();
  await stockShare.press("Tab");
  await expect(stockShare).toHaveAccessibleDescription(
    /Enter a number from 0 to 1 with at most four decimals, such as 0\.6\./,
  );
  await sheet.getByLabel("Name").fill("World ETF");
  await stockShare.fill("0.95");
  await expect(save).toBeEnabled();
  await save.click();
  await expect(sheet).toBeHidden();
  await expect(details).toContainText("VWCE · World ETF");

  await details.getByRole("button", { name: /VWCE · World ETF/ }).click();
  sheet = page.getByRole("dialog", { name: "Instrument" });
  await expect(sheet.getByLabel("Stock share")).toHaveValue("0.95");
  await sheet.getByRole("button", { name: "Use its own name" }).click();
  await expect(sheet.getByLabel("Name")).toHaveValue("Vanguard FTSE All-World");
  await sheet
    .getByRole("button", { name: "Use the default stock share" })
    .click();
  await expect(sheet.getByLabel("Stock share")).toHaveValue("1");
  await expect(
    sheet.getByRole("button", { name: "Use the default stock share" }),
  ).toHaveCount(0);
  await sheet.getByRole("button", { name: "Close" }).click();
  await expect(details).toContainText("VWCE · Vanguard FTSE All-World");
});
