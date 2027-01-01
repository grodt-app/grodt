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
import { formatDate, todayIn } from "../src/money";
import { chooseType, pickInstrument } from "./chooser";
import { enableMarket, logIn } from "./session";
import { shot } from "./shot";

// Tall enough that the screenshots show the whole sheet.
test.use({ viewport: { width: 1280, height: 1800 } });

test.beforeEach(({ page }) => logIn(page.request));

test("a buy and a sell an API client recorded are shown by name, sign and instrument, and a buy that a sell needs is not deleted", async ({
  page,
}) => {
  // The binary's subcommand adds an equity without a market-data provider (GRODT_BIN, DATA_DIR).
  const instrumentId = execFileSync(
    process.env.GRODT_BIN ?? "",
    ["create-instrument", "equity", "ASML", "XAMS", "EUR", "ASML Holding"],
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
  const today = todayIn("Europe/Budapest");
  const post = async (data: Record<string, unknown>) => {
    const res = await page.request.post("/api/v1/transactions", {
      data: { accountId: a.id, date: today, instrumentId, ...data },
    });
    expect(res.status()).toBe(201);
    return (await res.json()) as Transaction;
  };
  await post({
    type: "deposit",
    instrumentId: null,
    amount: { amount: "1000", currency: "EUR" },
  });
  const buy = await post({
    type: "buy",
    quantity: "3",
    price: "120.5",
    fees: "1.5",
    settlement: "cash",
  });
  await post({ type: "sell", quantity: "2", price: "130", settlement: "cash" });

  await page.goto(`/accounts/${a.id}`);
  const transactions = page.getByRole("region", { name: "Transactions" });
  await expect(
    transactions.getByRole("link", { name: /Buy/ }).first(),
  ).toContainText("−€363.00");
  await expect(transactions.getByRole("link", { name: /Sell/ })).toContainText(
    "+€260.00",
  );
  await expect(
    page
      .getByRole("region", { name: "Holdings" })
      .getByRole("listitem")
      .filter({ hasText: "Cash" }),
  ).toContainText("€897.00");

  await page.goto(`/transactions/${buy.id}`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Buy");
  const details = page.getByRole("region", { name: "Details" });
  await expect(details).toContainText("−€363.00");
  await expect(details).toContainText("ASML · ASML Holding");
  await expect(details).toContainText("Quantity3");
  await expect(details).toContainText("Unit price€120.50");
  await expect(details).toContainText("Fees€1.50");
  await expect(details).toContainText("Cash in the account");

  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Delete" }).click();
  const confirm = page.getByRole("dialog", { name: "Delete transaction" });
  await confirm.getByRole("button", { name: "Delete" }).click();
  // The sale needs the units this buy brought.
  await expect(confirm.getByRole("alert")).toHaveText(
    /^Not enough units\. On .*, Main would be 2 ASML short without a portfolio\. Record a buy by that day first\.$/,
  );
});

/** A new brokerage named brokerage with an account in EUR for each of names, and 1000 EUR deposited in the first. */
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
  const res = await request.post("/api/v1/transactions", {
    data: {
      type: "deposit",
      accountId: made[0].id,
      date: todayIn("Europe/Budapest"),
      amount: { amount: "1000", currency: "EUR" },
    },
  });
  expect(res.status()).toBe(201);
  return made;
}

/** ASML on XAMS, added as a user adds a listing they found. */
async function addASML(request: APIRequestContext) {
  const res = await request.post("/api/v1/instruments", {
    data: {
      symbol: "ASML",
      exchange: "XAMS",
      currency: "EUR",
      name: "ASML Holding",
    },
  });
  expect(res.status()).toBe(200);
  return (await res.json()).id as string;
}

/** Another instrument a user added: symbol on exchange, in EUR, named name. */
async function addInstrument(
  request: APIRequestContext,
  symbol: string,
  exchange: string,
  name: string,
) {
  const res = await request.post("/api/v1/instruments", {
    data: { symbol, exchange, currency: "EUR", name },
  });
  expect(res.status()).toBe(200);
  return (await res.json()).id as string;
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

/** The full name of a day, as the date field writes it in a day button's label. */
const fullDayLabel = (day: string, locale: string) =>
  new Intl.DateTimeFormat(locale, {
    dateStyle: "full",
    timeZone: "UTC",
  }).format(new Date(`${day}T00:00:00Z`));

test("a buy is recorded from a searched equity with its amount shown, and a sell offers the held equity first and is refused above the holding", async ({
  page,
}) => {
  await enableMarket(page.request);
  // Known to the user, not held in the account: it comes after what is held.
  await addASML(page.request);
  const [a] = await accounts(page.request, "Trading 212", "Main");
  await page.goto(`/accounts/${a.id}`);

  const buy = await addTransaction(page, "buy");
  // A new buy starts on its picker page, titled with the type; the page itself has the focus.
  await expect(
    buy.getByRole("heading", { name: "Buy", exact: true }),
  ).toBeVisible();
  await expect(buy.locator("button:focus")).toHaveCount(0);
  let posts = 0;
  page.on("request", (r) => {
    if (
      r.method() === "POST" &&
      new URL(r.url()).pathname === "/api/v1/transactions"
    )
      posts++;
  });
  await buy.getByLabel("Search your instruments or the market").fill("vwce");
  await expect(
    buy.getByRole("button", { name: "Add VWCE on XETR in EUR" }),
  ).toBeVisible();
  await shot(page, "buy-pick");
  await buy.getByRole("button", { name: "Add VWCE on XETR in EUR" }).click();
  await expect(
    buy.getByRole("heading", { name: "Buy VWCE", exact: true }),
  ).toBeVisible();
  await expect(
    buy.getByText("Vanguard FTSE All-World UCITS ETF · XETR", {
      exact: true,
    }),
  ).toBeVisible();
  await shot(page, "buy-total");
  await buy.getByLabel("Total paid · EUR").fill("363");
  await buy.getByLabel("Quantity").fill("3");
  await buy.getByLabel("Fees").fill("1.5");
  // quantity × price + fees: the worked-out unit price says its code.
  await expect(
    buy.getByText("Unit price", { exact: true }).locator(".."),
  ).toContainText("120.5 EUR");
  await shot(page, "buy-total-filled");
  await page.setViewportSize({ width: 390, height: 844 });
  await shot(page, "buy-total-filled-phone");
  await page.setViewportSize({ width: 1280, height: 1800 });
  await buy.getByRole("radio", { name: "Per unit" }).check();
  await expect(buy.getByLabel("Unit price · EUR")).toHaveValue("120.5");
  await expect(
    buy.getByText("Total paid", { exact: true }).locator(".."),
  ).toContainText("363.00 EUR");
  await shot(page, "buy-unit-filled");
  const cashSwitch = buy.getByRole("switch", {
    name: "Use the account's cash",
  });
  await expect(cashSwitch).toBeVisible();
  await expect(buy.getByText("€1,000.00 available")).toBeVisible();
  await expect(cashSwitch).not.toBeChecked();
  await cashSwitch.check();
  await expect(cashSwitch).toBeChecked();
  await shot(page, "buy-cash");
  await buy.getByRole("button", { name: "Add buy" }).click();
  await expect(buy).toBeHidden();
  expect(posts).toBe(1);
  const cash = page
    .getByRole("region", { name: "Holdings" })
    .getByRole("listitem")
    .filter({ hasText: "Cash" });
  const transactions = page.getByRole("region", { name: "Transactions" });
  await expect(cash).toHaveText(/€637\.00/);
  await expect(transactions.getByRole("link", { name: /Buy/ })).toContainText(
    /VWCE.*−€363\.00/,
  );

  const sell = await addTransaction(page, "sell");
  await expect(
    sell.getByRole("heading", { name: "Sell", exact: true }),
  ).toBeVisible();
  // The sell offers the account's own instruments, the one it holds first.
  await expect(sell.getByRole("button", { name: /^Choose / })).toHaveText([
    /VWCE.*3 held/,
    /ASML/,
  ]);
  await pickInstrument(sell, "VWCE · XETR · EUR");
  await expect(
    sell.getByRole("heading", { name: "Sell VWCE", exact: true }),
  ).toBeVisible();
  await sell.getByRole("radio", { name: "Per unit" }).check();
  await sell.getByLabel("Quantity").fill("5");
  await sell.getByLabel("Unit price · EUR").fill("130");
  await sell.getByRole("button", { name: "Add sale" }).click();
  await expect(sell.getByRole("alert")).toHaveText(
    /^Not enough units\. On .*, Main would be 2 VWCE short without a portfolio\. Record a buy by that day first\.$/,
  );
  await sell.getByLabel("Quantity").fill("2");
  await expect(
    sell.getByText("Total received", { exact: true }).locator(".."),
  ).toContainText("260.00 EUR");
  const keepSwitch = sell.getByRole("switch", {
    name: "Keep the money in the account",
  });
  await expect(keepSwitch).not.toBeChecked();
  await keepSwitch.check();
  await shot(page, "sell-filled");
  await sell.getByRole("button", { name: "Add sale" }).click();
  await expect(sell).toBeHidden();
  await expect(cash).toHaveText(/€897\.00/);
  await expect(transactions.getByRole("link", { name: /Sell/ })).toContainText(
    /VWCE.*\+€260\.00/,
  );

  // The form writes its amounts and dates in the user's format, not the device's.
  const { locale } = await (await page.request.get("/api/v1/me")).json();
  const setLocale = async (l: string) =>
    expect(
      (
        await page.request.patch("/api/v1/me", { data: { locale: l } })
      ).status(),
    ).toBe(200);
  await setLocale("hu-HU");
  await page.reload();
  const again = await addTransaction(page, "sell");
  await pickInstrument(again, "VWCE · XETR · EUR");
  await again.getByRole("radio", { name: "Per unit" }).check();
  await again.getByLabel("Quantity").fill("5");
  await again.getByLabel("Unit price · EUR").fill("130");
  await again.getByRole("button", { name: "Add sale" }).click();
  await expect(again.getByRole("alert")).toHaveText(
    /^Not enough units\. On \d{4}\. .*, Main would be 4 VWCE short without a portfolio\./,
  );
  await again.getByLabel("Quantity").fill("0,5");
  await expect(
    again.getByText("Total received", { exact: true }).locator(".."),
  ).toContainText("65,00 EUR");
  await setLocale(locale); // the next test's user is the same
});

test("a buy from outside the account is the default, and the cash switch is only there when the place has cash", async ({
  page,
}) => {
  await addASML(page.request);
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", { data: { name: "Gránit" } })
  ).json();
  const a: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Main", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  const portfolio = await (
    await page.request.post("/api/v1/portfolios", {
      data: { name: "Fun", currency: "EUR" },
    })
  ).json();
  const deposited = await page.request.post("/api/v1/transactions", {
    data: {
      type: "deposit",
      accountId: a.id,
      portfolioId: portfolio.id,
      date: todayIn("Europe/Budapest"),
      amount: { amount: "100", currency: "EUR" },
    },
  });
  expect(deposited.status()).toBe(201);
  await page.goto(`/accounts/${a.id}`);

  const buy = await addTransaction(page, "buy");
  await pickInstrument(buy, "ASML · XAMS · EUR");
  const cashSwitch = buy.getByRole("switch", {
    name: "Use the account's cash",
  });
  // No portfolio is the default, and the account has no cash outside its portfolios.
  await expect(buy.getByLabel("Portfolio")).toHaveValue("");
  await expect(cashSwitch).toHaveCount(0);
  // The portfolio has €100, so the switch shows with what is available.
  await buy.getByLabel("Portfolio").selectOption(portfolio.id);
  await expect(cashSwitch).toBeVisible();
  await expect(buy.getByText("€100.00 available")).toBeVisible();
  await expect(cashSwitch).not.toBeChecked();
  // Back to no portfolio: the switch is gone, and saving without it leaves the cash where it was.
  await buy.getByLabel("Portfolio").selectOption("");
  await expect(cashSwitch).toHaveCount(0);
  await buy.getByLabel("Total paid · EUR").fill("50");
  await buy.getByLabel("Quantity").fill("1");
  await buy.getByRole("button", { name: "Add buy" }).click();
  await expect(buy).toBeHidden();
  await page.reload();
  await expect(
    page
      .getByRole("region", { name: "Holdings" })
      .getByRole("listitem")
      .filter({ hasText: "Cash" }),
  ).toHaveText(/€100\.00/);
});

