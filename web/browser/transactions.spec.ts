import {
  type APIRequestContext,
  expect,
  type Page,
  test,
} from "@playwright/test";
import type { Account, Brokerage, Portfolio } from "../src/api.gen";
import { formatDate, todayIn } from "../src/money";
import { chooseType } from "./chooser";
import { logIn } from "./session";
import { shot } from "./shot";

const up = (page: Page) =>
  page.getByRole("navigation", { name: "Breadcrumb" }).getByRole("link").last();

/** The full name of a day, as the date field writes it in a day button's label. */
const fullDayLabel = (day: string, locale: string) =>
  new Intl.DateTimeFormat(locale, {
    dateStyle: "full",
    timeZone: "UTC",
  }).format(new Date(`${day}T00:00:00Z`));

test.beforeEach(({ page }) => logIn(page.request));

test("a deposit is added on the account's screen, and its cash and the transaction show at once", async ({
  page,
}) => {
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", { data: { name: "Erste" } })
  ).json();
  const a: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Main", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  const today = todayIn("Europe/Budapest"); // the time zone logIn gives Tester

  await page.goto(`/accounts/${a.id}`);
  const cash = page
    .getByRole("region", { name: "Holdings" })
    .getByRole("listitem")
    .filter({ hasText: "Cash" });
  const transactions = page.getByRole("region", { name: "Transactions" });
  await expect(cash).toHaveCount(0);
  await expect(transactions).toContainText(
    "This account has no transactions yet.",
  );

  await transactions.getByRole("button", { name: "Add" }).click();
  const sheet = page.getByRole("dialog", { name: "Add transaction" });
  // The sheet asks what happened first, with no choice highlighted before the user picks one; its form follows.
  await expect(
    sheet.getByRole("button", { name: "Cash", exact: true }),
  ).toBeVisible();
  await expect(sheet.locator("button:focus")).toHaveCount(0);
  await chooseType(sheet, "Deposit");
  // Only an income has the switch to keep the money in the account.
  await expect(
    sheet.getByRole("switch", { name: "Keep the money in the account" }),
  ).toHaveCount(0);
  await expect(sheet.getByLabel("Account")).toHaveValue(a.id);
  // The user has no portfolios, so there is nothing to choose.
  await expect(sheet.getByLabel("Portfolio")).toHaveCount(0);
  await expect(sheet.getByLabel("Currency")).toHaveValue("EUR");
  await expect(sheet.locator('input[name="date"]')).toHaveValue(today);
  await expect(sheet.getByRole("button", { name: "Date Today" })).toBeVisible();
  await shot(page, "deposit");
  await expect(sheet.getByLabel("Amount")).toHaveAttribute(
    "inputmode",
    "decimal",
  );
  // Not a decimal: the form is not sent.
  await sheet.getByLabel("Amount").fill("12abc");
  const add = sheet.getByRole("button", { name: "Add deposit", exact: true });
  await expect(add).toBeDisabled();
  expect(
    await sheet
      .getByLabel("Amount")
      .evaluate((input: HTMLInputElement) => input.validity.valid),
  ).toBe(false);
  // en-GB has no decimal comma.
  await sheet.getByLabel("Amount").fill("1,5");
  await expect(add).toBeDisabled();
  await sheet.getByLabel("Amount").fill("1,234.5");
  await expect(add).toBeEnabled();
  await add.click();
  await expect(sheet).toBeHidden();

  const row = transactions.getByRole("listitem");
  await expect(row).toHaveCount(1);
  await expect(row).toContainText("Deposit");
  await expect(row).toContainText("+€1,234.50");
  await expect(cash).toHaveText(/Euro.*€1,234\.50/);

  // With a portfolio, the form offers it; forints are shown without decimals.
  const p: Portfolio = await (
    await page.request.post("/api/v1/portfolios", {
      data: { name: "Savings", currency: "HUF" },
    })
  ).json();
  await page.reload();
  await transactions.getByRole("button", { name: "Add transaction" }).click();
  await chooseType(sheet, "Deposit");
  const detailLabels = await sheet
    .getByText(/^(Date|Portfolio|Account)$/)
    .allTextContents();
  expect(detailLabels).toEqual(["Date", "Portfolio", "Account"]);
  await expect(sheet.getByLabel("Portfolio")).toHaveValue("");
  await sheet.getByLabel("Portfolio").selectOption(p.id);
  await sheet.getByLabel("Amount").fill("25000");
  await sheet.getByLabel("Currency").selectOption("HUF");
  await sheet.getByRole("button", { name: "Add deposit", exact: true }).click();
  await expect(sheet).toBeHidden();
  await expect(transactions.getByRole("listitem")).toHaveCount(2);
  await expect(cash).toHaveCount(2);
  await expect(cash.filter({ hasText: "HUF 25,000" })).toHaveCount(1);
  await expect(transactions.getByRole("listitem").first()).toContainText(
    "HUF 25,000",
  );

  const list = await (
    await page.request.get(`/api/v1/transactions?accountId=${a.id}`)
  ).json();
  expect(
    list.items.map((x: { portfolioId: string | null }) => x.portfolioId),
  ).toEqual([p.id, null]);
});

