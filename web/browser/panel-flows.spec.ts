import { cpSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { expect, type Page, test } from "@playwright/test";
import type { Account, Brokerage, Portfolio } from "../src/api.gen";
import { todayIn } from "../src/money";
import { pickDay } from "./dates";
import { logIn } from "./session";
import { shot } from "./shot";

// A flow in a Holding panel, the path MÁK's sale takes through the core: the probe's view flow-holding is
// the kind probe-bond's panel, which says how many units the screen's scope holds and has a button Sell, opening the
// live form flow-sell in the same frame, whose submit runs the action flow-sell, a sale through the batch that answers
// close (acceptance/testdata/probe/flow.go). The spec sets up the probe and a holding of 10 units of the kind in the
// account Treasury and the portfolio Pension. The user's first account is Current, which holds none, so that a form
// starting on Treasury and Pension starts on the plugin's default, not on the frame's (the screen has no scope).
// Breaking the refresh after close, or the new flow key after it, in PluginView.tsx makes the spec fail.

const folder = join(process.env.PLUGINS_DIR ?? "", "probe");
const today = todayIn("Europe/Budapest");
let instrumentId = "";
let treasury = "";
let pension = "";

// Tall enough that the screenshots show the whole screen.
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
      instrumentKinds: {
        "probe-bond": { valuation: "plugin", panel: "flow-holding" },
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
  await expect
    .poll(
      async () =>
        (
          await request.post("/api/v1/plugins/probe/routes/whoami", {
            data: {},
          })
        ).status(),
      { timeout: 10_000 },
    )
    .toBe(200);
  const instrument = await request.post(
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
  expect(instrument.status()).toBe(200);
  instrumentId = (await instrument.json()).id;
  const b: Brokerage = await (
    await request.post("/api/v1/brokerages", { data: { name: "Erste" } })
  ).json();
  const account = async (name: string): Promise<Account> =>
    (
      await request.post("/api/v1/accounts", {
        data: { name, brokerageId: b.id, currency: "EUR" },
      })
    ).json();
  await account("Current");
  treasury = (await account("Treasury")).id;
  const p: Portfolio = await (
    await request.post("/api/v1/portfolios", {
      data: { name: "Pension", currency: "EUR" },
    })
  ).json();
  pension = p.id;
  for (const data of [
    {
      type: "deposit",
      accountId: treasury,
      portfolioId: pension,
      date: today,
      amount: { amount: "5000", currency: "EUR" },
    },
    {
      type: "buy",
      accountId: treasury,
      portfolioId: pension,
      date: today,
      instrumentId,
      quantity: "10",
      price: "100",
      settlement: "cash",
      amount: { amount: "1000", currency: "EUR" },
    },
  ]) {
    const created = await request.post("/api/v1/transactions", { data });
    expect(created.status(), await created.text()).toBe(201);
  }
  await request.dispose();
});

const frame = (page: Page) =>
  page.getByRole("region", { name: "Probe (plugin)" });
const figures = (page: Page) =>
  page.getByRole("region", { name: "Value", exact: true });

/** The sales of the holding, as the API answers them. */
const sales = async (page: Page) =>
  (
    await (
      await page.request.get(
        `/api/v1/transactions?instrumentId=${instrumentId}&type=sell`,
      )
    ).json()
  ).items as { quantity: string; amount: { amount: string } }[];

/** Opens the panel's sale, fills it with units at price today, and sells. */
async function sell(page: Page, units: string, price: string) {
  const panel = frame(page);
  await panel.getByRole("button", { name: "Sell" }).click();
  await expect(
    panel.getByRole("heading", { name: "Sell PB2030" }),
  ).toBeVisible();
  await panel.getByLabel("Units").fill(units);
  await panel.getByLabel("Price").fill(price);
  await pickDay(panel, "Date", today, today);
  await expect(panel).toContainText(`units=${units}`);
  await panel.getByRole("button", { name: "Sell" }).click();
}

test("a sale in a Holding panel's live form closes it to its first view, loaded again, and refreshes the Holding screen without a reload; a second sale is a second row", async ({
  page,
}) => {
  const keys: string[] = [];
  await page.route(
    "**/api/v1/plugins/probe/actions/flow-sell",
    async (route) => {
      keys.push(route.request().postDataJSON().flowKey);
      await route.continue();
    },
  );
  await page.goto(`/holdings/${instrumentId}`);
  // A mark on the page, gone if it were loaded again.
  await page.evaluate(() => {
    (window as unknown as { kept: boolean }).kept = true;
  });
  await expect(figures(page)).toContainText("Quantity10");
  const panel = frame(page);
  await expect(
    panel.getByRole("heading", { name: "Probe holding" }),
  ).toBeVisible();
  await expect(panel).toContainText("Held: 10");

  // The button opens the live form in the same frame, with the panel's parameters.
  await panel.getByRole("button", { name: "Sell" }).click();
  await expect(
    panel.getByRole("heading", { name: "Sell PB2030" }),
  ).toBeVisible();
  await expect(panel).toContainText(`Params: instrumentId=${instrumentId}`);
  await expect(panel.getByRole("button", { name: "Back" })).toBeVisible();
  // The plugin's default, the position that holds it: neither the user's first account nor no portfolio.
  await expect(panel.getByLabel("Account", { exact: true })).toHaveValue(
    treasury,
  );
  await expect(panel.getByLabel("Portfolio", { exact: true })).toHaveValue(
    pension,
  );
  await panel.getByLabel("Units").fill("4");
  await panel.getByLabel("Price").fill("101");
  await pickDay(panel, "Date", today, today);
  // Live: 4 × 101, worked out by the plugin, without anything being sold.
  await expect(panel.getByText("Proceeds").locator("..")).toHaveText(
    "Proceeds€404.00",
  );
  await expect(panel).toContainText(
    `Values: accountId=${treasury}, date=${today}, portfolioId=${pension}, price=101, settlement=cash, units=4`,
  );
  await shot(page, "holding-panel-sell-form");
  expect(await sales(page)).toHaveLength(0);

  await panel.getByRole("button", { name: "Sell" }).click();
  // Closed: the panel's first view, loaded again, and the screen's figures, lots and transactions, all at once.
  await expect(
    panel.getByRole("heading", { name: "Probe holding" }),
  ).toBeVisible();
  await expect(panel.getByRole("button", { name: "Back" })).toHaveCount(0);
  await expect(panel).toContainText("Held: 6");
  await expect(figures(page)).toContainText("Quantity6");
  await expect(figures(page)).toContainText("Cost€600.00");
  await expect(figures(page)).toContainText("+€4.00");
  await expect(page.getByRole("region", { name: "Lots" })).toContainText(
    "6 at €100.00",
  );
  await expect(
    page.getByRole("region", { name: "Transactions" }).getByRole("link", {
      name: /Sell/,
    }),
  ).toContainText("€404.00");
  await shot(page, "holding-after-sale");
  expect(await sales(page)).toEqual([
    expect.objectContaining({ quantity: "4", amount: expect.anything() }),
  ]);

  // A second sale after close is a second flow: a new key, so a second row.
  await sell(page, "1", "100");
  await expect(panel).toContainText("Held: 5");
  await expect(figures(page)).toContainText("Quantity5");
  expect(await sales(page)).toHaveLength(2);
  expect(keys).toHaveLength(2);
  expect(keys[0]).not.toBe(keys[1]);
  expect(
    await page.evaluate(() => (window as unknown as { kept: boolean }).kept),
  ).toBe(true);
});