test("a typed total is stored exactly, and an edit of its date keeps its amount and its price", async ({
  page,
}) => {
  await addASML(page.request);
  const [a] = await accounts(page.request, "K&H", "Main");
  await page.goto(`/accounts/${a.id}`);
  const buy = await addTransaction(page, "buy");
  await pickInstrument(buy, "ASML · XAMS · EUR");
  await buy.getByLabel("Total paid · EUR").fill("100");
  await buy.getByLabel("Quantity").fill("3");
  await buy.getByRole("button", { name: "Add buy" }).click();
  await expect(buy).toBeHidden();
  const buys = async () =>
    (
      await (
        await page.request.get(
          `/api/v1/transactions?accountId=${a.id}&type=buy`,
        )
      ).json()
    ).items as Transaction[];
  const [bought] = await buys();
  expect(bought.amount.amount).toBe("100.00");
  expect(bought.price).toBe("33.33333333");

  await onTransaction(page, bought.id, "Edit");
  const edit = page.getByRole("dialog", { name: "Edit transaction" });
  await expect(edit.getByRole("radio", { name: "Total" })).toBeChecked();
  const first = new Date(`${todayIn("Europe/Budapest")}T00:00:00Z`);
  first.setUTCDate(1);
  first.setUTCMonth(first.getUTCMonth() - 1);
  const earlier = `${first.toISOString().slice(0, 7)}-15`;
  const { locale } = await (await page.request.get("/api/v1/me")).json();
  await edit.getByRole("button", { name: "Date Today" }).click();
  await edit.getByRole("button", { name: "Previous month" }).click();
  await edit
    .getByRole("button", { name: fullDayLabel(earlier, locale) })
    .click();
  const save = edit.getByRole("button", { name: "Save" });
  await expect(save).toBeEnabled();
  await save.click();
  await expect(edit).toBeHidden();
  await expect(page.getByRole("region", { name: "Details" })).toContainText(
    formatDate(earlier, locale),
  );
  const [edited] = await buys();
  expect(edited.amount.amount).toBe("100.00");
  expect(edited.price).toBe("33.33333333");
});

