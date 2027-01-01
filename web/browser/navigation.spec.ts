import { cpSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { expect, type Page, test } from "@playwright/test";
import type { Account, Brokerage } from "../src/api.gen";
import { logIn } from "./session";
import { shot } from "./shot";

// A plugin's navigation entries: the probe's manifest names two, "Probe overview" (its view panel) and
// details (its view detail, with a label too long for a phone's bar), which the navigation shows as tabs after Home and
// Wealth and before Settings, each opening /plugins/probe/<entry>, headed by its label, with the view drawn under its
// label and no frame, called with no parameters (acceptance/testdata/probe/main.go). The tests share one server and
// the probe, set up by the first.

const folder = join(process.env.PLUGINS_DIR ?? "", "probe");
const details = "Probe details of every account and holding";

const phone = { width: 390, height: 844 };
const wide = { width: 1280, height: 800 };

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
      navigation: {
        overview: { label: "Probe overview", view: "panel" },
        details: { label: details, view: "detail" },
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
  await request.dispose();
});

const nav = (page: Page) => page.getByRole("navigation", { name: "Main" });
/** The names of the navigation's links, in order. */
const tabs = (page: Page) => nav(page).getByRole("link").allTextContents();
/** Every tab of a phone's bottom bar is within the screen, side by side, and a finger's width wide at least. */
const fits = async (page: Page) => {
  let right = 0;
  for (const link of await nav(page).getByRole("link").all()) {
    const box = await link.boundingBox();
    expect(box?.x).toBeGreaterThanOrEqual(right);
    expect(box?.width).toBeGreaterThanOrEqual(44);
    right = (box?.x ?? 0) + (box?.width ?? 0);
  }
  expect(right).toBeLessThanOrEqual(phone.width);
};

test("on a wide screen, the plugin's entries are tabs after Home, Wealth and Holdings and before Settings, and one opens its view under its label", async ({
  page,
}) => {
  await page.setViewportSize(wide);
  await page.goto("/");
  await expect(
    nav(page).getByRole("link", { name: "Probe overview" }),
  ).toBeVisible();
  // By plugin name, then entry name: details before overview.
  expect(await tabs(page)).toEqual([
    "Home",
    "Wealth",
    "Holdings",
    details,
    "Probe overview",
    "Settings",
  ]);
  await nav(page).getByRole("link", { name: "Probe overview" }).click();
  await expect(page).toHaveURL(/\/plugins\/probe\/overview$/);
  await expect(
    page.getByRole("heading", { level: 1, name: "Probe overview" }),
  ).toBeVisible();
  // On its own tab there is no frame and no Plugin badge: the view is under the label.
  await expect(
    page.getByRole("region", { name: "Probe (plugin)" }),
  ).toHaveCount(0);
  await expect(page.getByText("Plugin", { exact: true })).toHaveCount(0);
  await expect(
    page.getByRole("heading", { name: "Probe terms" }),
  ).toBeVisible();
  // Called with no parameters.
  await expect(page.getByText("Params: none")).toBeVisible();
  await expect(
    nav(page).getByRole("link", { name: "Probe overview" }),
  ).toHaveAttribute("aria-current", "page");
  await expect(
    nav(page).getByRole("link", { name: "Home" }),
  ).not.toHaveAttribute("aria-current");
  await shot(page, "navigation-wide", false);
  // Its button opens another view under the label, with the trail.
  await page.getByRole("button", { name: "Details" }).click();
  await expect(
    page.getByRole("heading", { name: "Probe detail", exact: true }),
  ).toBeVisible();
  const trail = page.getByRole("navigation", { name: "Breadcrumb" });
  await expect(
    trail.getByRole("button", { name: "Probe overview" }),
  ).toBeVisible();
  await trail.getByRole("button", { name: "Probe overview" }).click();
  await expect(
    page.getByRole("heading", { name: "Probe terms" }),
  ).toBeVisible();
  // A reload opens the same screen.
  await page.reload();
  await expect(
    page.getByRole("heading", { level: 1, name: "Probe overview" }),
  ).toBeVisible();
  await expect(page.getByText("Params: none")).toBeVisible();
  // Collapsed, the sidebar keeps the entry as an icon.
  await nav(page).getByRole("button", { name: "Collapse the menu" }).click();
  await expect(
    nav(page).getByRole("link", { name: "Probe overview" }),
  ).toBeVisible();
  await shot(page, "navigation-wide-collapsed", false);
  await nav(page).getByRole("button", { name: "Expand the menu" }).click();
});