test("a withdrawal larger than the cash is refused with its reason, a smaller one lowers the cash, and an income asks where it went", async ({
  page,
}) => {
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", { data: { name: "Revolut" } })
  ).json();
  const a: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Spending", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  const today = todayIn("Europe/Budapest");
  const deposit = await page.request.post("/api/v1/transactions", {
    data: {
      type: "deposit",
      accountId: a.id,
      portfolioId: null,
      date: today,
      amount: { amount: "100", currency: "EUR" },
    },
  });
  expect(deposit.status()).toBe(201);

  await page.goto(`/accounts/${a.id}`);
  const cash = page
    .getByRole("region", { name: "Holdings" })
    .getByRole("listitem")
    .filter({ hasText: "Cash" });
  const transactions = page.getByRole("region", { name: "Transactions" });
  await expect(cash).toContainText("€100.00");
  await transactions.getByRole("button", { name: "Add transaction" }).click();
  const sheet = page.getByRole("dialog", { name: "Add transaction" });
  await chooseType(sheet, "Withdrawal");
  await sheet.getByLabel("Amount").fill("150");
  await sheet
    .getByRole("button", { name: "Add withdrawal", exact: true })
    .click();

  // The reason in plain words; the sheet stays open with what was typed.
  await expect(sheet.getByRole("alert")).toHaveText(
    /^Not enough cash\. On .*, Spending would be €50\.00 short in its cash without a portfolio\. Record a deposit by that day first\.$/,
  );
  await expect(
    sheet.getByRole("heading", { name: "Withdrawal" }),
  ).toBeVisible();
  await expect(sheet.getByLabel("Amount")).toHaveValue("150");
  await expect(cash).toContainText("€100.00");

  await sheet.getByLabel("Amount").fill("40");
  await sheet
    .getByRole("button", { name: "Add withdrawal", exact: true })
    .click();
  await expect(sheet).toBeHidden();
  await expect(cash).toHaveText(/€60\.00/);
  const row = transactions.getByRole("listitem").first();
  await expect(row).toContainText("Withdrawal");
  await expect(row).toContainText("−€40.00");

  // An income is paid out unless the user keeps it as cash; paid out, it leaves the cash as it is.
  await transactions.getByRole("button", { name: "Add transaction" }).click();
  await chooseType(sheet, "Income");
  const keepIncome = sheet.getByRole("switch", {
    name: "Keep the money in the account",
  });
  await expect(keepIncome).not.toBeChecked();
  await sheet.getByLabel("Amount").fill("7");
  await sheet.getByRole("button", { name: "Add income", exact: true }).click();
  await expect(sheet).toBeHidden();
  await expect(transactions.getByRole("listitem").first()).toContainText(
    /Income.*Paid out.*\+€7\.00/,
  );
  await expect(cash).toHaveText(/€60\.00/);

  await transactions.getByRole("button", { name: "Add transaction" }).click();
  await chooseType(sheet, "Income");
  await expect(keepIncome).not.toBeChecked();
  await keepIncome.check();
  await sheet.getByLabel("Amount").fill("5");
  await shot(page, "income");
  await sheet.getByRole("button", { name: "Add income", exact: true }).click();
  await expect(sheet).toBeHidden();
  await transactions.getByRole("button", { name: "Add transaction" }).click();
  await chooseType(sheet, "Fee");
  await sheet.getByLabel("Amount").fill("1.5");
  await sheet.getByRole("button", { name: "Add fee", exact: true }).click();
  await expect(sheet).toBeHidden();
  await expect(cash).toHaveText(/€63\.50/);
  await expect(transactions.getByRole("listitem").first()).toContainText(
    /Fee.*−€1\.50/,
  );
});