test("going back from the form to another instrument clears the amounts, and to the same one keeps them", async ({
  page,
}) => {
  await addASML(page.request);
  await addInstrument(page.request, "BACKTEST", "XAMS", "Back Test Fund");
  const [a] = await accounts(page.request, "CIB", "Main");
  await page.goto(`/accounts/${a.id}`);
  const buy = await addTransaction(page, "buy");
  await pickInstrument(buy, "ASML · XAMS · EUR");
  await expect(
    buy.getByRole("heading", { name: "Buy ASML", exact: true }),
  ).toBeVisible();
  await buy.getByLabel("Total paid · EUR").fill("100");
  await buy.getByLabel("Quantity").fill("2");
  await buy.getByLabel("Fees").fill("1");
  await buy.getByRole("radio", { name: "Per unit" }).check();
  await expect(buy.getByLabel("Unit price · EUR")).toHaveValue("49.5");

  // Back to the pick page, then the same instrument again: everything stays.
  await buy.getByRole("button", { name: "Back" }).click();
  await expect(
    buy.getByRole("heading", { name: "Buy", exact: true }),
  ).toBeVisible();
  await pickInstrument(buy, "ASML · XAMS · EUR");
  await expect(buy.getByLabel("Quantity")).toHaveValue("2");
  await expect(buy.getByLabel("Fees")).toHaveValue("1");
  await expect(buy.getByLabel("Unit price · EUR")).toHaveValue("49.5");
  await expect(buy.getByRole("radio", { name: "Per unit" })).toBeChecked();

  // Another instrument clears quantity, fees, the big number and the mode.
  await buy.getByRole("button", { name: "Back" }).click();
  await pickInstrument(buy, "BACKTEST · XAMS · EUR");
  await expect(
    buy.getByRole("heading", { name: "Buy BACKTEST", exact: true }),
  ).toBeVisible();
  await expect(buy.getByLabel("Quantity")).toHaveValue("");
  await expect(buy.getByLabel("Fees")).toHaveValue("");
  await expect(buy.getByLabel("Total paid · EUR")).toHaveValue("");
  await expect(buy.getByRole("radio", { name: "Total" })).toBeChecked();
});

