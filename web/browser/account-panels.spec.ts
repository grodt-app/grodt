import { cpSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { expect, type Page, test } from "@playwright/test";
import type { Account, Brokerage } from "../src/api.gen";
import { todayIn } from "../src/money";
import { logIn } from "./session";
import { shot } from "./shot";

// A plugin's Account panel: the probe's manifest names its view panel as its accountPanel, which the
// Account screen draws under the hero, above Holdings, called with accountId (acceptance/testdata/probe/main.go). A file
// view-panel in its folder switches what the view answers. The tests share one server, the probe and one account, set
// up by the first.

const folder = join(process.env.PLUGINS_DIR ?? "", "probe");
const viewMode = (line: string) =>
  writeFileSync(join(folder, "view-panel"), `${line}\n`);

let account = "";
let accountId = "";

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
      accountPanel: "panel",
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
    await request.post("/api/v1/brokerages", { data: { name: "Erste" } })
  ).json();
  const a: Account = await (
    await request.post("/api/v1/accounts", {
      data: { name: "Main", brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  expect(
    (
      await request.post("/api/v1/transactions", {
        data: {
          type: "deposit",
          accountId: a.id,
          date: todayIn("Europe/Budapest"),
          amount: { amount: "5000", currency: "EUR" },
        },
      })
    ).status(),
  ).toBe(201);
  accountId = a.id;
  account = `/accounts/${a.id}`;
  await request.dispose();
});

const frame = (page: Page) =>
  page.getByRole("region", { name: "Probe (plugin)" });
const holdings = (page: Page) => page.getByRole("region", { name: "Holdings" });
const cash = (page: Page) =>
  holdings(page).getByRole("listitem").filter({ hasText: "Cash" });
/** Waits for the answer of the panel's view, so that what is drawn is what it answered. */
const viewAnswered = (page: Page) =>
  page.waitForResponse((r) =>
    r.url().endsWith("/api/v1/plugins/probe/views/panel"),
  );

test("the Account screen draws the plugin's panel, called with the account, under the hero and above Holdings", async ({
  page,
}) => {
  await page.goto(account);
  const panel = frame(page);
  const head = panel.getByRole("heading", { level: 2 });
  await expect(head).toContainText("Probe");
  await expect(head).toContainText("Plugin");
  await expect(
    panel.getByRole("heading", { name: "Probe terms" }),
  ).toBeVisible();
  await expect(panel).toContainText(`Params: accountId=${accountId}`);
  await expect(panel.getByText("€1,234.50")).toHaveText("▲€1,234.50 Up");
  await expect(cash(page)).toContainText("€5,000.00");
  // In order: the hero, the panel, Holdings.
  const top = async (l: ReturnType<typeof frame>) =>
    (await l.boundingBox())?.y ?? Number.NaN;
  const hero = await top(
    page.getByRole("region", { name: "Value", exact: true }),
  );
  const drawn = await top(panel);
  expect(hero).toBeLessThan(drawn);
  expect(drawn).toBeLessThan(await top(holdings(page)));
  await shot(page, "account-panel");
  // Its button opens another view in the same frame, with Back.
  await panel.getByRole("button", { name: "Details" }).click();
  await expect(
    panel.getByRole("heading", { name: "Probe detail" }),
  ).toBeVisible();
  await panel.getByRole("button", { name: "Back" }).click();
  await expect(
    panel.getByRole("heading", { name: "Probe terms" }),
  ).toBeVisible();
});

test("a panel with no nodes is not drawn, neither its frame nor its heading", async ({
  page,
}) => {
  viewMode("none");
  const answered = viewAnswered(page);
  await page.goto(account);
  expect((await answered).status()).toBe(200);
  await expect(cash(page)).toContainText("€5,000.00");
  await expect(frame(page)).toHaveCount(0);
  await expect(page.getByRole("heading", { name: /Probe/ })).toHaveCount(0);
  await shot(page, "account-panel-empty");
  viewMode("");
});

test("nothing is drawn while the panel loads, and a plugin that does not answer in time says so with Retry", async ({
  page,
}) => {
  viewMode("hang");
  await page.goto(account);
  await expect(cash(page)).toContainText("€5,000.00");
  await expect(frame(page)).toHaveCount(0);
  await expect(frame(page)).toContainText(
    "The plugin failed: probe did not answer within 5s",
    { timeout: 10_000 },
  );
  // Mended, Retry shows it.
  viewMode("");
  await frame(page).getByRole("button", { name: "Retry" }).click();
  await expect(
    frame(page).getByRole("heading", { name: "Probe terms" }),
  ).toBeVisible();
});

test("an action that answers close loads the panel's first view again, so a panel whose plugin removed what it showed disappears", async ({
  page,
}) => {
  viewMode(
    'nodes [{"type":"Heading","props":{"level":3,"children":[{"text":"Removable"}]}},{"type":"Button","props":{"variant":"secondary","onPress":{"action":"flow-buy"},"children":[{"text":"Remove"}]}}]',
  );
  writeFileSync(join(folder, "action-flow-buy"), `result {"type":"close"}\n`);
  await page.goto(account);
  const panel = frame(page);
  await expect(panel.getByRole("heading", { name: "Removable" })).toBeVisible();
  // What the action removes: from now on the view has nothing to show.
  viewMode("none");
  await panel.getByRole("button", { name: "Remove" }).click();
  await expect(frame(page)).toHaveCount(0);
  await expect(cash(page)).toContainText("€5,000.00");
  writeFileSync(join(folder, "action-flow-buy"), "");
  viewMode("");
});

// Last: the probe stays down.
test("a panel whose plugin is down says so in its frame with Retry, and the rest of the screen works", async ({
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
  await page.goto(account);
  const panel = frame(page);
  await expect(panel).toContainText("This plugin is enabled but not running.");
  await expect(panel.getByRole("button", { name: "Retry" })).toBeVisible();
  await expect(cash(page)).toContainText("€5,000.00");
  await expect(
    page.getByRole("region", { name: "Value", exact: true }),
  ).toBeVisible();
  await shot(page, "account-panel-down");
});