/** Tester's account Main at a new brokerage named brokerage, with a deposit of 100 and a withdrawal of 30, both today. */
async function accountWithCash(request: APIRequestContext, brokerage: string) {
  const b: Brokerage = await (
    await request.post("/api/v1/brokerages", { data: { name: brokerage } })
  ).json();
  const a: Account = await (
    await request.post("/api/v1/accounts", {
      data: { name: "Main", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  const date = todayIn("Europe/Budapest");
  for (const [type, amount] of [
    ["deposit", "100"],
    ["withdrawal", "30"],
  ]) {
    const res = await request.post("/api/v1/transactions", {
      data: {
        type,
        accountId: a.id,
        date,
        amount: { amount, currency: "EUR" },
      },
    });
    expect(res.status()).toBe(201);
  }
  return a;
}

test("a transaction is opened from its account, edited in the add form prefilled, and deleted, and the cash follows", async ({
  page,
}) => {
  const a = await accountWithCash(page.request, "OTP");
  await page.goto(`/accounts/${a.id}`);
  const cash = page
    .getByRole("region", { name: "Holdings" })
    .getByRole("listitem")
    .filter({ hasText: "Cash" });
  const transactions = page.getByRole("region", { name: "Transactions" });
  await expect(cash).toHaveText(/€70\.00/);

  await transactions.getByRole("link", { name: /Deposit/ }).click();
  await expect(page).toHaveURL(/\/transactions\/[0-9a-f-]+$/);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Deposit");
  const details = page.getByRole("region", { name: "Details" });
  await expect(details).toContainText("+€100.00");
  await expect(details).toContainText("Main · OTP");
  await expect(details).toContainText("No portfolio");
  // A deposit always settles in cash, so where it went is not said.
  await expect(details).not.toContainText("Where the income went");

  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Edit" }).click();
  const sheet = page.getByRole("dialog", { name: "Edit transaction" });
  await expect(sheet.getByRole("button", { name: /^Type/ })).toContainText(
    "Deposit",
  );
  await expect(sheet.getByLabel("Account")).toHaveValue(a.id);
  await expect(sheet.getByLabel("Amount")).toHaveValue("100.00");
  await expect(sheet.getByLabel("Currency")).toHaveValue("EUR");
  await expect(sheet.locator('input[name="date"]')).toHaveValue(
    todayIn("Europe/Budapest"),
  );
  await sheet.getByLabel("Amount").fill("150");
  await sheet.getByRole("button", { name: "Save" }).click();
  await expect(sheet).toBeHidden();
  await expect(details).toContainText("+€150.00");

  await up(page).click();
  await expect(cash).toHaveText(/€120\.00/);

  await transactions.getByRole("link", { name: /Withdrawal/ }).click();
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Delete" }).click();
  const confirm = page.getByRole("dialog", { name: "Delete transaction" });
  await confirm.getByRole("button", { name: "Delete" }).click();
  // Back on the account it was listed in, with the cash as it is now.
  await expect(page).toHaveURL(`/accounts/${a.id}`);
  await expect(cash).toHaveText(/€150\.00/);
  await expect(transactions.getByRole("listitem")).toHaveCount(1);
});

test("an edit of a deposit that changes only its date can be saved, and the transaction shows the new date", async ({
  page,
}) => {
  const a = await accountWithCash(page.request, "MKB");
  await page.goto(`/accounts/${a.id}`);
  const transactions = page.getByRole("region", { name: "Transactions" });
  await transactions.getByRole("link", { name: /Deposit/ }).click();
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Edit" }).click();
  const sheet = page.getByRole("dialog", { name: "Edit transaction" });
  const first = new Date(`${todayIn("Europe/Budapest")}T00:00:00Z`);
  first.setUTCDate(1);
  first.setUTCMonth(first.getUTCMonth() - 1);
  const earlier = `${first.toISOString().slice(0, 7)}-15`;
  const { locale } = await (await page.request.get("/api/v1/me")).json();
  await sheet.getByRole("button", { name: "Date Today" }).click();
  await sheet.getByRole("button", { name: "Previous month" }).click();
  await sheet
    .getByRole("button", { name: fullDayLabel(earlier, locale) })
    .click();

  const save = sheet.getByRole("button", { name: "Save" });
  await expect(save).toBeEnabled();
  await save.click();
  await expect(sheet).toBeHidden();
  await expect(page.getByRole("region", { name: "Details" })).toContainText(
    formatDate(earlier, locale),
  );
});

test("an edit of a deposit that changes only its type can be saved as a fee", async ({
  page,
}) => {
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", { data: { name: "CIB" } })
  ).json();
  const a: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Main", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  const deposit = async (amount: string) => {
    const res = await page.request.post("/api/v1/transactions", {
      data: {
        type: "deposit",
        accountId: a.id,
        date: todayIn("Europe/Budapest"),
        amount: { amount, currency: "EUR" },
      },
    });
    expect(res.status()).toBe(201);
    return res.json();
  };
  // Another deposit covers the cash the fee needs once this one becomes a fee.
  await deposit("200");
  const { id } = await deposit("100");

  await page.goto(`/transactions/${id}`);
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Edit" }).click();
  const sheet = page.getByRole("dialog", { name: "Edit transaction" });
  await sheet.getByRole("button", { name: /^Type/ }).click();
  await sheet.getByRole("button", { name: "Fee", exact: true }).click();

  const save = sheet.getByRole("button", { name: "Save" });
  await expect(save).toBeEnabled();
  await save.click();
  await expect(sheet).toBeHidden();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Fee");
  await expect(page.getByRole("region", { name: "Details" })).toContainText(
    "−€100.00",
  );
});

test("an edit of a deposit keeps another account and an earlier day when its type changes", async ({
  page,
}) => {
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", {
      data: { name: "Type Change" },
    })
  ).json();
  const first: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Main", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  const second: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Other", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  const res = await page.request.post("/api/v1/transactions", {
    data: {
      type: "deposit",
      accountId: first.id,
      date: todayIn("Europe/Budapest"),
      amount: { amount: "100", currency: "EUR" },
    },
  });
  expect(res.status()).toBe(201);
  const { id } = await res.json();

  await page.goto(`/transactions/${id}`);
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Edit" }).click();
  const sheet = page.getByRole("dialog", { name: "Edit transaction" });
  await sheet.getByLabel("Account").selectOption(second.id);
  const firstOfMonth = new Date(`${todayIn("Europe/Budapest")}T00:00:00Z`);
  firstOfMonth.setUTCDate(1);
  firstOfMonth.setUTCMonth(firstOfMonth.getUTCMonth() - 1);
  const earlier = `${firstOfMonth.toISOString().slice(0, 7)}-15`;
  const { locale } = await (await page.request.get("/api/v1/me")).json();
  await sheet.getByRole("button", { name: "Date Today" }).click();
  await sheet.getByRole("button", { name: "Previous month" }).click();
  await sheet
    .getByRole("button", { name: fullDayLabel(earlier, locale) })
    .click();
  await expect(sheet.locator('input[name="date"]')).toHaveValue(earlier);
  await sheet.getByRole("button", { name: /^Type/ }).click();
  await sheet.getByRole("button", { name: "Withdrawal", exact: true }).click();
  await expect(sheet.getByLabel("Account")).toHaveValue(second.id);
  await expect(sheet.locator('input[name="date"]')).toHaveValue(earlier);
});