test("going back from a transfer of units keeps what was typed for the same instrument, and clears its amounts for another", async ({
  page,
}) => {
  await addASML(page.request);
  await addInstrument(page.request, "UNITBACK", "XAMS", "Unit Back Fund");
  const [a] = await accounts(page.request, "Unit Back Broker", "Main");
  await page.goto(`/accounts/${a.id}`);
  const move = await addTransaction(page, "units");
  await pickInstrument(move, "ASML · XAMS · EUR");
  await move.getByLabel("Quantity").fill("2");
  await move.getByLabel("Unit price").fill("12");
  const first = new Date(`${todayIn("Europe/Budapest")}T00:00:00Z`);
  first.setUTCDate(1);
  first.setUTCMonth(first.getUTCMonth() - 1);
  const earlier = `${first.toISOString().slice(0, 7)}-15`;
  const { locale } = await (await page.request.get("/api/v1/me")).json();
  await move.getByRole("button", { name: "Date Today" }).click();
  await move.getByRole("button", { name: "Previous month" }).click();
  await move
    .getByRole("button", { name: fullDayLabel(earlier, locale) })
    .click();

  // Back to the pick page, then the same instrument again: everything stays.
  await move.getByRole("button", { name: "Back", exact: true }).click();
  await pickInstrument(move, "ASML · XAMS · EUR");
  await expect(move.getByLabel("Quantity")).toHaveValue("2");
  await expect(move.getByLabel("Unit price")).toHaveValue("12");
  await expect(move.locator('input[name="date"]')).toHaveValue(earlier);

  // Another instrument clears the quantity and unit price, and keeps the day.
  await move.getByRole("button", { name: "Back", exact: true }).click();
  await pickInstrument(move, "UNITBACK · XAMS · EUR");
  await expect(move.getByLabel("Quantity")).toHaveValue("");
  await expect(move.getByLabel("Unit price")).toHaveValue("");
  await expect(move.locator('input[name="date"]')).toHaveValue(earlier);
});

