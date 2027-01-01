import { execFileSync } from "node:child_process";
import { cpSync, readFileSync, renameSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { expect, type Page, test } from "@playwright/test";
import { logIn } from "./session";

// The server's plugin folder: an empty one for this spec file (browser_test.go), filled by the tests below.
const pluginsDir = process.env.PLUGINS_DIR ?? "";
const unpack = (folder: string) =>
  cpSync(
    join("..", "acceptance", "testdata", "plugins", folder),
    join(pluginsDir, folder),
    { recursive: true },
  );

// Installs the test plugin (acceptance/testdata/probe, built by browser_test.go) as folder: probe, or prices, which
// serves everyone.
const installProbe = (folder: string) => {
  cpSync(
    join("..", "acceptance", "testdata", folder),
    join(pluginsDir, folder),
    { recursive: true },
  );
  const arch = process.arch === "x64" ? "amd64" : process.arch;
  cpSync(
    process.env.PROBE_BIN ?? "",
    join(pluginsDir, folder, "bin", `${process.platform}-${arch}`),
  );
};

// Waits until the server lists the plugin id as status: it reads a new or changed folder once it is the same in two
// scans a second apart.
const listedAs = (page: Page, id: string, status: string) =>
  expect
    .poll(
      async () => {
        const list = await (await page.request.get("/api/v1/plugins")).json();
        return list.items.find((p: { id: string }) => p.id === id)?.status;
      },
      { timeout: 10_000 },
    )
    .toBe(status);

// The Installed section of the Plugins list.
const installed = (page: Page) =>
  page.getByRole("region", { name: "Installed" });

// Opens a plugin's page from the list by its name.
const openPlugin = async (page: Page, name: RegExp) => {
  await installed(page).getByRole("link", { name }).click();
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
};

test.beforeEach(({ page }) => logIn(page.request));

// First in this file: the tests after it unpack plugins.
test("Settings leads to the Plugins page, which says when no plugin is installed", async ({
  page,
}) => {
  await page.goto("/settings");
  await page.getByRole("link", { name: /Plugins/ }).click();
  await expect(page.getByRole("heading", { name: "Plugins" })).toBeVisible();
  await expect(
    page
      .getByRole("navigation", { name: "Main" })
      .getByRole("link", { name: "Settings" }),
  ).toHaveAttribute("aria-current", "page");
  await expect(
    page
      .getByRole("region", { name: "Installed" })
      .getByText("No plugins are installed."),
  ).toBeVisible();
});

test("an unpacked plugin is listed with its name, version, description and status, and a manifest error is shown", async ({
  page,
}) => {
  unpack("example");
  unpack("wrong-api");
  await listedAs(page, "example", "disabled");
  await listedAs(page, "wrong-api", "invalid");
  await page.goto("/settings/plugins");
  const rows = installed(page).getByRole("listitem");
  await expect(rows).toHaveCount(2);
  await expect(rows.nth(0)).toContainText("Example Finance");
  await expect(rows.nth(0)).toContainText("Not enabled");
  await expect(rows.nth(1)).toContainText("wrong-api");
  await expect(rows.nth(1)).toContainText("Manifest error");

  await openPlugin(page, /^Example Finance/);
  await expect(
    page.getByRole("heading", { name: "Example Finance", level: 1 }),
  ).toBeVisible();
  await expect(page.getByText("Not enabled · 1.2.0")).toBeVisible();
  await expect(
    page.getByText("ID", { exact: true }).locator(".."),
  ).toContainText("example");
  await expect(
    page.getByText("Prices and ticker search from Example Finance."),
  ).toBeVisible();

  await page.goto("/settings/plugins");
  await openPlugin(page, /^wrong-api/);
  await expect(
    page.getByRole("heading", { name: "wrong-api", level: 1 }),
  ).toBeVisible();
  await expect(
    page.getByText(
      "apiVersion: must be 2, the plugin API this Grodt supports, not 3",
    ),
  ).toBeVisible();
});

test("the Plugins page shows a friendly line with Retry when the list cannot be loaded", async ({
  page,
}) => {
  test.setTimeout(30_000); // TanStack Query retries three times before it gives up
  await page.route("**/api/v1/plugins", (route) =>
    route.fulfill({ status: 500, body: "boom" }),
  );
  await page.goto("/settings/plugins");
  const section = page.getByRole("region", { name: "Installed" });
  await expect(
    section.getByText("This could not be loaded just now."),
  ).toBeVisible({ timeout: 20_000 });
  await page.unroute("**/api/v1/plugins");
  await section.getByRole("button", { name: "Retry" }).click();
  await expect(section.getByRole("listitem").first()).toBeVisible();
});

test("Enable shows the trust notice and starts the plugin, which then runs until Disable", async ({
  page,
}) => {
  installProbe("probe");
  await listedAs(page, "probe", "disabled");
  await page.goto("/settings/plugins");
  const row = installed(page)
    .getByRole("listitem")
    .filter({ hasText: "Probe" });
  await expect(row).toContainText("Not enabled");
  await openPlugin(page, /^Probe/);
  await page.getByRole("button", { name: "Enable", exact: true }).click();
  const sheet = page.getByRole("dialog", { name: "Enable Probe?" });
  await expect(sheet).toContainText(
    "A plugin is trusted code. Once enabled, it can read and change everything Grodt can",
  );
  await expect(sheet).not.toContainText("turns it on for every user");
  await sheet.getByRole("button", { name: "Enable" }).click();
  await expect(sheet).toBeHidden();
  await expect(page.getByText("Running · 1.0.0")).toBeVisible();
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Disable" }).click();
  await expect(page.getByText("Not enabled · 1.0.0")).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Enable", exact: true }),
  ).toBeVisible();
});