test("deleting or lowering a deposit that a withdrawal needs is refused with its reason, and the sheet stays open", async ({
  page,
}) => {
  const a = await accountWithCash(page.request, "Raiffeisen");
  await page.goto(`/accounts/${a.id}`);
  await page
    .getByRole("region", { name: "Transactions" })
    .getByRole("link", { name: /Deposit/ })
    .click();
  const reason =
    /^Not enough cash\. On .*, Main would be €(30|10)\.00 short in its cash without a portfolio\. Record a deposit by that day first\.$/;

  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Delete" }).click();
  const confirm = page.getByRole("dialog", { name: "Delete transaction" });
  await confirm.getByRole("button", { name: "Delete" }).click();
  await expect(confirm.getByRole("alert")).toHaveText(reason);
  await expect(confirm.getByRole("alert")).toContainText("€30.00 short");
  await expect(confirm).toBeVisible();
  await confirm.getByRole("button", { name: "Close" }).click();

  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Edit" }).click();
  const sheet = page.getByRole("dialog", { name: "Edit transaction" });
  await sheet.getByLabel("Amount").fill("20");
  await sheet.getByRole("button", { name: "Save" }).click();
  await expect(sheet.getByRole("alert")).toHaveText(reason);
  await expect(sheet.getByRole("alert")).toContainText("€10.00 short");
  await expect(sheet.getByLabel("Amount")).toHaveValue("20");
  await expect(page.getByRole("region", { name: "Details" })).toContainText(
    "+€100.00",
  );
});