test("on a phone, the bottom bar holds the entries beside Home, Wealth and Settings, and one opens its view", async ({
  page,
}) => {
  await page.setViewportSize(phone);
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Home" })).toBeAttached();
  const bar = await nav(page).boundingBox();
  expect(bar?.y).toBeGreaterThan(700);
  expect(await tabs(page)).toEqual([
    "Home",
    "Wealth",
    "Holdings",
    details,
    "Probe overview",
    "Settings",
  ]);
  await fits(page);
  await expect(
    nav(page)
      .getByRole("link", { name: "Probe overview" })
      .getByText("Probe overview"),
  ).toBeVisible();
  await shot(page, "navigation-phone-home", false);
  await nav(page).getByRole("link", { name: details }).click();
  await expect(page).toHaveURL(/\/plugins\/probe\/details$/);
  await expect(
    page.getByRole("heading", { level: 1, name: details }),
  ).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "Probe detail", exact: true }),
  ).toBeVisible();
  await expect(page.getByText("Params: none")).toBeVisible();
  // The active tab shows as much of its long label as fits, and the bar still fits.
  const active = nav(page).getByRole("link", { name: details });
  await expect(active).toHaveAttribute("aria-current", "page");
  await expect(active.getByText(details)).toBeVisible();
  await fits(page);
  await shot(page, "navigation-phone", false);
  // On a phone a pushed view names the view behind it.
  await nav(page).getByRole("link", { name: "Probe overview" }).click();
  await expect(
    page.getByRole("heading", { name: "Probe terms" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Details" }).click();
  const back = page.getByRole("button", { name: "Back to Probe overview" });
  await expect(back).toBeVisible();
  await expect(
    page.getByRole("navigation", { name: "Breadcrumb" }),
  ).toBeHidden();
  await expect(
    page.getByRole("heading", { name: "Probe detail", exact: true }),
  ).toBeVisible();
  await shot(page, "plugin-trail-phone", false);
  await back.click();
  await expect(
    page.getByRole("heading", { name: "Probe terms" }),
  ).toBeVisible();
});

test("an unknown plugin or entry at a plugin's address shows the not-found screen", async ({
  page,
}) => {
  for (const path of [
    "/plugins/probe/nowhere",
    "/plugins/nobody/overview",
    "/plugins/probe",
    "/plugins/probe/overview/more",
  ]) {
    await page.goto(path);
    await expect(
      page.getByRole("heading", { name: "Page not found" }),
    ).toBeVisible();
    await expect(
      page.getByRole("region", { name: "Probe (plugin)" }),
    ).toHaveCount(0);
  }
});

test("a plugin that is down shows its message under the entry's label, with Retry", async ({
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
  await page.goto("/plugins/probe/overview");
  await expect(
    page.getByRole("heading", { level: 1, name: "Probe overview" }),
  ).toBeVisible();
  await expect(
    page.getByRole("region", { name: "Probe (plugin)" }),
  ).toHaveCount(0);
  await expect(
    page.getByText("This plugin is enabled but not running."),
  ).toBeVisible();
  await expect(page.getByRole("button", { name: "Retry" })).toBeVisible();
  await shot(page, "navigation-down", false);
});

test("a nested screen names where it sits: breadcrumbs on a wide screen, Back with the parent's name on a phone", async ({
  page,
}) => {
  await page.setViewportSize(wide);
  await page.goto("/settings/version");
  const crumbs = page.getByRole("navigation", { name: "Breadcrumb" });
  await expect(crumbs).toBeVisible();
  expect(await crumbs.getByRole("link").allTextContents()).toEqual([
    "Settings",
  ]);
  await expect(
    page.getByRole("link", { name: "Back to Settings" }),
  ).toBeHidden();
  await shot(page, "trail-wide", false);

  await page.setViewportSize(phone);
  await page.goto("/settings/version");
  await expect(crumbs).toBeHidden();
  const back = page.getByRole("link", { name: "Back to Settings" });
  await expect(back).toBeVisible();
  await shot(page, "trail-phone", false);
  await back.click();
  await expect(page).toHaveURL(/\/settings$/);

  const brokerageRes = await page.request.post("/api/v1/brokerages", {
    data: { name: "Erste" },
  });
  expect(brokerageRes.status()).toBe(201);
  const brokerage = (await brokerageRes.json()) as Brokerage;
  const accountRes = await page.request.post("/api/v1/accounts", {
    data: { name: "Main", brokerageId: brokerage.id, currency: "EUR" },
  });
  expect(accountRes.status()).toBe(201);
  const account = (await accountRes.json()) as Account;
  await page.setViewportSize(phone);
  await page.goto(`/accounts/${account.id}`);
  await expect(page.getByRole("link", { name: "Back to Erste" })).toBeVisible();
  await page.mouse.wheel(0, 600);
  await expect(
    page.locator('[aria-hidden="true"]').filter({ hasText: /^Main$/ }),
  ).toHaveCSS("opacity", "1");
  await shot(page, "trail-phone-scrolled", false);
});

// Last: the probe stays disabled.
test("once the plugin is disabled, its tabs are gone and its addresses are not found", async ({
  page,
}) => {
  expect(
    (
      await page.request.post("/api/v1/plugins/probe/disable", { data: {} })
    ).status(),
  ).toBe(200);
  await page.goto("/plugins/probe/overview");
  await expect(
    page.getByRole("heading", { name: "Page not found" }),
  ).toBeVisible();
  expect(await tabs(page)).toEqual(["Home", "Wealth", "Holdings", "Settings"]);
});