test("a plugin for everyone is enabled once, for every user, and every user may manage it", async ({
  page,
  browser,
}) => {
  installProbe("prices");
  await listedAs(page, "prices", "disabled");
  await page.goto("/settings/plugins");
  await openPlugin(page, /^Test Prices/);
  await expect(page.getByText("Everyone")).toBeVisible();
  await page.getByRole("button", { name: "Enable", exact: true }).click();
  const sheet = page.getByRole("dialog", { name: "Enable Test Prices?" });
  await expect(sheet).toContainText(
    "It serves everyone on this server, so enabling it turns it on for every user.",
  );
  await sheet.getByRole("button", { name: "Enable" }).click();
  await expect(page.getByText("Running · 1.0.0")).toBeVisible();

  execFileSync(process.env.GRODT_BIN ?? "", ["create-user", "Eve"], {
    input: "eve-password-for-tests\n",
  });
  const eve = await (await browser.newContext()).newPage();
  const login = await eve.request.post("/api/v1/session", {
    data: { username: "Eve", password: "eve-password-for-tests" },
  });
  expect(login.status()).toBe(201);
  await eve.request.patch("/api/v1/me", {
    data: { homeCurrency: "EUR", timeZone: "Europe/Budapest" },
  });
  await eve.goto("/settings/plugins");
  const eveRow = installed(eve)
    .getByRole("listitem")
    .filter({ hasText: "Test Prices" });
  await expect(eveRow).toContainText("Running");
  await openPlugin(eve, /^Test Prices/);
  await expect(eve.getByText("Everyone")).toBeVisible();
  await expect(eve.getByRole("button", { name: "More" })).toBeVisible();
  await expect(
    eve.getByRole("button", { name: "Enable", exact: true }),
  ).toHaveCount(0);
});

test("a restarting plugin shows why, and the page follows it until it runs again", async ({
  page,
}) => {
  const crashed = "its process exited (panic: boom)";
  let restarting = true;
  await page.route("**/api/v1/plugins", (route) => {
    const status = restarting ? "restarting" : "running";
    const error = restarting
      ? `${crashed}; restarting in 500ms`
      : `${crashed} and was restarted`;
    return route.fulfill({
      json: {
        items: [
          {
            id: "probe",
            name: "Probe",
            version: "1.0.0",
            description: "The test plugin.",
            installation: false,
            perUserSettings: false,
            status,
            error,
            asks: null,
            added: null,
            revision: "0".repeat(64),
            source: {
              kind: "folder",
              repo: null,
              tag: null,
              latestTag: null,
              latestVersion: null,
              checkError: null,
              tokenSet: false,
            },
          },
        ],
        nextCursor: null,
      },
    });
  });
  await page.goto("/settings/plugins");
  const row = page.getByRole("listitem").filter({ hasText: "Probe" });
  await expect(row).toContainText("Restarting");
  await openPlugin(page, /^Probe/);
  await expect(page.getByText("Restarting · 1.0.0")).toBeVisible();
  await expect(page.getByText(`${crashed}; restarting in 500ms`)).toBeVisible();
  // Without a reload.
  restarting = false;
  await expect(page.getByText("Running · 1.0.0")).toBeVisible();
  await expect(page.getByText(`${crashed} and was restarted`)).toBeVisible();
});