test("the Transactions screen opens from an account's See all, groups by month, pages as it scrolls, and keeps its chips in the address", async ({
  page,
}) => {
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", { data: { name: "K&H" } })
  ).json();
  const a: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "History", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  // A deposit 400 days ago that covers the rest, then 60 of mixed types, one every 6 days back from today; today's is a deposit, so This year always holds one.
  const today = todayIn("Europe/Budapest");
  const daysAgo = (n: number) => {
    const d = new Date(`${today}T00:00:00Z`);
    d.setUTCDate(d.getUTCDate() - n);
    return d.toISOString().slice(0, 10);
  };
  const types = ["withdrawal", "fee", "income", "deposit"];
  const rows = [
    { type: "deposit", date: daysAgo(400), amount: "10000" },
    ...Array.from({ length: 60 }, (_, i) => ({
      type: types[i % 4],
      date: daysAgo(59 * 6 - i * 6),
      amount: String(i + 1),
    })),
  ];
  for (const { type, date, amount } of rows) {
    const res = await page.request.post("/api/v1/transactions", {
      data: {
        type,
        accountId: a.id,
        date,
        amount: { amount, currency: "EUR" },
        settlement: type === "income" ? "cash" : null,
      },
    });
    expect(res.status()).toBe(201);
  }
  const thisYearsDeposits = rows.filter(
    (r) => r.type === "deposit" && r.date.startsWith(today.slice(0, 4)),
  ).length;

  // The account shows its latest five, and See all opens them all, with Wealth still marked.
  await page.goto(`/accounts/${a.id}`);
  const latest = page.getByRole("region", { name: "Transactions" });
  await expect(latest.getByRole("listitem")).toHaveCount(5);
  await latest.getByRole("link", { name: "See all" }).click();
  await expect(page).toHaveURL(`/transactions?accountId=${a.id}`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(
    "Transactions",
  );
  await expect(
    page
      .getByRole("navigation", { name: "Main" })
      .getByRole("link", { name: "Wealth" }),
  ).toHaveAttribute("aria-current", "page");

  // One card per month, newest first, headed by the month; the first page holds 50 and the rest come on scrolling.
  const list = page.getByRole("main").getByRole("region").getByRole("listitem");
  await expect(list).toHaveCount(50);
  const month = new Intl.DateTimeFormat("en-US", {
    month: "long",
    year: "numeric",
    timeZone: "UTC",
  }).format(new Date(`${today}T00:00:00Z`));
  await expect(page.getByRole("heading", { level: 2 }).first()).toHaveText(
    month,
    { ignoreCase: true },
  );
  await page
    .getByRole("button", { name: "Load more" })
    .scrollIntoViewIfNeeded();
  await expect(list).toHaveCount(61);
  await expect(page.getByRole("button", { name: "Load more" })).toHaveCount(0);

  // A chip changes the list at once and is announced as chosen; the address keeps it through a reload.
  const all = page.getByRole("radio", { name: "All", exact: true });
  await expect(all).toBeChecked();
  await page.getByRole("radio", { name: "Deposits" }).check();
  await page.getByRole("radio", { name: "This year" }).check();
  await expect(page.getByRole("radio", { name: "Deposits" })).toBeChecked();
  await expect(all).not.toBeChecked();
  await expect(page).toHaveURL(/type=deposits/);
  await expect(page).toHaveURL(/period=year/);
  await expect(list).toHaveCount(thisYearsDeposits);
  for (const row of await list.all())
    await expect(row).toContainText("Deposit");
  await page.reload();
  await expect(page.getByRole("radio", { name: "Deposits" })).toBeChecked();
  await expect(page.getByRole("radio", { name: "This year" })).toBeChecked();
  await expect(list).toHaveCount(thisYearsDeposits);

  // The back button from a transaction comes back to the same chips.
  await list.first().getByRole("link").click();
  await expect(page).toHaveURL(/\/transactions\/[0-9a-f-]+$/);
  await page.goBack();
  await expect(page.getByRole("radio", { name: "Deposits" })).toBeChecked();
  await expect(list).toHaveCount(thisYearsDeposits);

  // Filters that match nothing say so and offer to clear them, keeping the account.
  await page.getByRole("radio", { name: "Transfers" }).check();
  await expect(page.getByRole("main")).toContainText(
    "No transactions match these filters.",
  );
  await page.getByRole("button", { name: "Clear filters" }).click();
  await expect(page).toHaveURL(`/transactions?accountId=${a.id}`);
  await expect(all).toBeChecked();
  await expect(page.getByRole("radio", { name: "All time" })).toBeChecked();
  await expect(list).toHaveCount(50);

  // The server writes the screen in the user's number and date format.
  const patch = await page.request.patch("/api/v1/me", {
    data: { locale: "hu-HU" },
  });
  expect(patch.status()).toBe(200);
  await page.reload();
  await expect(page.getByRole("heading", { level: 2 }).first()).toHaveText(
    new Intl.DateTimeFormat("hu-HU", {
      month: "long",
      year: "numeric",
      timeZone: "UTC",
    }).format(new Date(`${today}T00:00:00Z`)),
  );
  await expect(list.first()).toContainText("60,00 EUR");
});