test("a transfer of units lists the holdings of the account the units leave on its pick page", async ({
  page,
}) => {
  const instrumentId = await addASML(page.request);
  const [main, other] = await accounts(
    page.request,
    "Unit Holdings Broker",
    "Main",
    "Other",
  );
  const bought = await page.request.post("/api/v1/transactions", {
    data: {
      type: "buy",
      accountId: main.id,
      date: todayIn("Europe/Budapest"),
      instrumentId,
      quantity: "3",
      price: "100",
      settlement: "external",
    },
  });
  expect(bought.status()).toBe(201);
  await page.goto(`/accounts/${main.id}`);
  const move = await addTransaction(page, "units");
  await pickInstrument(move, "ASML · XAMS · EUR");
  await move
    .getByRole("group", { name: "From" })
    .getByLabel("Account")
    .selectOption(other.id);
  await move.getByRole("button", { name: "Back", exact: true }).click();
  await expect(
    move.getByRole("button", { name: /^Choose ASML/ }),
  ).not.toContainText("3 held");
});

test("switching a buy to per unit keeps the total typed when no unit price can be worked out", async ({
  page,
}) => {
  await addASML(page.request);
  const [a] = await accounts(page.request, "Amount Mode Broker", "Main");
  await page.goto(`/accounts/${a.id}`);
  const buy = await addTransaction(page, "buy");
  await pickInstrument(buy, "ASML · XAMS · EUR");
  await buy.getByLabel("Total paid · EUR").fill("120");
  await buy.getByRole("radio", { name: "Per unit" }).check();
  await expect(buy.getByLabel("Unit price · EUR")).toHaveValue("120");
});

