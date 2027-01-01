import {
  type APIRequestContext,
  expect,
  type Locator,
  test,
} from "@playwright/test";
import type { Account, Brokerage } from "../src/api.gen";
import { formatMoney, todayIn } from "../src/money";
import { logIn } from "./session";
import { shot } from "./shot";

test.beforeEach(({ page }) => logIn(page.request));

/** amount in currency as the screen shows it in the user's en-GB locale. */
const money = (amount: string, currency: string) =>
  formatMoney({ amount, currency }, "en-GB");

/** The exchange text of paid in paidCurrency to got in gotCurrency. */
const exchangeText = (
  paid: string,
  paidCurrency: string,
  got: string,
  gotCurrency: string,
) => `${money(paid, paidCurrency)} → ${money(got, gotCurrency)}`;

/** A new account named name in currency under brokerageId. */
async function newAccount(
  request: APIRequestContext,
  brokerageId: string,
  name: string,
  currency: string,
) {
  const res = await request.post("/api/v1/accounts", {
    data: { name, brokerageId, currency },
  });
  expect(res.status()).toBe(201);
  return (await res.json()) as Account;
}

/** Opens the Cash group of the Add transaction sheet and chooses Exchange. */
async function openExchange(sheet: Locator) {
  await sheet.getByRole("button", { name: "Cash", exact: true }).click();
  await sheet.getByRole("button", { name: "Exchange", exact: true }).click();
}

test("an exchange is recorded with a fee, edited from its in row, and sent to another account", async ({
  page,
}) => {
  const brokerage: Brokerage = await (
    await page.request.post("/api/v1/brokerages", { data: { name: "Erste" } })
  ).json();
  const main = await newAccount(page.request, brokerage.id, "Main", "HUF");
  const savings = await newAccount(
    page.request,
    brokerage.id,
    "Savings",
    "EUR",
  );
  const deposit = await page.request.post("/api/v1/transactions", {
    data: {
      type: "deposit",
      accountId: main.id,
      portfolioId: null,
      date: todayIn("Europe/Budapest"),
      amount: { amount: "100000", currency: "HUF" },
    },
  });
  expect(deposit.status()).toBe(201);

  await page.goto(`/accounts/${main.id}`);
  const transactions = page.getByRole("region", { name: "Transactions" });
  await transactions.getByRole("button", { name: "Add transaction" }).click();
  const sheet = page.getByRole("dialog", { name: "Add transaction" });
  await openExchange(sheet);
  await expect(sheet.locator('input[name="amount"]')).toHaveValue("");
  await expect(sheet.locator('select[name="currency"]')).toHaveValue("HUF");
  await expect(sheet.locator('select[name="gotCurrency"]')).toHaveValue("EUR");
  await expect(sheet.locator('select[name="toAccountId"]')).toHaveValue(
    main.id,
  );
  await shot(page, "exchange-empty");
  await sheet.locator('input[name="amount"]').fill("40000");
  await sheet.locator('input[name="got"]').fill("100.12");
  const add = sheet.getByRole("button", {
    name: "Add exchange",
    exact: true,
  });
  await expect(sheet.getByText("1 EUR = 399.52 HUF")).toBeVisible();
  await sheet.getByLabel("Fee").fill("500");
  await expect(add).toBeEnabled();
  await shot(page, "exchange-filled");

  // The same currency on both sides is named under You got and holds the button disabled.
  await sheet.locator('select[name="gotCurrency"]').selectOption("HUF");
  await expect(
    sheet.getByText("An exchange needs two different currencies."),
  ).toBeVisible();
  await expect(add).toBeDisabled();
  await shot(page, "exchange-same-currency");
  await sheet.locator('select[name="gotCurrency"]').selectOption("EUR");
  await expect(
    sheet.getByText("An exchange needs two different currencies."),
  ).toBeHidden();
  await expect(add).toBeEnabled();
  await add.click();
  await expect(sheet).toBeHidden();

  // Transactions lists both rows as Exchange, with the exchange text, and the fee as its own row.
  await page.goto(`/transactions?accountId=${main.id}`);
  const list = () =>
    page.getByRole("main").getByRole("region").getByRole("listitem");
  const line = exchangeText("40000", "HUF", "100.12", "EUR");
  const exchangeRows = list().filter({ hasText: "Exchange" });
  await expect(exchangeRows).toHaveCount(2);
  await expect(exchangeRows.nth(0)).toContainText(line);
  await expect(exchangeRows.nth(1)).toContainText(line);
  const feeRow = list().filter({ hasText: "Fee" });
  await expect(feeRow).toHaveCount(1);
  await expect(feeRow).toContainText(/−HUF\s+500/);
  await shot(page, "exchange-list");

  // The in row opens the Exchange screen, and its edit changes only You got.
  await list().filter({ hasText: "+€100.12" }).getByRole("link").click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Exchange");
  const details = page.getByRole("region", { name: "Details" });
  await expect(details).toContainText("Exchanged");
  await expect(details).toContainText(line);
  await shot(page, "exchange-screen");
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Edit" }).click();
  const edit = page.getByRole("dialog", { name: "Edit transaction" });
  await expect(edit.locator('input[name="amount"]')).toHaveValue("40000");
  await expect(edit.locator('select[name="currency"]')).toHaveValue("HUF");
  await expect(edit.locator('input[name="got"]')).toHaveValue("100.12");
  await expect(edit.locator('select[name="gotCurrency"]')).toHaveValue("EUR");
  await expect(edit.locator('select[name="toAccountId"]')).toHaveValue(main.id);
  await expect(edit.locator('input[name="fee"]')).toHaveCount(0);
  await shot(page, "exchange-edit");
  await edit.locator('input[name="got"]').fill("100.50");
  await edit.getByRole("button", { name: "Save" }).click();
  await expect(edit).toBeHidden();
  const editedLine = exchangeText("40000", "HUF", "100.50", "EUR");
  await expect(details).toContainText(editedLine);
  await page.goto(`/transactions?accountId=${main.id}`);
  await expect(list().filter({ hasText: editedLine })).toHaveCount(2);

  // An exchange into a second account shows each row in its own account.
  await page.goto(`/accounts/${main.id}`);
  await transactions.getByRole("button", { name: "Add transaction" }).click();
  const second = page.getByRole("dialog", { name: "Add transaction" });
  await openExchange(second);
  await second.locator('input[name="amount"]').fill("1000");
  await second.locator('input[name="got"]').fill("2.5");
  await second.locator('select[name="toAccountId"]').selectOption(savings.id);
  await second
    .getByRole("button", { name: "Add exchange", exact: true })
    .click();
  await expect(second).toBeHidden();
  const secondLine = exchangeText("1000", "HUF", "2.5", "EUR");
  const outRow = transactions
    .getByRole("listitem")
    .filter({ hasText: secondLine });
  await expect(outRow).toHaveCount(1);
  await expect(outRow).toContainText(/−HUF\s+1,000/);
  await page.goto(`/accounts/${savings.id}`);
  const inRow = page
    .getByRole("region", { name: "Transactions" })
    .getByRole("listitem")
    .filter({ hasText: secondLine });
  await expect(inRow).toHaveCount(1);
  await expect(inRow).toContainText("+€2.50");
  await expect(inRow).toContainText("Exchange");
});