test("the transactions screen loads brokerages for its trail and portfolios only once Add is pressed", async ({
  page,
}) => {
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", { data: { name: "Magnet" } })
  ).json();
  const a: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Current", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  const fetched: string[] = [];
  page.on("request", (request) => {
    const { pathname } = new URL(request.url());
    if (pathname === "/api/v1/brokerages" || pathname === "/api/v1/portfolios")
      fetched.push(pathname);
  });

  await page.goto(`/transactions?accountId=${a.id}`);
  const transactions = page.getByRole("region", { name: "Transactions" });
  await expect(transactions).toContainText(
    "There are no transactions here yet.",
  );
  const add = transactions.getByRole("button", { name: "Add" });
  await expect(add).toBeVisible();
  await expect
    .poll(() => [...new Set(fetched)].sort())
    .toEqual(["/api/v1/brokerages"]);

  await add.click();
  const sheet = page.getByRole("dialog", { name: "Add transaction" });
  await expect(
    sheet.getByRole("button", { name: "Cash", exact: true }),
  ).toBeVisible();
  // No choice is highlighted before the user picks one.
  await expect(sheet.locator("button:focus")).toHaveCount(0);
  expect([...new Set(fetched)].sort()).toEqual([
    "/api/v1/brokerages",
    "/api/v1/portfolios",
  ]);
});