test("changing the type turns a create's switch off and keeps an edit's amounts as they stand", async ({
  page,
}) => {
  await addASML(page.request);
  await addInstrument(page.request, "TYPESWAP", "XAMS", "Type Swap Fund");
  const [a] = await accounts(page.request, "Type Changer Broker", "Main");
  await page.goto(`/accounts/${a.id}`);

  // A create: buy with the cash switch on, then Back, Back and Sell: the sell's switch is off.
  const buy = await addTransaction(page, "buy");
  await pickInstrument(buy, "ASML · XAMS · EUR");
  const useCash = buy.getByRole("switch", {
    name: "Use the account's cash",
  });
  await expect(useCash).toBeVisible();
  await useCash.check();
  await buy.getByRole("button", { name: "Back", exact: true }).click();
  await expect(
    buy.getByRole("heading", { name: "Buy", exact: true }),
  ).toBeVisible();
  await buy.getByRole("button", { name: "Back", exact: true }).click();
  await expect(
    buy.getByRole("heading", { name: "Investments", exact: true }),
  ).toBeVisible();
  await buy.getByRole("button", { name: "Sell", exact: true }).click();
  await pickInstrument(buy, "ASML · XAMS · EUR");
  const keepCash = buy.getByRole("switch", {
    name: "Keep the money in the account",
  });
  await expect(keepCash).toBeVisible();
  await expect(keepCash).not.toBeChecked();
  await buy.getByRole("button", { name: "Close" }).click();
  await expect(buy).toBeHidden();

  // An edit: pick another instrument, then change Buy to Sell: the quantities stay as they stand, empty.
  const res = await page.request.post("/api/v1/transactions", {
    data: {
      type: "buy",
      accountId: a.id,
      date: todayIn("Europe/Budapest"),
      instrumentId: await addASML(page.request),
      quantity: "3",
      price: "100",
      settlement: "cash",
    },
  });
  expect(res.status()).toBe(201);
  const { id } = await res.json();
  await onTransaction(page, id, "Edit");
  const edit = page.getByRole("dialog", { name: "Edit transaction" });
  await expect(edit.getByLabel("Quantity")).toHaveValue("3");
  await edit.getByRole("button", { name: /^Instrument/ }).click();
  await pickInstrument(
    page.getByRole("dialog", { name: "Choose an instrument" }),
    "TYPESWAP · XAMS · EUR",
  );
  await expect(edit.getByLabel("Quantity")).toHaveValue("");
  await edit.getByRole("button", { name: /^Type/ }).click();
  await edit.getByRole("button", { name: "Sell", exact: true }).click();
  await expect(edit.getByRole("button", { name: /^Type/ })).toContainText(
    "Sell",
  );
  await expect(edit.getByLabel("Quantity")).toHaveValue("");
  await expect(edit.getByLabel("Total received · EUR")).toHaveValue("");
  await expect(
    edit.getByRole("switch", { name: "Keep the money in the account" }),
  ).not.toBeChecked();
});