test("an update that asks for more waits for Confirm, which lists what is new, and then runs", async ({
  page,
}) => {
  // probe was installed by a test before, which left it disabled; here it is enabled, then its manifest changes.
  const manifest = join(pluginsDir, "probe", "manifest.json");
  await page.request.post("/api/v1/plugins/probe/enable", {
    data: { acknowledged: true },
  });
  const m = JSON.parse(readFileSync(manifest, "utf8"));
  m.version = "1.1.0";
  m.settings = { apiKey: { label: "API key", secret: true } };
  m.jobs = { nightly: { scope: "owner" } };
  writeFileSync(`${manifest}.new`, JSON.stringify(m));
  renameSync(`${manifest}.new`, manifest);
  await listedAs(page, "probe", "unconfirmed");

  await page.goto("/settings/plugins");
  const row = installed(page)
    .getByRole("listitem")
    .filter({ hasText: "Probe" });
  await expect(row).toContainText("To confirm");
  await openPlugin(page, /^Probe/);
  await expect(
    page.getByText(
      "Version 1.1.0 asks for more than was confirmed: Settings apiKey; Jobs nightly.",
    ),
  ).toBeVisible();
  await page.getByRole("button", { name: "Confirm", exact: true }).click();
  const sheet = page.getByRole("dialog", { name: "Confirm Probe?" });
  await expect(sheet).toContainText("New in version 1.1.0");
  await expect(sheet.getByRole("listitem")).toHaveText([
    "Settings: apiKey",
    "Jobs: nightly",
  ]);
  await expect(sheet).toContainText("A plugin is trusted code.");

  // While the sheet is open the folder changes to ask for more again: Confirm is refused, and the sheet then shows
  // what is new now.
  const shown = (
    await (await page.request.get("/api/v1/plugins")).json()
  ).items.find((p: { id: string }) => p.id === "probe").revision;
  m.providers = { "example-api": { perDay: 25 } };
  writeFileSync(`${manifest}.new`, JSON.stringify(m));
  renameSync(`${manifest}.new`, manifest);
  await expect
    .poll(
      async () =>
        (await (await page.request.get("/api/v1/plugins")).json()).items.find(
          (p: { id: string }) => p.id === "probe",
        ).revision,
      { timeout: 10_000 },
    )
    .not.toBe(shown);
  await sheet.getByRole("button", { name: "Confirm" }).click();
  await expect(sheet.getByRole("alert")).toContainText(
    "This plugin changed since it was shown.",
  );
  await expect(sheet.getByRole("listitem")).toHaveText([
    "Settings: apiKey",
    "Jobs: nightly",
    "Outside services: example-api",
  ]);
  await sheet.getByRole("button", { name: "Confirm" }).click();
  await expect(sheet).toBeHidden();
  await expect(page.getByText("Running · 1.1.0")).toBeVisible();
  await expect(page.locator("body")).not.toContainText("asks for more");
});

