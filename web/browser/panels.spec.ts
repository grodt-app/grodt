import { cpSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { expect, type Page, test } from "@playwright/test";
import type { Account, Brokerage } from "../src/api.gen";
import { todayIn } from "../src/money";
import { logIn } from "./session";
import { saveShot } from "./shot";

// A plugin's Holding panel: the probe declares the kind probe-bond with its view panel as the kind's panel,
// and serves the views panel and detail (acceptance/testdata/probe/main.go), which a file view-<name> in its folder
// switches. The tests share one server, the probe, and one holding of the kind, set up by the first.

const folder = join(process.env.PLUGINS_DIR ?? "", "probe");
const viewMode = (line: string) =>
  writeFileSync(join(folder, "view-panel"), `${line}\n`);

let holding = "";
let account = "";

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
        "probe-bond": { valuation: "plugin", panel: "panel" },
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
  const instrumentId: string = (await instrument.json()).id;
  const b: Brokerage = await (
    await request.post("/api/v1/brokerages", { data: { name: "Erste" } })
  ).json();
  const a: Account = await (
    await request.post("/api/v1/accounts", {
      data: { name: "Bonds", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  const today = todayIn("Europe/Budapest");
  for (const data of [
    {
      type: "deposit",
      accountId: a.id,
      date: today,
      amount: { amount: "5000", currency: "EUR" },
    },
    {
      type: "buy",
      accountId: a.id,
      date: today,
      instrumentId,
      quantity: "10",
      price: "100",
      settlement: "cash",
      amount: { amount: "1000", currency: "EUR" },
    },
  ])
    expect(
      (await request.post("/api/v1/transactions", { data })).status(),
    ).toBe(201);
  holding = `/holdings/${instrumentId}?accountId=${a.id}`;
  account = `/accounts/${a.id}`;
  await request.dispose();
});

const frame = (page: Page) =>
  page.getByRole("region", { name: "Probe (plugin)" });

test("the Holding screen of the probe's kind shows its panel's nodes in a frame naming the plugin", async ({
  page,
}) => {
  await page.goto(holding);
  const panel = frame(page);
  const head = panel.getByRole("heading", { level: 2 });
  await expect(head).toContainText("Probe");
  await expect(head).toContainText("Plugin");
  await expect(
    panel.getByRole("heading", { name: "Probe terms" }),
  ).toBeVisible();
  await expect(panel).toContainText(/Params: accountId=.+, instrumentId=.+/);
  await expect(panel.getByText("Buy-back today")).toBeVisible();
  await expect(panel.getByText("€1,234.50")).toHaveText("▲€1,234.50 Up");
  const rows = panel.getByRole("listitem");
  await expect(rows).toHaveCount(2);
  await expect(rows.nth(0)).toContainText("1 Dec 2026");
  await expect(rows.nth(0)).toContainText("Coupon");
  await expect(rows.nth(0)).toContainText("€30.00");
  await expect(rows.nth(0).getByText("6.50%")).toHaveText("▲6.50% Up");
  await expect(rows.nth(1)).toContainText("Redemption");
  await expect(rows.nth(1)).toContainText("15 Jan 2030");
  await expect(rows.nth(1).getByText("1,000.5")).toHaveText("▼1,000.5 Down");
  // The rest of the screen is the core's, as for any holding.
  await expect(
    page.getByRole("region", { name: "Value", exact: true }),
  ).toContainText("Quantity10");
  await saveShot(page, "holding-panel");
});

test("a button and a row with a target open another view of the plugin in the same frame, and Back returns", async ({
  page,
}) => {
  await page.goto(holding);
  const panel = frame(page);
  await panel.getByRole("button", { name: "Details" }).click();
  await expect(
    panel.getByRole("heading", { name: "Probe detail" }),
  ).toBeVisible();
  await expect(panel).toContainText(/Params: instrumentId=.+, part=terms/);
  await saveShot(page, "holding-panel-detail");
  await panel.getByRole("button", { name: "Back" }).click();
  await expect(
    panel.getByRole("heading", { name: "Probe terms" }),
  ).toBeVisible();
  await panel.getByRole("button", { name: /Redemption/ }).click();
  await expect(panel).toContainText("Params: part=redemption");
  await panel.getByRole("button", { name: "Back" }).click();
  await expect(panel.getByRole("button", { name: "Back" })).toHaveCount(0);
});

test("a panel that breaks the schema shows why in its frame, naming the key, and the rest of the screen works", async ({
  page,
}) => {
  viewMode(
    'nodes [{"type":"Figure","props":{"figure":{"text":[{"text":"1"}],"direction":"sideways"}}}]',
  );
  await page.goto(holding);
  const panel = frame(page);
  await expect(panel).toContainText(
    `The plugin's view is not valid: nodes.0.props.figure.direction: must be one of "up", "down", "flat".`,
  );
  await expect(
    page.getByRole("region", { name: "Value", exact: true }),
  ).toContainText("Quantity10");
  await expect(page.getByRole("region", { name: "Lots" })).toBeVisible();
  await saveShot(page, "holding-panel-schema-error");
  // Mended, Retry shows it.
  viewMode("");
  await panel.getByRole("button", { name: "Retry" }).click();
  await expect(
    panel.getByRole("heading", { name: "Probe terms" }),
  ).toBeVisible();
});

test("a panel whose plugin does not answer in time says so in its frame", async ({
  page,
}) => {
  viewMode("hang");
  await page.goto(holding);
  await expect(
    page.getByRole("region", { name: "Value", exact: true }),
  ).toContainText("Quantity10");
  await expect(frame(page)).toContainText(
    "The plugin failed: probe did not answer within 5s",
    { timeout: 10_000 },
  );
  viewMode("");
});

// Last: the probe stays down.
test("a panel whose plugin is down says so in its frame, and the rest of the screen works", async ({
  page,
}) => {
  writeFileSync(join(folder, "misbehave"), "api-3");
  expect(
    (
      await page.request.post("/api/v1/plugins/probe/routes/crash", {
        data: {},
      })
    ).status(),
  ).toBe(200);
  await expect
    .poll(
      async () => {
        const list = await (await page.request.get("/api/v1/plugins")).json();
        return list.items.find((p: { id: string }) => p.id === "probe")?.status;
      },
      { timeout: 10_000 },
    )
    .toBe("failed");
  await page.goto(holding);
  await expect(frame(page)).toContainText(
    "This plugin is enabled but not running.",
  );
  await expect(page.getByRole("region", { name: "Lots" })).toBeVisible();
  await saveShot(page, "holding-panel-down");
});

// After the last: with the probe down, its holding has no value. Its value and gain read as unknown, not as
// €0.00 and its whole cost lost; its cost, a fact of the ledger, stays.
test("a holding its plugin cannot value shows its value and gain as unknown, not as a loss", async ({
  page,
}) => {
  await page.goto(holding);
  const figures = page.getByRole("region", { name: "Value", exact: true });
  await expect(figures).toContainText("Quantity10");
  await saveShot(page, "holding-unvalued");
  await expect(figures).toContainText("Value–");
  await expect(figures).toContainText("Cost€1,000.00");
  await expect(figures).toContainText("Gain–");
  await expect(figures).not.toContainText("-€1,000.00");
  await expect(figures).toContainText(
    "Partial: no value for Probe Bond 2030: probe is not running.",
  );
  // The account's holdings row too; its figures leave the holding out at its cost, so they show no loss.
  await page.goto(account);
  const row = page.getByRole("link", { name: /Probe Bond 2030/ });
  await expect(row).toBeVisible();
  await saveShot(page, "account-unvalued");
  await expect(row).toContainText("–");
  await expect(row).not.toContainText("€0.00");
  await expect(page.locator("main")).not.toContainText("-€1,000.00");
});
