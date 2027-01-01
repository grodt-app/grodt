import { execFileSync } from "node:child_process";
import { cpSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import {
  type APIRequestContext,
  expect,
  type Page,
  test,
} from "@playwright/test";
import type { Account, Brokerage, Transaction } from "../src/api.gen";
import { todayIn } from "../src/money";
import { chooseType, pickInstrument } from "./chooser";
import { logIn } from "./session";
import { shot } from "./shot";

// The transaction form with units of a plugin-valued kind: the probe declares the kind probe-bond, valued by
// itself, and creates its instrument PB2030 in euros. Its price is a percentage of par, so a buy, a sell and a transfer
// of units of it carry their amount as typed, not quantity × price. The tests share one server and the instrument.

const today = todayIn("Europe/Budapest");
let bond = "";

// Tall enough that the screenshots show the whole sheet.
test.use({ viewport: { width: 1280, height: 1800 } });

test.beforeEach(({ page }) => logIn(page.request));

test.beforeAll(async ({ playwright }) => {
  const request = await playwright.request.newContext({
    baseURL: process.env.BASE_URL,
  });
  await logIn(request);
  const folder = join(process.env.PLUGINS_DIR ?? "", "probe");
  cpSync(join("..", "acceptance", "testdata", "probe"), folder, {
    recursive: true,
  });
  const manifest = join(folder, "manifest.json");
  writeFileSync(
    manifest,
    JSON.stringify({
      ...JSON.parse(readFileSync(manifest, "utf8")),
      instrumentKinds: { "probe-bond": { valuation: "plugin" } },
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
  // The probe creates the instrument through the SDK, for the user, who sees it from then on.
  const res = await request.post("/api/v1/plugins/probe/routes/instrument", {
    data: {
      kind: "probe-bond",
      symbol: "PB2030",
      currency: "EUR",
      name: "Probe Bond 2030",
    },
  });
  expect(res.status()).toBe(200);
  bond = (await res.json()).id;
  await request.dispose();
});

/** A new brokerage named brokerage with an account in EUR for each of names, the first with €2,000 of cash. */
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
  await post(request, {
    type: "deposit",
    accountId: made[0].id,
    amount: { amount: "2000", currency: "EUR" },
  });
  return made;
}

/** A transaction an API client records today. */
async function post(request: APIRequestContext, data: Record<string, unknown>) {
  const res = await request.post("/api/v1/transactions", {
    data: { date: today, ...data },
  });
  expect(res.status()).toBe(201);
  return (await res.json()) as Transaction;
}

/** The names the chooser gives the types these screens add. */
const typeNames: Record<string, string> = {
  buy: "Buy",
  sell: "Sell",
  units: "Transfer of units",
};

/** Opens the Add transaction sheet of the account on screen with type chosen. */
async function addTransaction(page: Page, type: string) {
  await page
    .getByRole("region", { name: "Transactions" })
    .getByRole("button", { name: "Add transaction" })
    .click();
  const sheet = page.getByRole("dialog", { name: "Add transaction" });
  await chooseType(sheet, typeNames[type]);
  return sheet;
}

/** Opens the More menu of the Transaction screen of id and chooses action. */
async function onTransaction(page: Page, id: string, action: string) {
  await page.goto(`/transactions/${id}`);
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: action }).click();
}

/** The account's rows of type, newest first, as the API answers them. */
const rows = async (page: Page, account: Account, type: string) =>
  (
    await (
      await page.request.get(
        `/api/v1/transactions?accountId=${account.id}&type=${type}`,
      )
    ).json()
  ).items as Transaction[];

test("a buy and a sell of a plugin-valued holding ask for the amount paid and received, keep Add buy disabled until it is typed, and an edit keeps it unless changed", async ({
  page,
}) => {
  // An equity, bought by an API client from outside the account, so that the user sees it.
  const xyz = execFileSync(
    process.env.GRODT_BIN ?? "",
    ["create-instrument", "equity", "XYZ", "XETR", "EUR", "XYZ Corp"],
    { encoding: "utf8" },
  ).trim();
  const [main] = await accounts(page.request, "Erste", "Main");
  await post(page.request, {
    type: "buy",
    accountId: main.id,
    instrumentId: xyz,
    quantity: "2",
    price: "50",
    settlement: "external",
  });
  await page.goto(`/accounts/${main.id}`);
  const cash = page
    .getByRole("region", { name: "Holdings" })
    .getByRole("listitem")
    .filter({ hasText: "Cash" });
  const transactions = page.getByRole("region", { name: "Transactions" });

  const buy = await addTransaction(page, "buy");
  // An equity's amount is quantity × price, as before.
  await pickInstrument(buy, "XYZ · XETR · EUR");
  await expect(
    buy.getByRole("heading", { name: "Buy XYZ", exact: true }),
  ).toBeVisible();
  await buy.getByLabel("Quantity").fill("10");
  await buy.getByRole("radio", { name: "Per unit" }).check();
  await buy.getByLabel("Unit price · EUR").fill("100.35");
  await expect(
    buy.getByText("Total paid", { exact: true }).locator(".."),
  ).toContainText("1003.50 EUR");
  await expect(buy.getByLabel("Amount paid · EUR")).toHaveCount(0);
  // The bond's is the cash paid, typed. Back to the pick page and choose it: another instrument clears the amounts.
  await buy.getByRole("button", { name: "Back" }).click();
  await expect(
    buy.getByRole("heading", { name: "Buy", exact: true }),
  ).toBeVisible();
  await pickInstrument(buy, "PB2030 · EUR");
  await expect(
    buy.getByRole("heading", { name: "Buy PB2030", exact: true }),
  ).toBeVisible();
  await expect(buy.getByText("Probe Bond 2030", { exact: true })).toBeVisible();
  await expect(buy.getByRole("radio", { name: "Per unit" })).toHaveCount(0);
  const paid = buy.getByLabel("Amount paid · EUR");
  await expect(paid).toHaveValue("");
  await expect(paid).toHaveAccessibleDescription("");
  await buy.getByLabel("Quantity").fill("10");
  await expect(buy.getByLabel("Unit price")).toHaveAttribute(
    "placeholder",
    "0",
  );
  await buy.getByLabel("Unit price").fill("100.35");
  const addBuy = buy.getByRole("button", { name: "Add buy" });
  await expect(addBuy).toBeDisabled();
  await paid.fill("1003.50");
  await expect(addBuy).toBeEnabled();
  await buy.getByRole("switch", { name: "Use the account's cash" }).check();
  await shot(page, "bond-buy");
  await addBuy.click();
  await expect(buy).toBeHidden();
  await expect(cash).toHaveText(/€996\.50/);
  await expect(
    transactions.getByRole("link", { name: /Buy/ }).filter({
      hasText: "PB2030",
    }),
  ).toContainText(/−€1,003\.50/);

  const sell = await addTransaction(page, "sell");
  await pickInstrument(sell, "PB2030 · EUR");
  await expect(
    sell.getByRole("heading", { name: "Sell PB2030", exact: true }),
  ).toBeVisible();
  await sell.getByLabel("Quantity").fill("2");
  await sell.getByLabel("Unit price").fill("101");
  const received = sell.getByLabel("Amount received · EUR");
  const addSale = sell.getByRole("button", { name: "Add sale" });
  await expect(addSale).toBeDisabled();
  await received.fill("203.1");
  await expect(addSale).toBeEnabled();
  await sell
    .getByRole("switch", { name: "Keep the money in the account" })
    .check();
  await addSale.click();
  await expect(sell).toBeHidden();
  await expect(cash).toHaveText(/€1,199\.60/);
  await expect(transactions.getByRole("link", { name: /Sell/ })).toContainText(
    /PB2030.*\+€203\.10/,
  );

  // An edit shows the stored amount, and keeps it when another field changes.
  const [bought] = (await rows(page, main, "buy")).filter(
    (x) => x.instrumentId === bond,
  );
  await onTransaction(page, bought.id, "Edit");
  let edit = page.getByRole("dialog", { name: "Edit transaction" });
  await expect(edit.getByLabel("Amount paid · EUR")).toHaveValue("1003.50");
  await edit.getByLabel("Quantity").fill("11");
  await shot(page, "bond-buy-edit");
  await edit.getByRole("button", { name: "Save" }).click();
  await expect(edit).toBeHidden();
  const details = page.getByRole("region", { name: "Details" });
  await expect(details).toContainText("Amount−€1,003.50");
  await expect(details).toContainText("Quantity11");
  await onTransaction(page, bought.id, "Edit");
  edit = page.getByRole("dialog", { name: "Edit transaction" });
  await edit.getByLabel("Amount paid · EUR").fill("1104");
  await edit.getByRole("button", { name: "Save" }).click();
  await expect(edit).toBeHidden();
  await expect(details).toContainText("Amount−€1,104.00");
  await page.goto(`/accounts/${main.id}`);
  await expect(cash).toHaveText(/€1,099\.10/);
});

test("a transfer of units of a plugin-valued holding asks what the units are worth, both rows show it, and an edit keeps it unless changed", async ({
  page,
}) => {
  const [main, second] = await accounts(page.request, "OTP", "Main", "Second");
  await post(page.request, {
    type: "buy",
    accountId: main.id,
    instrumentId: bond,
    quantity: "10",
    price: "100",
    amount: { amount: "1000", currency: "EUR" },
    settlement: "cash",
  });
  await page.goto(`/accounts/${main.id}`);

  const move = await addTransaction(page, "units");
  await pickInstrument(move, "PB2030 · EUR");
  await expect(
    move.getByRole("heading", { name: "Transfer of units", exact: true }),
  ).toBeVisible();
  await move.getByLabel("Quantity").fill("4");
  await move.getByLabel("Unit price").fill("101");
  await move
    .getByRole("group", { name: "To" })
    .getByLabel("Account")
    .selectOption(second.id);
  // Not quantity × price: what the units are worth, typed.
  await expect(move.getByLabel("Unit price")).toHaveAccessibleDescription("");
  const worth = move.getByLabel("What the units are worth");
  await expect(worth).toHaveValue("");
  await expect(worth).toHaveAttribute("placeholder", "0");
  await expect(worth).toHaveAccessibleDescription("");
  const addTransfer = move.getByRole("button", {
    name: "Add transfer",
    exact: true,
  });
  await expect(addTransfer).toBeDisabled();
  await shot(page, "bond-units-missing-amount");
  await worth.fill("410.2");
  await expect(addTransfer).toBeEnabled();
  await shot(page, "units-bond");
  await addTransfer.click();
  await expect(move).toBeHidden();
  const transactions = page.getByRole("region", { name: "Transactions" });
  await expect(
    transactions.getByRole("link", { name: /Transfer out/ }),
  ).toContainText(/to Second · OTP.*−4 PB2030/);
  // Moving units moves no cash: 2000 − 1000.
  await expect(
    page
      .getByRole("region", { name: "Holdings" })
      .getByRole("listitem")
      .filter({ hasText: "Cash" }),
  ).toHaveText(/€1,000\.00/);

  // Both rows show what the units are worth.
  const [out] = await rows(page, main, "transferOut");
  await page.goto(`/transactions/${out.id}`);
  const details = page.getByRole("region", { name: "Details" });
  await expect(details).toContainText("Quantity−4 PB2030");
  await expect(details).toContainText("What the units are worth€410.20");
  await details
    .getByRole("link", { name: "Second · OTP · No portfolio" })
    .click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(
    "Transfer in",
  );
  await expect(details).toContainText("Quantity+4 PB2030");
  await expect(details).toContainText("What the units are worth€410.20");
  await shot(page, "bond-units-row");

  // An edit of either row shows it, keeps it when another field changes, and changes both rows' when it changes.
  const inId = out.counterpart?.id ?? "";
  await onTransaction(page, inId, "Edit");
  let edit = page.getByRole("dialog", { name: "Edit transaction" });
  const typeRow = edit.getByText("Type", { exact: true }).locator("..");
  await expect(typeRow).toContainText("Transfer of units");
  await expect(edit.getByLabel("What the units are worth")).toHaveValue(
    "410.20",
  );
  await edit.getByLabel("Quantity").fill("5");
  await edit.getByRole("button", { name: "Save" }).click();
  await expect(edit).toBeHidden();
  await expect(details).toContainText("Quantity+5 PB2030");
  await expect(details).toContainText("What the units are worth€410.20");
  await onTransaction(page, out.id, "Edit");
  edit = page.getByRole("dialog", { name: "Edit transaction" });
  await edit.getByLabel("What the units are worth").fill("512.75");
  await shot(page, "bond-units-edit");
  await edit.getByRole("button", { name: "Save" }).click();
  await expect(edit).toBeHidden();
  await expect(details).toContainText("Quantity−5 PB2030");
  await expect(details).toContainText("What the units are worth€512.75");
  await page.goto(`/transactions/${inId}`);
  await expect(details).toContainText("What the units are worth€512.75");
});

test("a plugin-valued holding's Holding screen charts its value over time", async ({
  page,
}) => {
  // Bought from outside the account, 20 and 10 days ago: the probe values each unit at its lot's price plus 1 for
  // each day since the lot opened.
  const [main] = await accounts(page.request, "K&H", "Main");
  const daysAgo = (n: number) => {
    const d = new Date(`${today}T12:00:00Z`);
    d.setUTCDate(d.getUTCDate() - n);
    return d.toISOString().slice(0, 10);
  };
  for (const [days, quantity, price, amount] of [
    [20, "10", "100", "1003.50"],
    [10, "5", "102", "512"],
  ] as const)
    await post(page.request, {
      type: "buy",
      date: daysAgo(days),
      accountId: main.id,
      instrumentId: bond,
      quantity,
      price,
      amount: { amount, currency: "EUR" },
      settlement: "external",
    });

  await page.goto(`/holdings/${bond}?accountId=${main.id}`);
  const hero = page.getByRole("region", { name: "Value over time" });
  const chart = hero.getByRole("slider", {
    name: "Probe Bond 2030 over time",
  });
  await expect(chart).toBeVisible();
  await expect(hero.getByRole("radio", { name: "All" })).toBeChecked();
  // All: from nothing, the day before the first buy, to 10 at 100 + 20 and 5 at 102 + 10, 1,760, a profit of
  // 1,760 − 1,515.50 paid.
  await expect(hero).toContainText("+€244.50");
  await chart.focus();
  await page.keyboard.press("End");
  await expect(chart).toHaveAttribute("aria-valuetext", /: €1,760\.00$/);
  await page.keyboard.press("Home");
  await expect(chart).toHaveAttribute("aria-valuetext", /: €0\.00$/);
  // The figures under it say the same.
  await expect(
    page.getByRole("region", { name: "Value", exact: true }),
  ).toContainText("Value€1,760.00");

  // A week: from 10 at 100 + 13 and 5 at 102 + 3, 1,655; its change over that.
  await hero.getByRole("radio", { name: "1W" }).check();
  await expect(hero).toContainText("+€105.00");
  await expect(hero).toContainText("(+6.34%)");
  await chart.focus();
  await page.keyboard.press("Home");
  await expect(chart).toHaveAttribute("aria-valuetext", /: €1,655\.00$/);
  await shot(page, "bond-holding-chart");
});
