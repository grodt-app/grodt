import { execFileSync } from "node:child_process";
import { type APIRequestContext, expect, test } from "@playwright/test";
import type {
  Account,
  Brokerage,
  Portfolio,
  Transaction,
  Transfer,
} from "../src/api.gen";
import { todayIn } from "../src/money";
import { chooseType } from "./chooser";
import { logIn } from "./session";
import { saveShot, shot } from "./shot";

test.beforeEach(({ page }) => logIn(page.request));

/** A new brokerage named brokerage with an account in EUR for each of names. */
async function accounts(
  request: APIRequestContext,
  brokerage: string,
  ...names: string[]
) {
  const b: Brokerage = await (
    await request.post("/api/v1/brokerages", { data: { name: brokerage } })
  ).json();
  const made: Account[] = [];
  for (const name of names)
    made.push(
      await (
        await request.post("/api/v1/accounts", {
          data: { name, brokerageId: b.id, currency: "EUR" },
        })
      ).json(),
    );
  return made;
}

/** A deposit of amount EUR today into account a and portfolio p (null for none). */
async function deposit(
  request: APIRequestContext,
  a: Account,
  p: Portfolio | null,
  amount: string,
) {
  const res = await request.post("/api/v1/transactions", {
    data: {
      type: "deposit",
      accountId: a.id,
      portfolioId: p?.id ?? null,
      date: todayIn("Europe/Budapest"),
      amount: { amount, currency: "EUR" },
    },
  });
  expect(res.status()).toBe(201);
}

test("cash moves between two portfolios of one account: the account's cash stays, each portfolio's changes", async ({
  page,
}) => {
  const [a] = await accounts(page.request, "Erste", "Main");
  const portfolio = async (name: string): Promise<Portfolio> =>
    (
      await page.request.post("/api/v1/portfolios", {
        data: { name, currency: "EUR" },
      })
    ).json();
  const fun = await portfolio("Fun");
  const savings = await portfolio("Savings");
  await deposit(page.request, a, fun, "100");

  await page.goto(`/accounts/${a.id}`);
  const cash = page
    .getByRole("region", { name: "Holdings" })
    .getByRole("listitem")
    .filter({ hasText: "Cash" });
  const transactions = page.getByRole("region", { name: "Transactions" });
  await expect(cash).toHaveText(/€100\.00/);
  await transactions.getByRole("button", { name: "Add transaction" }).click();
  const sheet = page.getByRole("dialog", { name: "Add transaction" });
  await chooseType(sheet, "Transfer");
  const from = sheet.getByRole("group", { name: "From" });
  const to = sheet.getByRole("group", { name: "To" });
  // From is the account on screen.
  await expect(from.getByLabel("Account")).toHaveValue(a.id);
  await expect(from.getByLabel("Portfolio")).toHaveValue("");
  await expect(sheet.getByLabel("Currency")).toHaveValue("EUR");

  // The same place on both sides is refused in words, beside To.
  await from.getByLabel("Portfolio").selectOption(fun.id);
  await to.getByLabel("Portfolio").selectOption(fun.id);
  await sheet.getByLabel("Amount").fill("30");
  await sheet
    .getByRole("button", { name: "Add transfer", exact: true })
    .click();
  await expect(to.getByLabel("Account")).toHaveAccessibleDescription(
    "Choose another account or portfolio: a transfer moves cash between two different places.",
  );
  // More than Fun holds is refused with the shortfall; the sheet stays open with what was typed.
  await to.getByLabel("Portfolio").selectOption(savings.id);
  await sheet.getByLabel("Amount").fill("130");
  await sheet
    .getByRole("button", { name: "Add transfer", exact: true })
    .click();
  await expect(sheet.getByRole("alert")).toHaveText(
    /^Not enough cash\. On .*, Main would be €30\.00 short in portfolio Fun\. Record a deposit by that day first\.$/,
  );
  await expect(sheet.getByLabel("Amount")).toHaveValue("130");

  await sheet.getByLabel("Amount").fill("30");
  await shot(page, "transfer");
  if (process.env.SCREENSHOTS_DIR) {
    await sheet.getByRole("button", { name: "Close" }).click();
    await expect(sheet).toBeHidden();
    const previous = page.viewportSize();
    await page.setViewportSize({ width: 390, height: 844 });
    for (const scheme of ["light", "dark"] as const) {
      await page.emulateMedia({ colorScheme: scheme });
      await transactions
        .getByRole("button", { name: "Add transaction" })
        .click();
      const phone = page.getByRole("dialog", { name: "Add transaction" });
      await chooseType(phone, "Transfer");
      await phone
        .getByRole("group", { name: "From" })
        .getByLabel("Portfolio")
        .selectOption(fun.id);
      await phone
        .getByRole("group", { name: "To" })
        .getByLabel("Portfolio")
        .selectOption(savings.id);
      await phone.getByLabel("Amount").fill("30");
      await saveShot(page, "transfer-phone", scheme);
      if (scheme === "light") {
        await phone.getByRole("button", { name: "Close" }).click();
        await expect(phone).toBeHidden();
      }
    }
    if (previous) await page.setViewportSize(previous);
    await page.emulateMedia({ colorScheme: null });
  }
  await sheet
    .getByRole("button", { name: "Add transfer", exact: true })
    .click();
  await expect(sheet).toBeHidden();
  await expect(cash).toHaveText(/€100\.00/);
  const rows = transactions.getByRole("listitem");
  await expect(rows).toHaveCount(3);
  await expect(
    rows.filter({ hasText: "Transfer out" }).filter({ hasText: "to Savings" }),
  ).toContainText("−€30.00");
  await expect(
    rows.filter({ hasText: "Transfer in" }).filter({ hasText: "from Fun" }),
  ).toContainText("+€30.00");

  await page.goto(`/portfolios/${fun.id}`);
  await expect(cash).toHaveText(/€70\.00/);
  await page.goto(`/portfolios/${savings.id}`);
  await expect(cash).toHaveText(/€30\.00/);

  // The Transfers chip shows both rows and nothing else.
  await page.goto(`/transactions?accountId=${a.id}`);
  await page.getByRole("radio", { name: "Transfers" }).check();
  const list = page.getByRole("main").getByRole("region").getByRole("listitem");
  await expect(list).toHaveCount(2);
  await expect(list.filter({ hasText: "Transfer" })).toHaveCount(2);
});