test("the date picker picks an earlier day and refuses a later one", async ({
  page,
}) => {
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", { data: { name: "Cofidis" } })
  ).json();
  const a: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Everyday", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  const today = todayIn("Europe/Budapest");
  await page.goto(`/accounts/${a.id}`);
  await page
    .getByRole("region", { name: "Transactions" })
    .getByRole("button", { name: "Add" })
    .click();
  const sheet = page.getByRole("dialog", { name: "Add transaction" });
  await chooseType(sheet, "Deposit");

  const first = new Date(`${today}T00:00:00Z`);
  first.setUTCDate(1);
  first.setUTCMonth(first.getUTCMonth() - 1);
  const earlier = `${first.toISOString().slice(0, 7)}-15`;
  const { locale } = await (await page.request.get("/api/v1/me")).json();
  await sheet.getByRole("button", { name: "Date Today" }).click();
  await expect(
    sheet.getByRole("button", { name: "Next month" }),
  ).toBeDisabled();
  await sheet.getByRole("button", { name: "Previous month" }).click();
  await sheet
    .getByRole("button", { name: fullDayLabel(earlier, locale) })
    .click();

  await expect(sheet.locator('input[name="date"]')).toHaveValue(earlier);
  await expect(
    sheet.getByRole("button", { name: fullDayLabel(earlier, locale) }),
  ).toHaveCount(0);
  await expect(sheet.getByRole("button", { name: "Date Today" })).toHaveCount(
    0,
  );
});

test("Back from a type's form shows its group, and an edit's Type row changes the form", async ({
  page,
}) => {
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", { data: { name: "Gránit" } })
  ).json();
  const a: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Main", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  await page.goto(`/accounts/${a.id}`);
  const transactions = page.getByRole("region", { name: "Transactions" });
  await transactions.getByRole("button", { name: "Add" }).click();
  const sheet = page.getByRole("dialog", { name: "Add transaction" });
  // The chooser opens on its groups; a group drills down to its types, and Back comes back.
  await expect(
    sheet.getByRole("button", { name: "Cash", exact: true }),
  ).toBeVisible();
  await expect(
    sheet.getByRole("button", { name: "Investments", exact: true }),
  ).toBeVisible();
  await expect(
    sheet.getByRole("button", { name: "Deposit", exact: true }),
  ).toHaveCount(0);
  await expect(
    sheet.getByRole("button", { name: "From plugins", exact: true }),
  ).toHaveCount(0);
  await sheet.getByRole("button", { name: "Cash", exact: true }).click();
  await expect(sheet.getByRole("heading", { name: "Cash" })).toHaveText("Cash");
  await expect(
    sheet.getByRole("button", { name: "Deposit", exact: true }),
  ).toBeVisible();
  // No choice is highlighted before the user picks one.
  await expect(sheet.locator("button:focus")).toHaveCount(0);
  await sheet.getByRole("button", { name: "Deposit", exact: true }).click();
  await sheet.getByRole("button", { name: "Back" }).click();
  await expect(
    sheet.getByRole("button", { name: "Deposit", exact: true }),
  ).toBeVisible();
  await expect(sheet.locator("button:focus")).toHaveCount(0);
  await sheet.getByRole("button", { name: "Back" }).click();
  await expect(
    sheet.getByRole("button", { name: "Cash", exact: true }),
  ).toBeVisible();
  await expect(sheet.locator("button:focus")).toHaveCount(0);
  await expect(
    sheet.getByRole("heading", { name: "Add transaction" }),
  ).toHaveText("Add transaction");
  await chooseType(sheet, "Deposit");
  await sheet.getByLabel("Amount").fill("10");
  await sheet.getByRole("button", { name: "Add deposit", exact: true }).click();
  await expect(sheet).toBeHidden();

  // An edit's Type row opens the chooser, and another type's form shows it.
  await transactions.getByRole("link", { name: /Deposit/ }).click();
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Edit" }).click();
  const edit = page.getByRole("dialog", { name: "Edit transaction" });
  await edit.getByRole("button", { name: /^Type/ }).click();
  await edit.getByRole("button", { name: "Fee", exact: true }).click();
  await expect(edit.getByRole("button", { name: /^Type/ })).toContainText(
    "Fee",
  );
});

