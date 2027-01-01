import { execFileSync } from "node:child_process";
import { cpSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { expect, type Page, test } from "@playwright/test";
import type { Account, Brokerage, Portfolio } from "../src/api.gen";
import { todayIn } from "../src/money";
import { chooseType } from "./chooser";
import { pickDay } from "./dates";
import { logIn } from "./session";
import { saveShot } from "./shot";

// A plugin's flow in Add transaction: the probe declares the entry "Probe bond", whose flow is the views
// flow-search and flow-buy and the action flow-buy (acceptance/testdata/probe/flow.go); a file action-flow-buy in its
// folder switches what the action answers. The tests share one server, the probe, and the account Bonds with €1,000,
// set up by the first.

const folder = join(process.env.PLUGINS_DIR ?? "", "probe");
const actionMode = (line: string) =>
  writeFileSync(join(folder, "action-flow-buy"), `${line}\n`);

let account = "";
const today = todayIn("Europe/Budapest");

// Tall enough that the screenshots show the whole sheet.
test.use({ viewport: { width: 1280, height: 1800 } });

test.beforeEach(({ page }) => logIn(page.request));

test.beforeAll(async ({ playwright }) => {
  const request = await playwright.request.newContext({
    baseURL: process.env.BASE_URL,
  });
  await logIn(request);
  cpSync(join("..", "acceptance", "testdata", "probe"), folder, {
    recursive: true,
  });
  const manifest = join(folder, "manifest.json");
  writeFileSync(
    manifest,
    JSON.stringify({
      ...JSON.parse(readFileSync(manifest, "utf8")),
      instrumentKinds: { "probe-bond": { valuation: "plugin" } },
      transactionEntries: {
        "probe-bond": { label: "Probe bond", view: "flow-search" },
      },
    }),
  );
  const arch = process.arch === "x64" ? "amd64" : process.arch;
  cpSync(
    process.env.PROBE_BIN ?? "",
    join(folder, "bin", `${process.platform}-${arch}`),
  );
  // The server picks up a new plugin folder within about two seconds.
  await expect
    .poll(
      async () =>
        (
          await request.post("/api/v1/plugins/probe/enable", {
            data: { acknowledged: true },
          })
        ).status(),
      { timeout: 10_000 },
    )
    .toBe(200);
  const b: Brokerage = await (
    await request.post("/api/v1/brokerages", { data: { name: "Treasury" } })
  ).json();
  const a: Account = await (
    await request.post("/api/v1/accounts", {
      data: { name: "Bonds", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  expect(
    (
      await request.post("/api/v1/transactions", {
        data: {
          type: "deposit",
          accountId: a.id,
          date: today,
          amount: { amount: "1000", currency: "EUR" },
        },
      })
    ).status(),
  ).toBe(201);
  account = a.id;
  await request.dispose();
});

/** Opens Add transaction on the account's screen, and returns the sheet. */
async function addTransaction(page: Page) {
  await page.goto(`/accounts/${account}`);
  await page
    .getByRole("region", { name: "Transactions" })
    .getByRole("button", { name: "Add transaction" })
    .click();
  return page.getByRole("dialog", { name: "Add transaction" });
}

/** Opens the probe's entry in Add transaction, and returns its frame. */
async function openFlow(page: Page) {
  const sheet = await addTransaction(page);
  await expect(
    sheet.getByRole("button", { name: "From plugins", exact: true }),
  ).toContainText("Probe");
  await chooseType(sheet, "Probe bond");
  const frame = sheet.getByRole("region", { name: "Probe (plugin)" });
  await expect(
    frame.getByRole("heading", { name: "Probe bonds" }),
  ).toBeVisible();
  return { sheet, frame };
}

/** The transactions of the account, as the API answers them. */
const ledger = async (page: Page) =>
  (
    await (
      await page.request.get(`/api/v1/transactions?accountId=${account}`)
    ).json()
  ).items as { type: string }[];

test("Add transaction lists the plugin's entry for the user who enabled it, and not for another", async ({
  page,
  browser,
}) => {
  const sheet = await addTransaction(page);
  const fromPlugins = sheet.getByRole("button", {
    name: "From plugins",
    exact: true,
  });
  await expect(fromPlugins).toContainText("Probe");
  await fromPlugins.click();
  await expect(
    sheet.getByRole("button", { name: "Probe bond", exact: true }),
  ).toHaveCount(1);

  execFileSync(process.env.GRODT_BIN ?? "", ["create-user", "Eve"], {
    input: "eve-password-for-tests\n",
  });
  const eve = await (await browser.newContext()).newPage();
  expect(
    (
      await eve.request.post("/api/v1/session", {
        data: { username: "Eve", password: "eve-password-for-tests" },
      })
    ).status(),
  ).toBe(201);
  await eve.request.patch("/api/v1/me", {
    data: { homeCurrency: "EUR", timeZone: "Europe/Budapest" },
  });
  const b: Brokerage = await (
    await eve.request.post("/api/v1/brokerages", { data: { name: "Erste" } })
  ).json();
  const a: Account = await (
    await eve.request.post("/api/v1/accounts", {
      data: { name: "Eve's", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  await eve.goto(`/accounts/${a.id}`);
  const entries = eve.waitForResponse("**/api/v1/ui");
  // Her account has no transactions yet, so its section offers only "Add".
  await eve
    .getByRole("region", { name: "Transactions" })
    .getByRole("button", { name: "Add", exact: true })
    .click();
  expect((await (await entries).json()).transactionEntries).toEqual([]);
  const dialog = eve.getByRole("dialog", { name: "Add transaction" });
  // The core's groups, and no plugin's entry.
  for (const name of ["Cash", "Investments"])
    await expect(dialog.getByRole("button", { name, exact: true })).toHaveCount(
      1,
    );
  await expect(
    dialog.getByRole("button", { name: "From plugins", exact: true }),
  ).toHaveCount(0);
  await expect(
    dialog.getByRole("button", { name: "Probe bond", exact: true }),
  ).toHaveCount(0);
  await dialog.getByRole("button", { name: "Cash", exact: true }).click();
  for (const name of ["Deposit", "Withdrawal", "Income", "Fee", "Transfer"])
    await expect(dialog.getByRole("button", { name, exact: true })).toHaveCount(
      1,
    );
  await dialog.getByRole("button", { name: "Back" }).click();
  await dialog
    .getByRole("button", { name: "Investments", exact: true })
    .click();
  for (const name of ["Buy", "Sell", "Transfer of units"])
    await expect(dialog.getByRole("button", { name, exact: true })).toHaveCount(
      1,
    );
  await eve.context().close();
});

test("the flow searches as the user types, shows a live total, shows field errors and messages, and its buy closes the dialog and shows in the account", async ({
  page,
}) => {
  const { sheet, frame } = await openFlow(page);
  await expect(frame).toContainText(`Params: accountId=${account}`);
  const rows = frame.getByRole("listitem");
  await expect(rows).toHaveCount(3);
  await frame.getByLabel("Search").fill("2035");
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText("PB2035");
  await expect(frame).toContainText("Values: query=2035");
  await saveShot(page, "flow-search");
  await frame.getByLabel("Search").fill("");
  await expect(rows).toHaveCount(3);

  await frame.getByRole("button", { name: /PB2030/ }).click();
  await expect(
    frame.getByRole("heading", { name: "Probe Bond 2030" }),
  ).toBeVisible();
  await expect(frame.getByLabel("Price")).toHaveValue("100");
  await expect(
    frame.getByRole("button", { name: "Date Choose a date" }),
  ).toBeVisible();
  await expect(frame.getByLabel("Paid from")).toHaveValue("cash");
  // The flow's account; the user has no portfolio, so the portfolio field is not shown.
  await expect(frame.getByLabel("Account", { exact: true })).toHaveValue(
    account,
  );
  await expect(frame.getByLabel("Portfolio", { exact: true })).toHaveCount(0);
  // Typed slowly, so that the live total arrives, over the form, between the keys: the field keeps its focus.
  const units = frame.getByLabel("Units");
  await units.pressSequentially("2.5", { delay: 800 });
  await expect(units).toHaveValue("2.5");
  await expect(units).toBeFocused();
  await expect(frame.getByText("Total").locator("..")).toHaveText(
    "Total€250.00",
  );
  await frame.getByLabel("Price").fill("99.995");
  await pickDay(frame, "Date", today, today);
  // 2.5 × 99.995, rounded by the plugin and written by the core, without anything being bought.
  await expect(frame.getByText("Total").locator("..")).toHaveText(
    "Total€249.99",
  );
  await expect(frame).toContainText(
    `Values: accountId=${account}, date=${today}, price=99.995, settlement=cash, units=2.5`,
  );
  await saveShot(page, "flow-live-total");
  expect(await ledger(page)).toHaveLength(1);

  // What the user's format cannot read is said beside its field, and not sent.
  await frame.getByLabel("Units").fill("2,5");
  await frame.getByRole("button", { name: "Buy" }).click();
  await expect(frame.getByLabel("Units")).toHaveAccessibleDescription(
    "Enter a number, such as 1234.5.",
  );
  // The plugin's field error, beside its field.
  await frame.getByLabel("Units").fill("0");
  await frame.getByRole("button", { name: "Buy" }).click();
  await expect(frame.getByLabel("Units")).toHaveAccessibleDescription(
    "Must be more than zero.",
  );
  await expect(frame.getByLabel("Units")).toHaveAttribute(
    "aria-invalid",
    "true",
  );
  await expect(frame).toContainText("units=0"); // the live form caught up, for the screenshot
  await saveShot(page, "flow-field-error");
  // The plugin's message: the cash guard refused its batch.
  await frame.getByLabel("Units").fill("20");
  await frame.getByRole("button", { name: "Buy" }).click();
  await expect(frame.getByRole("status")).toContainText(/^Not bought: /);
  await expect(frame).toContainText("units=20");
  await saveShot(page, "flow-message");
  expect(await ledger(page)).toHaveLength(1);

  await frame.getByLabel("Units").fill("2.5");
  await frame.getByRole("button", { name: "Buy" }).click();
  await expect(sheet).toBeHidden();
  // The account's screen shows it at once, as after the core's own forms.
  await expect(
    page
      .getByRole("region", { name: "Holdings" })
      .getByRole("listitem")
      .filter({ hasText: "Cash" }),
  ).toContainText("€750.01");
  await expect(
    page.getByRole("region", { name: "Transactions" }).getByRole("link", {
      name: /Buy/,
    }),
  ).toContainText(/PB2030.*−€249\.99/);
  await saveShot(page, "flow-after-buy");
  // The Holdings tab lists it too.
  await page
    .getByRole("navigation", { name: "Main" })
    .getByRole("link", { name: "Holdings" })
    .click();
  const holding = page
    .getByRole("region", { name: "Holdings" })
    .getByRole("link", { name: /Probe Bond 2030/ });
  await expect(holding).toContainText("2.5 × PB2030");
});

test("decimal and date fields follow the user's number and date format, and the plugin receives exact values", async ({
  page,
}) => {
  const locale = (l: string) =>
    page.request.patch("/api/v1/me", { data: { locale: l } });
  expect((await locale("de-DE")).status()).toBe(200);
  try {
    const { frame } = await openFlow(page);
    await frame.getByRole("button", { name: /PB2035/ }).click();
    await expect(frame.getByLabel("Price")).toHaveValue("95,5");
    await frame.getByLabel("Units").fill("1.234,5");
    await pickDay(frame, "Date", "2026-11-20", today);
    await expect(frame).toContainText(
      `Values: accountId=${account}, date=2026-11-20, price=95.5, settlement=cash, units=1234.5`,
    );
    // 1234.5 × 95.5 = 117894.75, in the user's format.
    await expect(frame.getByText("Total").locator("..")).toHaveText(
      "Total117.894,75 €",
    );
    await saveShot(page, "flow-de-DE");
    await frame.getByLabel("Units").fill("12.50");
    await frame.getByRole("button", { name: "Buy" }).click();
    await expect(frame.getByLabel("Units")).toHaveAccessibleDescription(
      "Enter a number, such as 1234,5.",
    );
  } finally {
    await locale("en-GB");
  }
});

test("an action's result can show another view or the view afresh, and a failing action says so", async ({
  page,
}) => {
  const { frame } = await openFlow(page);
  await frame.getByRole("button", { name: /PB2030/ }).click();
  try {
    actionMode('result {"type":"refresh"}');
    await frame.getByLabel("Units").fill("3");
    await pickDay(frame, "Date", today, today);
    await expect(frame).toContainText("units=3");
    await frame.getByRole("button", { name: "Buy" }).click();
    await expect(frame).toContainText("Values: none");
    await expect(frame.getByLabel("Units")).toHaveValue("");
    await expect(
      frame.getByRole("button", { name: "Date Choose a date" }),
    ).toBeVisible();

    actionMode("fail the catalogue is closed");
    await frame.getByLabel("Units").fill("3");
    await pickDay(frame, "Date", today, today);
    await frame.getByRole("button", { name: "Buy" }).click();
    await expect(frame.getByRole("alert")).toHaveText(
      "The plugin failed: the catalogue is closed",
    );
    await saveShot(page, "flow-action-failed");

    actionMode(
      `result {"type":"view","view":"flow-search","params":{"accountId":"${account}"}}`,
    );
    await frame.getByRole("button", { name: "Buy" }).click();
    await expect(
      frame.getByRole("heading", { name: "Probe bonds" }),
    ).toBeVisible();
    await frame.getByRole("button", { name: "Back" }).click();
    await expect(
      frame.getByRole("heading", { name: "Probe Bond 2030" }),
    ).toBeVisible();
  } finally {
    rmSync(join(folder, "action-flow-buy"), { force: true });
  }
  expect(await ledger(page)).toHaveLength(2);
});

test("the account and portfolio fields offer the user's own, start on the flow's, and the buy is made in the ones chosen", async ({
  page,
  browser,
}) => {
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", { data: { name: "Erste" } })
  ).json();
  const savings: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Savings", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  const pension: Portfolio = await (
    await page.request.post("/api/v1/portfolios", {
      data: { name: "Pension", currency: "EUR" },
    })
  ).json();
  // Mallory's account and portfolio, which no form of Adam's may offer or send.
  execFileSync(process.env.GRODT_BIN ?? "", ["create-user", "Mallory"], {
    input: "mallory-password-for-tests\n",
  });
  const mallory = (await browser.newContext()).request;
  expect(
    (
      await mallory.post("/api/v1/session", {
        data: { username: "Mallory", password: "mallory-password-for-tests" },
      })
    ).status(),
  ).toBe(201);
  const mb: Brokerage = await (
    await mallory.post("/api/v1/brokerages", { data: { name: "Mal's" } })
  ).json();
  const malloryAccount: Account = await (
    await mallory.post("/api/v1/accounts", {
      data: { name: "Mallory's", brokerageId: mb.id, currency: "EUR" },
    })
  ).json();
  const malloryPortfolio: Portfolio = await (
    await mallory.post("/api/v1/portfolios", {
      data: { name: "Mallory's plans", currency: "EUR" },
    })
  ).json();

  // Add transaction opened from Savings for Pension: the flow's account and portfolio are chosen.
  await page.goto(
    `/transactions?accountId=${savings.id}&portfolioId=${pension.id}`,
  );
  await page
    .getByRole("region", { name: "Transactions" })
    .getByRole("button", { name: "Add", exact: true })
    .click();
  const sheet = page.getByRole("dialog", { name: "Add transaction" });
  await expect(
    sheet.getByRole("button", { name: "From plugins", exact: true }),
  ).toContainText("Probe");
  await chooseType(sheet, "Probe bond");
  const frame = sheet.getByRole("region", { name: "Probe (plugin)" });
  await frame.getByRole("button", { name: /PB2035/ }).click();
  const accountField = frame.getByLabel("Account", { exact: true });
  const portfolioField = frame.getByLabel("Portfolio", { exact: true });
  await expect(accountField).toHaveValue(savings.id);
  await expect(accountField.locator("option")).toHaveText([
    "Bonds · Treasury",
    "Savings · Erste",
  ]);
  await expect(portfolioField).toHaveValue(pension.id);
  await expect(portfolioField.locator("option")).toHaveText([
    "No portfolio",
    "Pension",
  ]);

  // Another account than the flow's: the plugin receives the ids chosen, and buys there.
  await accountField.selectOption({ label: "Bonds · Treasury" });
  await frame.getByLabel("Units").fill("2");
  await pickDay(frame, "Date", today, today);
  await frame.getByLabel("Paid from").selectOption("external");
  await expect(frame).toContainText(
    `Values: accountId=${account}, date=${today}, portfolioId=${pension.id}, price=95.5, settlement=external, units=2`,
  );
  await saveShot(page, "flow-account-portfolio");
  await frame.getByRole("button", { name: "Buy" }).click();
  await expect(sheet).toBeHidden();
  const bought = await (
    await page.request.get(
      `/api/v1/transactions?accountId=${account}&portfolioId=${pension.id}&type=buy`,
    )
  ).json();
  expect(bought.items).toHaveLength(1);
  expect(bought.items[0].amount).toEqual({ amount: "191.00", currency: "EUR" });

  // A plugin's default that is not one of the user's own is not chosen: the flow's account, and no portfolio.
  writeFileSync(
    join(folder, "view-flow-buy"),
    `nodes ${JSON.stringify([
      {
        type: "Form",
        props: {
          children: [
            {
              type: "AccountField",
              props: {
                name: "accountId",
                label: [{ text: "Account" }],
                defaultValue: malloryAccount.id,
              },
            },
            {
              type: "PortfolioField",
              props: {
                name: "portfolioId",
                label: [{ text: "Portfolio" }],
                defaultValue: malloryPortfolio.id,
              },
            },
          ],
        },
      },
    ])}\n`,
  );
  try {
    const { frame } = await openFlow(page);
    await frame.getByRole("button", { name: /PB2030/ }).click();
    await expect(frame.getByLabel("Account", { exact: true })).toHaveValue(
      account,
    );
    await expect(frame.getByLabel("Portfolio", { exact: true })).toHaveValue(
      "",
    );
  } finally {
    rmSync(join(folder, "view-flow-buy"), { force: true });
  }
  // Sent anyway, another user's ids are refused before the plugin is called.
  for (const [name, id, message] of [
    ["accountId", malloryAccount.id, "must be one of your accounts"],
    ["portfolioId", malloryPortfolio.id, "must be one of your portfolios"],
  ]) {
    const refused = await page.request.post(
      "/api/v1/plugins/probe/actions/flow-buy",
      {
        data: {
          params: { series: "PB2030" },
          values: { accountId: account, [name]: id, units: "1", date: today },
          flowKey: `mallory-${name}`,
        },
      },
    );
    expect(refused.status()).toBe(422);
    expect((await refused.json()).error.fields).toEqual({
      [`values.${name}`]: message,
    });
  }
  await mallory.dispose();
});

test("a date field without a value starts empty, and a required one refuses the submit until it is filled", async ({
  page,
}) => {
  const actions: string[] = [];
  page.on("request", (r) => {
    if (r.url().includes("/actions/")) actions.push(r.url());
  });
  const { sheet, frame } = await openFlow(page);
  await frame.getByRole("button", { name: /PB2035/ }).click();
  await expect(
    frame.getByRole("button", { name: "Date Choose a date" }),
  ).toBeVisible();
  await frame.getByLabel("Units").fill("1");
  // Left out of the values while empty.
  await expect(frame).toContainText(
    `Values: accountId=${account}, price=95.5, settlement=cash, units=1`,
  );
  const buy = frame.getByRole("button", { name: "Buy" });
  await expect(buy).toBeDisabled();
  await expect(
    frame.getByRole("heading", { name: "Probe Bond 2035" }),
  ).toBeVisible();
  await saveShot(page, "flow-date-empty");
  await pickDay(frame, "Date", today, today);
  await expect(buy).toBeEnabled();
  await buy.click();
  await expect(sheet).toBeHidden();
  // Nothing was sent before the date was filled.
  expect(actions).toHaveLength(1);
});

test("the same buy in two opened flows is two buys, and a double click or a retry in one flow is one", async ({
  page,
}) => {
  const keys: string[] = [];
  let loseAnswer = false;
  await page.route(
    "**/api/v1/plugins/probe/actions/flow-buy",
    async (route) => {
      keys.push(route.request().postDataJSON().flowKey);
      if (loseAnswer) {
        // The plugin buys, but its answer is lost on the way back.
        loseAnswer = false;
        await route.fetch();
        await route.abort();
      } else await route.continue();
    },
  );
  const buys = async () =>
    (await ledger(page)).filter((t) => t.type === "buy").length;
  const before = await buys();
  /** Opens the flow and fills the same buy of PB2035. */
  const fill = async () => {
    const opened = await openFlow(page);
    await opened.frame.getByRole("button", { name: /PB2035/ }).click();
    await opened.frame.getByLabel("Units").fill("1");
    await pickDay(opened.frame, "Date", today, today);
    return opened;
  };

  for (let i = 0; i < 2; i++) {
    const { sheet, frame } = await fill();
    await frame.getByRole("button", { name: "Buy" }).click();
    await expect(sheet).toBeHidden();
  }
  expect(await buys()).toBe(before + 2);
  expect(keys).toHaveLength(2);
  expect(keys[0]).not.toBe(keys[1]);

  {
    const { sheet, frame } = await fill();
    await frame.getByRole("button", { name: "Buy" }).dblclick();
    await expect(sheet).toBeHidden();
  }
  expect(await buys()).toBe(before + 3);

  {
    const { sheet, frame } = await fill();
    loseAnswer = true;
    const sent = keys.length;
    await frame.getByRole("button", { name: "Buy" }).click();
    await expect(frame.getByRole("alert")).toBeVisible();
    await saveShot(page, "flow-answer-lost");
    expect(await buys()).toBe(before + 4);
    await frame.getByRole("button", { name: "Buy" }).click();
    await expect(sheet).toBeHidden();
    expect(await buys()).toBe(before + 4);
    expect(keys.slice(sent)).toEqual([keys[sent], keys[sent]]);
  }
  for (const key of keys) expect(key).toMatch(/^[0-9a-f]{32}$/);
});