test("cash moves between two accounts; an edit from the receiving row changes both, and a delete from one row removes both", async ({
  page,
}) => {
  const [spending, savings] = await accounts(
    page.request,
    "OTP",
    "Spending",
    "Savings",
  );
  await deposit(page.request, spending, null, "100");

  await page.goto(`/accounts/${spending.id}`);
  const cash = page
    .getByRole("region", { name: "Holdings" })
    .getByRole("listitem")
    .filter({ hasText: "Cash" });
  const transactions = page.getByRole("region", { name: "Transactions" });
  await transactions.getByRole("button", { name: "Add transaction" }).click();
  const sheet = page.getByRole("dialog", { name: "Add transaction" });
  await chooseType(sheet, "Transfer");
  const from = sheet.getByRole("group", { name: "From" });
  const to = sheet.getByRole("group", { name: "To" });
  await expect(from.getByLabel("Account")).toHaveValue(spending.id);
  await to.getByLabel("Account").selectOption(savings.id);
  await sheet.getByLabel("Amount").fill("40");
  await sheet
    .getByRole("button", { name: "Add transfer", exact: true })
    .click();
  await expect(sheet).toBeHidden();
  await expect(cash).toHaveText(/€60\.00/);
  await expect(transactions.getByRole("listitem").first()).toContainText(
    /Transfer out.*to Savings · OTP.*−€40\.00/,
  );

  // The receiving row names where the cash came from and links to the other row.
  await page.goto(`/accounts/${savings.id}`);
  await expect(cash).toHaveText(/€40\.00/);
  await transactions.getByRole("link", { name: /Transfer in/ }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(
    "Transfer in",
  );
  const details = page.getByRole("region", { name: "Details" });
  await expect(details).toContainText("+€40.00");
  await expect(details).toContainText("Savings · OTP");
  await expect(
    details.getByRole("link", { name: "Spending · OTP · No portfolio" }),
  ).toBeVisible();

  // Edit opens the transfer form prefilled; the other row's side is shown but not changed here.
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Edit" }).click();
  const edit = page.getByRole("dialog", { name: "Edit transaction" });
  await expect(
    edit.getByText("Type", { exact: true }).locator(".."),
  ).toContainText("Transfer");
  await expect(
    edit.getByRole("group", { name: "From" }).getByLabel("Account"),
  ).toHaveValue(spending.id);
  await expect(
    edit.getByRole("group", { name: "From" }).getByLabel("Account"),
  ).toBeDisabled();
  await expect(
    edit.getByRole("group", { name: "To" }).getByLabel("Account"),
  ).toHaveValue(savings.id);
  await expect(edit.getByLabel("Amount")).toHaveValue("40.00");
  await shot(page, "transfer-edit");
  await edit.getByLabel("Amount").fill("45");
  await edit.getByRole("button", { name: "Save" }).click();
  await expect(edit).toBeHidden();
  await expect(details).toContainText("+€45.00");

  // Both rows changed.
  await details
    .getByRole("link", { name: "Spending · OTP · No portfolio" })
    .click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(
    "Transfer out",
  );
  await expect(details).toContainText("−€45.00");
  await expect(
    details.getByRole("link", { name: "Savings · OTP · No portfolio" }),
  ).toBeVisible();

  // Deleting this row says both go, and removes both.
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Delete" }).click();
  const confirm = page.getByRole("dialog", { name: "Delete transaction" });
  await expect(confirm).toContainText("Both its rows go");
  await confirm.getByRole("button", { name: "Delete" }).click();
  await expect(page).toHaveURL(`/accounts/${spending.id}`);
  await expect(cash).toHaveText(/€100\.00/);
  await expect(transactions.getByRole("listitem")).toHaveCount(1);
  await expect(transactions).not.toContainText("Transfer");
  await page.goto(`/accounts/${savings.id}`);
  await expect(transactions).toContainText(
    "This account has no transactions yet.",
  );
  await expect(cash).toHaveCount(0);
});

test("units an API client moved between two accounts are shown by quantity and symbol, and deleted as a pair", async ({
  page,
}) => {
  // The binary's subcommand adds an equity without a market-data provider (GRODT_BIN, DATA_DIR).
  const instrumentId = execFileSync(
    process.env.GRODT_BIN ?? "",
    ["create-instrument", "equity", "ASML", "XAMS", "EUR", "ASML Holding"],
    { encoding: "utf8" },
  ).trim();
  const [main, savings] = await accounts(
    page.request,
    "Revolut",
    "Main",
    "Savings",
  );
  await deposit(page.request, main, null, "100");
  const today = todayIn("Europe/Budapest");
  const buy = await page.request.post("/api/v1/transactions", {
    data: {
      type: "buy",
      accountId: main.id,
      date: today,
      instrumentId,
      quantity: "5",
      price: "10",
      settlement: "external",
    },
  });
  expect(buy.status()).toBe(201);
  const res = await page.request.post("/api/v1/transfers", {
    data: {
      from: { accountId: main.id, portfolioId: null },
      to: { accountId: savings.id, portfolioId: null },
      date: today,
      instrumentId,
      quantity: "3",
      price: "100",
    },
  });
  expect(res.status()).toBe(201);
  const pair: Transfer = await res.json();

  // A transfer of units moves no cash; its row shows the units, not money.
  await page.goto(`/accounts/${main.id}`);
  await expect(
    page
      .getByRole("region", { name: "Holdings" })
      .getByRole("listitem")
      .filter({ hasText: "Cash" }),
  ).toHaveText(/€100\.00/);
  const transactions = page.getByRole("region", { name: "Transactions" });
  await expect(
    transactions.getByRole("link", { name: /Transfer out/ }),
  ).toContainText(/to Savings · Revolut.*−3 ASML/);

  await page.goto(`/transactions?accountId=${savings.id}`);
  await page.getByRole("radio", { name: "Transfers" }).check();
  const list = page.getByRole("main").getByRole("region").getByRole("listitem");
  await expect(list).toHaveCount(1);
  await expect(list).toContainText(
    /Transfer in.*from Main · Revolut.*\+3 ASML/,
  );

  await page.goto(`/transactions/${pair.in.id}`);
  const details = page.getByRole("region", { name: "Details" });
  await expect(details).toContainText("Quantity+3 ASML");
  await expect(details).toContainText("ASML · ASML Holding");
  await expect(details).toContainText("Unit price€100.00");
  await expect(
    details.getByRole("link", { name: "Main · Revolut · No portfolio" }),
  ).toHaveAttribute("href", `/transactions/${pair.out.id}`);

  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Delete" }).click();
  const confirm = page.getByRole("dialog", { name: "Delete transaction" });
  await expect(confirm).toContainText("Both its rows go");
  await confirm.getByRole("button", { name: "Delete" }).click();
  await expect(page).toHaveURL(new RegExp(`/accounts/${savings.id}$`));
  const left: { items: Transaction[] } = await (
    await page.request.get(`/api/v1/transactions?instrumentId=${instrumentId}`)
  ).json();
  expect(left.items.map((x) => x.type)).toEqual(["buy"]);
});