test("a transaction is added from a portfolio's screen, into that portfolio, and shows there at once", async ({
  page,
}) => {
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", {
      data: { name: "Portfolio broker" },
    })
  ).json();
  const a: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Portfolio cash", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  const p: Portfolio = await (
    await page.request.post("/api/v1/portfolios", {
      data: { name: "Pension", currency: "EUR" },
    })
  ).json();
  const first = (await (await page.request.get("/api/v1/accounts")).json())
    .items[0].id;

  await page.goto(`/portfolios/${p.id}`);
  const transactions = page.getByRole("region", { name: "Transactions" });
  await transactions.getByRole("button", { name: "Add", exact: true }).click();
  const sheet = page.getByRole("dialog", { name: "Add transaction" });
  await chooseType(sheet, "Deposit");
  await expect(sheet.getByLabel("Account")).toHaveValue(first);
  await expect(sheet.getByLabel("Portfolio")).toHaveValue(p.id);

  await sheet.getByLabel("Account").selectOption(a.id);
  await sheet.getByLabel("Amount").fill("250");
  await sheet.getByRole("button", { name: "Add deposit", exact: true }).click();
  await expect(sheet).toBeHidden();
  await expect(transactions).toContainText("Deposit");
  await expect(transactions.getByRole("listitem")).toHaveCount(1);

  await transactions.getByRole("button", { name: "Add transaction" }).click();
  await expect(sheet).toBeVisible();
  await chooseType(sheet, "Deposit");
  await expect(sheet.getByLabel("Portfolio")).toHaveValue(p.id);
  await sheet.getByRole("button", { name: "Close" }).click();
  await expect(sheet).toBeHidden();
});

test("an edit's Type row opens on the current type's group, and Back shows the groups", async ({
  page,
}) => {
  const a = await accountWithCash(page.request, "Takarék");
  await page.goto(`/accounts/${a.id}`);
  await page
    .getByRole("region", { name: "Transactions" })
    .getByRole("link", { name: /Deposit/ })
    .click();
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Edit" }).click();
  const sheet = page.getByRole("dialog", { name: "Edit transaction" });
  await sheet.getByRole("button", { name: /^Type/ }).click();
  await expect(
    sheet.getByRole("button", { name: "Withdrawal", exact: true }),
  ).toBeVisible();
  await expect(
    sheet.getByRole("button", { name: "Buy", exact: true }),
  ).toHaveCount(0);
  await sheet.getByRole("button", { name: "Back" }).click();
  await expect(
    sheet.getByRole("button", { name: "Cash", exact: true }),
  ).toBeVisible();
  await expect(
    sheet.getByRole("button", { name: "Investments", exact: true }),
  ).toBeVisible();
  await expect(
    sheet.getByRole("button", { name: "From plugins", exact: true }),
  ).toHaveCount(0);
  await sheet.getByRole("button", { name: "Investments", exact: true }).click();
  await expect(
    sheet.getByRole("button", { name: "Buy", exact: true }),
  ).toBeVisible();
});