test("units move with the transfer-of-units form, and a buy, a sell and a transfer of units are edited and deleted on their screens", async ({
  page,
}) => {
  const instrumentId = await addASML(page.request);
  const [main, second] = await accounts(
    page.request,
    "Lightyear",
    "Main",
    "Second",
  );
  const today = todayIn("Europe/Budapest");
  const trade = async (data: Record<string, unknown>) => {
    const res = await page.request.post("/api/v1/transactions", {
      data: {
        accountId: main.id,
        date: today,
        instrumentId,
        settlement: "cash",
        ...data,
      },
    });
    expect(res.status()).toBe(201);
    return (await res.json()) as Transaction;
  };
  const bought = await trade({ type: "buy", quantity: "3", price: "100" });
  const sold = await trade({ type: "sell", quantity: "1", price: "110" });

  await page.goto(`/accounts/${main.id}`);
  const move = await addTransaction(page, "units");
  await expect(
    move.getByRole("heading", { name: "Transfer of units", exact: true }),
  ).toBeVisible();
  await pickInstrument(move, "ASML · XAMS · EUR");
  await expect(
    move.getByText("What the units are worth", { exact: true }).locator(".."),
  ).toContainText("0 EUR");
  await move.getByLabel("Quantity").fill("1");
  await move.getByLabel("Unit price").fill("120");
  await expect(
    move.getByRole("group", { name: "From" }).getByLabel("Account"),
  ).toHaveValue(main.id);
  await move
    .getByRole("group", { name: "To" })
    .getByLabel("Account")
    .selectOption(second.id);
  await expect(
    move.getByText("What the units are worth", { exact: true }).locator(".."),
  ).toContainText("120.00 EUR");
  await shot(page, "units");
  await move.getByRole("button", { name: "Add transfer", exact: true }).click();
  await expect(move).toBeHidden();
  const transactions = page.getByRole("region", { name: "Transactions" });
  await expect(
    transactions.getByRole("link", { name: /Transfer out/ }),
  ).toContainText(/to Second · Lightyear.*−1 ASML/);
  // Moving units moves no cash: 1000 − 300 + 110.
  await expect(
    page
      .getByRole("region", { name: "Holdings" })
      .getByRole("listitem")
      .filter({ hasText: "Cash" }),
  ).toHaveText(/€810\.00/);
  const out: { items: Transaction[] } = await (
    await page.request.get(
      `/api/v1/transactions?accountId=${main.id}&type=transferOut`,
    )
  ).json();
  const moved = out.items[0];

  // Each edit opens the form prefilled, and the server computes the amount again.
  await onTransaction(page, bought.id, "Edit");
  let edit = page.getByRole("dialog", { name: "Edit transaction" });
  await expect(edit.getByLabel("Quantity")).toHaveValue("3");
  await shot(page, "buy-edit");
  await expect(edit.getByRole("radio", { name: "Per unit" })).toBeChecked();
  await edit.getByLabel("Quantity").fill("4");
  await expect(
    edit.getByText("Total paid", { exact: true }).locator(".."),
  ).toContainText("400.00 EUR");
  await edit.getByRole("button", { name: "Save" }).click();
  await expect(edit).toBeHidden();
  const details = page.getByRole("region", { name: "Details" });
  await expect(details).toContainText("−€400.00");
  await expect(details).toContainText("Quantity4");

  await onTransaction(page, sold.id, "Edit");
  edit = page.getByRole("dialog", { name: "Edit transaction" });
  await expect(edit.getByRole("button", { name: /^Type/ })).toContainText(
    "Sell",
  );
  await edit.getByLabel("Unit price · EUR").fill("115");
  await edit.getByRole("button", { name: "Save" }).click();
  await expect(edit).toBeHidden();
  await expect(details).toContainText("+€115.00");

  await onTransaction(page, moved.id, "Edit");
  edit = page.getByRole("dialog", { name: "Edit transaction" });
  await expect(
    edit.getByText("Type", { exact: true }).locator(".."),
  ).toContainText("Transfer of units");
  await edit.getByLabel("Quantity").fill("2");
  await edit.getByRole("button", { name: "Save" }).click();
  await expect(edit).toBeHidden();
  await expect(details).toContainText("Quantity−2 ASML");

  // The transfer goes with both its rows, then the sell, then the buy the sell needed.
  for (const id of [moved.id, sold.id, bought.id]) {
    await onTransaction(page, id, "Delete");
    await page
      .getByRole("dialog", { name: "Delete transaction" })
      .getByRole("button", { name: "Delete" })
      .click();
    await expect(page).toHaveURL(new RegExp(`/accounts/${main.id}$`));
  }
  await expect(
    page
      .getByRole("region", { name: "Holdings" })
      .getByRole("listitem")
      .filter({ hasText: "Cash" }),
  ).toHaveText(/€1,000\.00/);
  await expect(transactions.getByRole("listitem")).toHaveText([/Deposit/]);
});

