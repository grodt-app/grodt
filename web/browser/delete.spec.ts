import {
  type APIRequestContext,
  expect,
  type Page,
  test,
} from "@playwright/test";
import type { Account, Brokerage, Portfolio } from "../src/api.gen";
import { todayIn } from "../src/money";
import { logIn, tester } from "./session";

test.beforeEach(({ page }) => logIn(page.request));

/** Sends a write to the API as the logged-in user and returns its answer. */
async function post<T>(request: APIRequestContext, path: string, data: object) {
  const res = await request.post(path, { data });
  expect(res.status()).toBe(201);
  return (await res.json()) as T;
}

/** A new brokerage named name with one EUR account, Main. */
async function account(request: APIRequestContext, name: string) {
  const b = await post<Brokerage>(request, "/api/v1/brokerages", { name });
  const a = await post<Account>(request, "/api/v1/accounts", {
    name: "Main",
    brokerageId: b.id,
    currency: "EUR",
  });
  return { b, a };
}

/** A deposit of amount EUR today into account a and portfolio p (null for none). */
const deposit = (
  request: APIRequestContext,
  a: Account,
  p: Portfolio | null,
  amount: string,
) =>
  post(request, "/api/v1/transactions", {
    type: "deposit",
    accountId: a.id,
    portfolioId: p?.id ?? null,
    date: todayIn("Europe/Budapest"),
    amount: { amount, currency: "EUR" },
  });

async function more(page: Page, action: string) {
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: action }).click();
}

test("a portfolio is deleted with its transactions moved to another, and they are there", async ({
  page,
}) => {
  const { a } = await account(page.request, "Moving bank");
  const portfolio = (name: string) =>
    post<Portfolio>(page.request, "/api/v1/portfolios", {
      name,
      currency: "EUR",
    });
  const fun = await portfolio("Fun");
  const savings = await portfolio("Savings");
  await deposit(page.request, a, fun, "100");
  await deposit(page.request, a, savings, "10");
  // A transfer inside Main between Fun and Savings: moved, it would move nothing.
  await post(page.request, "/api/v1/transfers", {
    from: { accountId: a.id, portfolioId: fun.id },
    to: { accountId: a.id, portfolioId: savings.id },
    date: todayIn("Europe/Budapest"),
    amount: { amount: "30", currency: "EUR" },
  });

  await page.goto(`/portfolios/${fun.id}`);
  await more(page, "Delete");
  const sheet = page.getByRole("dialog", { name: "Delete portfolio" });
  await expect(sheet).toContainText("Fun labels 2 transactions.");
  const choices = sheet.getByRole("group", { name: "Its transactions" });
  await expect(choices.getByRole("radio")).toHaveCount(3);
  await choices
    .getByRole("radio", { name: "Keep them, with no portfolio" })
    .check();
  await expect(sheet.getByLabel("Move to")).toBeHidden();
  await choices
    .getByRole("radio", { name: "Move them to another portfolio" })
    .check();
  await expect(sheet.getByLabel("Move to")).toHaveValue(savings.id);
  await expect(sheet).toContainText(
    "1 transfer between Fun and Savings inside one account would then move nothing, so it is deleted.",
  );
  await expect(sheet.getByLabel("Password")).toHaveAttribute(
    "autocomplete",
    "current-password",
  );
  await sheet.getByLabel("Password").fill(tester.password);
  await sheet.getByRole("button", { name: "Delete" }).click();
  await expect(page).toHaveURL("/wealth");
  await expect(
    page.getByRole("region", { name: "Portfolios" }).getByRole("link"),
  ).toHaveText([/Savings/]);

  await page.goto(`/portfolios/${savings.id}`);
  await expect(
    page
      .getByRole("region", { name: "Holdings" })
      .getByRole("listitem")
      .filter({ hasText: "Cash" }),
  ).toHaveText(/€110\.00/);
  const rows = page
    .getByRole("region", { name: "Transactions" })
    .getByRole("listitem");
  await expect(rows).toHaveCount(2);
  await expect(rows.filter({ hasText: "+€100.00" })).toHaveCount(1);

  // With no other portfolio, moving is not offered.
  await more(page, "Delete");
  const last = page.getByRole("dialog", { name: "Delete portfolio" });
  await expect(last.getByRole("radio")).toHaveCount(2);
  await expect(last.getByRole("radio", { name: /Move/ })).toHaveCount(0);
});

test("an account with transactions is deleted only with the right password", async ({
  page,
}) => {
  const { a, b } = await account(page.request, "Closing bank");
  await deposit(page.request, a, null, "100");

  await page.goto(`/accounts/${a.id}`);
  await more(page, "Delete");
  const sheet = page.getByRole("dialog", { name: "Delete account" });
  await expect(sheet).toContainText("Delete Main and its 1 transaction?");
  await sheet.getByLabel("Password").fill("not-the-password");
  await sheet.getByRole("button", { name: "Delete" }).click();
  await expect(sheet.getByLabel("Password")).toHaveAccessibleDescription(
    "This is not your password.",
  );
  await expect(sheet.getByLabel("Password")).toBeFocused();
  await expect(sheet).toBeVisible();

  await sheet.getByLabel("Password").fill(tester.password);
  await sheet.getByRole("button", { name: "Delete" }).click();
  await expect(page).toHaveURL(`/brokerages/${b.id}`);
  await expect(page.getByRole("region", { name: "Accounts" })).toContainText(
    "This brokerage has no accounts yet.",
  );
  await expect(page.getByRole("region", { name: "Cash" })).toHaveCount(0);
});

test("an empty account is deleted with the plain confirmation", async ({
  page,
}) => {
  const { a, b } = await account(page.request, "Empty bank");
  await page.goto(`/accounts/${a.id}`);
  await more(page, "Delete");
  const sheet = page.getByRole("dialog", { name: "Delete account" });
  await expect(sheet).toContainText("Delete Main? This cannot be undone.");
  await expect(sheet.getByLabel("Password")).toHaveCount(0);
  await sheet.getByRole("button", { name: "Delete" }).click();
  await expect(page).toHaveURL(`/brokerages/${b.id}`);
});