test("a user sets a plugin that needs setup up, and its secret is shown as set, never its value", async ({
  page,
}) => {
  // probe was left running by a test before, with the setting apiKey and the provider example-api, 25 a day; here
  // its API key becomes required, which asks for nothing new.
  const manifest = join(pluginsDir, "probe", "manifest.json");
  const m = JSON.parse(readFileSync(manifest, "utf8"));
  m.version = "1.2.0";
  m.settings.apiKey.required = true;
  writeFileSync(`${manifest}.new`, JSON.stringify(m));
  renameSync(`${manifest}.new`, manifest);
  await listedAs(page, "probe", "needs_setup");

  await page.goto("/settings/plugins");
  const row = installed(page)
    .getByRole("listitem")
    .filter({ hasText: "Probe" });
  await expect(row).toContainText("Needs setup");
  await openPlugin(page, /^Probe/);
  await expect(page.getByText("Set API key to start it.")).toBeVisible();
  await expect(page.getByText("Not set", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: /^API key/ }).click();
  const settings = page.getByRole("dialog", { name: "Settings of Probe" });
  const apiKey = settings.getByLabel("API key");
  await expect(apiKey).toHaveValue("");
  await expect(settings).toContainText("Required. Not set.");
  await apiKey.fill("fake-key-for-tests-browser");
  await settings.getByRole("button", { name: "Save" }).click();
  await expect(settings).toBeHidden();
  await expect(page.getByText("Running · 1.2.0")).toBeVisible();

  await page.getByRole("button", { name: /^example-api/ }).click();
  const limits = page.getByRole("dialog", {
    name: "Outside services of Probe",
  });
  await expect(
    limits.getByRole("group", { name: "example-api" }),
  ).toContainText(
    "Now: none a minute (the plugin's), 25 a day (the plugin's).",
  );
  const perDay = limits.getByLabel("Requests a day (UTC)");
  await expect(perDay).toHaveValue("");
  await expect(perDay).toHaveAttribute("placeholder", "25");
  await limits.getByLabel("Requests a minute").fill("5");
  await limits.getByRole("button", { name: "Save" }).click();
  await expect(limits).toBeHidden();

  await page.getByRole("button", { name: /^API key/ }).click();
  await expect(settings).toContainText("Set. A secret is never shown");
  await expect(settings.getByLabel("API key")).toHaveValue("");
  await expect(page.locator("body")).not.toContainText("fake-key-for-tests");
  const saved = await (
    await page.request.get("/api/v1/plugins/probe/settings")
  ).json();
  expect(saved.providers[0].override).toEqual({ perMinute: 5, perDay: null });
  // Saved again without typing a key, the secret stays.
  await settings.getByRole("button", { name: "Save" }).click();
  await expect(settings).toBeHidden();
  await expect(page.getByText("Running · 1.2.0")).toBeVisible();

  await page.getByRole("button", { name: /^example-api/ }).click();
  await expect(limits.getByLabel("Requests a minute")).toHaveValue("5");
  await expect(limits.getByLabel("Requests a day (UTC)")).toHaveValue("");
  await expect(
    limits.getByRole("group", { name: "example-api" }),
  ).toContainText("Now: 5 a minute (yours), 25 a day (the plugin's).");
});

test("a user sets their own plugin setting, and a secret is shown as set, never its value", async ({
  page,
}) => {
  // probe is running, with apiKey required, from the test before; here its manifest declares two settings each user
  // sets for themselves, which asks for more, so Adam confirms them again.
  const manifest = join(pluginsDir, "probe", "manifest.json");
  const m = JSON.parse(readFileSync(manifest, "utf8"));
  m.version = "1.3.0";
  m.settings.region = { label: "Region", perUser: true };
  m.settings.token = { label: "Token", secret: true, perUser: true };
  writeFileSync(`${manifest}.new`, JSON.stringify(m));
  renameSync(`${manifest}.new`, manifest);
  await listedAs(page, "probe", "unconfirmed");
  await page.request.post("/api/v1/plugins/probe/enable", {
    data: { acknowledged: true },
  });
  await listedAs(page, "probe", "running");

  await page.goto("/settings/plugins");
  await openPlugin(page, /^Probe/);
  await page.getByRole("button", { name: "My settings" }).click();
  const sheet = page.getByRole("dialog", { name: "My settings" });
  await expect(sheet.getByLabel("Region")).toHaveValue("");
  await expect(sheet.getByLabel("Token")).toHaveValue("");
  await expect(sheet).toContainText("Not set.");
  await sheet.getByLabel("Region").fill("eu");
  await sheet.getByLabel("Token").fill("t0k3n");
  await sheet.getByRole("button", { name: "Save" }).click();
  await expect(sheet).toBeHidden();

  await page.getByRole("button", { name: "My settings" }).click();
  await expect(sheet.getByLabel("Region")).toHaveValue("eu");
  await expect(sheet.getByLabel("Token")).toHaveValue("");
  await expect(sheet).toContainText("Set. A secret is never shown");
  await expect(page.locator("body")).not.toContainText("t0k3n");
});