test("an edit of a buy that changes only its account can be saved, and the buy moves there", async ({
  page,
}) => {
  const instrumentId = await addASML(page.request);
  const [main, second] = await accounts(
    page.request,
    "Interactive Brokers",
    "Main",
    "Second",
  );
  const today = todayIn("Europe/Budapest");
  const funded = await page.request.post("/api/v1/transactions", {
    data: {
      type: "deposit",
      accountId: second.id,
      date: today,
      amount: { amount: "1000", currency: "EUR" },
    },
  });
  expect(funded.status()).toBe(201);
  const res = await page.request.post("/api/v1/transactions", {
    data: {
      type: "buy",
      accountId: main.id,
      date: today,
      instrumentId,
      quantity: "3",
      price: "100",
      settlement: "cash",
    },
  });
  expect(res.status()).toBe(201);
  const { id } = await res.json();

  await onTransaction(page, id, "Edit");
  const edit = page.getByRole("dialog", { name: "Edit transaction" });
  // An edit already has its instrument: the Instrument row shows it, and the form's first control is the Type row,
  // a button, so the page itself has the focus.
  const instrumentRow = edit.getByRole("button", { name: /^Instrument/ });
  await expect(instrumentRow).toContainText("ASML · XAMS");
  await expect(edit.locator("button:focus")).toHaveCount(0);

  // The Instrument row opens the picker sheet over the mounted form; edit mode keeps the typed search, and closing
  // leaves it in normal mode for the next opening.
  await instrumentRow.click();
  const pickerSheet = () =>
    page.getByRole("dialog", {
      name: /Choose an instrument|Your instruments/,
    });
  await expect(
    pickerSheet().getByRole("heading", {
      name: "Choose an instrument",
      level: 2,
    }),
  ).toBeVisible();
  const search = pickerSheet().getByLabel(
    "Search your instruments or the market",
  );
  await search.fill("asml");
  await pickerSheet().getByRole("button", { name: "Edit list" }).click();
  await expect(
    pickerSheet().getByRole("heading", { name: "Your instruments", level: 2 }),
  ).toBeVisible();
  await expect(search).toHaveValue("asml");
  await pickerSheet().getByRole("button", { name: "Done" }).click();
  await expect(search).toHaveValue("asml");
  await pickerSheet().getByRole("button", { name: "Edit list" }).click();
  await expect(search).toHaveValue("asml");
  await pickerSheet().getByRole("button", { name: "Close" }).click();
  await expect(pickerSheet()).toHaveCount(0);
  await instrumentRow.click();
  await expect(
    pickerSheet().getByRole("heading", {
      name: "Choose an instrument",
      level: 2,
    }),
  ).toBeVisible();
  await expect(
    pickerSheet().getByLabel("Search your instruments or the market"),
  ).toHaveValue("");
  await pickerSheet().getByRole("button", { name: "Close" }).click();
  await expect(pickerSheet()).toHaveCount(0);

  await edit.getByLabel("Account", { exact: true }).selectOption(second.id);
  const save = edit.getByRole("button", { name: "Save" });
  await expect(save).toBeEnabled();
  await save.click();
  await expect(edit).toBeHidden();
  await expect(page.getByRole("region", { name: "Details" })).toContainText(
    "Second",
  );
});

test("an edit whose amount is typed opens on the sheet, not the amount field", async ({
  page,
}) => {
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", { data: { name: "Fineco" } })
  ).json();
  const a: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Main", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  const res = await page.request.post("/api/v1/transactions", {
    data: {
      type: "deposit",
      accountId: a.id,
      date: todayIn("Europe/Budapest"),
      amount: { amount: "100", currency: "EUR" },
    },
  });
  expect(res.status()).toBe(201);
  const deposit: Transaction = await res.json();
  await onTransaction(page, deposit.id, "Edit");
  const edit = page.getByRole("dialog", { name: "Edit transaction" });
  // Without a picker, the type row is the form's first control, a button, so the sheet itself has the focus.
  await expect(edit.getByLabel("Amount")).toBeVisible();
  await expect(edit).toBeFocused();
});

test("an edit of a plugin-valued buy has its picker and its amount, and the sheet itself takes the focus, not the picker's row", async ({
  page,
}) => {
  // The probe's bond kind, valued by itself: the buy form of one has both the picker and a typed amount.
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
          await page.request.post("/api/v1/plugins/probe/enable", {
            data: { acknowledged: true },
          })
        ).status(),
      { timeout: 10_000 },
    )
    .toBe(200);
  const created = await page.request.post(
    "/api/v1/plugins/probe/routes/instrument",
    {
      data: {
        kind: "probe-bond",
        symbol: "PB2030",
        currency: "EUR",
        name: "Probe Bond 2030",
      },
    },
  );
  expect(created.status()).toBe(200);
  const bond = (await created.json()).id as string;

  const [a] = await accounts(page.request, "Probe Brokerage", "Main");
  const res = await page.request.post("/api/v1/transactions", {
    data: {
      type: "buy",
      accountId: a.id,
      date: todayIn("Europe/Budapest"),
      instrumentId: bond,
      quantity: "9",
      price: "100",
      amount: { amount: "900", currency: "EUR" },
      settlement: "cash",
    },
  });
  expect(res.status()).toBe(201);
  const bought: Transaction = await res.json();
  await onTransaction(page, bought.id, "Edit");
  const edit = page.getByRole("dialog", { name: "Edit transaction" });
  await expect(edit.getByLabel("Amount paid · EUR")).toHaveValue("900.00");
  // The Instrument row comes before the amount in the form; its row is visible, but no button has the focus, and the
  // page itself has the focus.
  await expect(edit.getByRole("button", { name: /^Instrument/ })).toContainText(
    "PB2030",
  );
  await expect(edit.locator("button:focus")).toHaveCount(0);
});
