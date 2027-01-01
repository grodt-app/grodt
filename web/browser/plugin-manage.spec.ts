import { expect, type Page, test } from "@playwright/test";
import { logIn, tester } from "./session";

// The fake GitHub of browser_test.go (acceptance/github_test.go): grodt-app/plugin-probe has the releases v1.0.0 and
// v1.1.0, each an archive of the probe plugin, and the pre-release v1.1.0-rc.1.
const repo = "grodt-app/plugin-probe";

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

// Installs v1.0.0 of the fake through the API, as a user whose password confirms it, unless a test before this one
// left the probe plugin installed; then waits until the server lists it.
async function installV100(page: Page) {
  const list = await (await page.request.get("/api/v1/plugins")).json();
  if (list.items.some((p: { id: string }) => p.id === "probe")) return;
  const preview = await page.request.post("/api/v1/plugin-installs/preview", {
    data: { repo, tag: "v1.0.0", token: "" },
  });
  expect(preview.status()).toBe(200);
  const p = await preview.json();
  const install = await page.request.post("/api/v1/plugin-installs", {
    data: {
      repo,
      tag: "v1.0.0",
      token: "",
      sha256: p.sha256,
      password: tester.password,
    },
  });
  expect(install.status()).toBe(201);
  await listedAs(page, "probe", "disabled");
}

// The Installed section of the Plugins list.
const installed = (page: Page) =>
  page.getByRole("region", { name: "Installed" });

// Opens a plugin's page from the list by its name.
const openPlugin = async (page: Page, name: RegExp) => {
  await installed(page).getByRole("link", { name }).click();
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
};

test.beforeEach(({ page }) => logIn(page.request));

test("a user updates an installed plugin", async ({ page }) => {
  test.setTimeout(60_000);
  await installV100(page);
  await page.goto("/settings/plugins");
  const row = installed(page)
    .getByRole("listitem")
    .filter({ hasText: "Probe" });

  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Check for updates" }).click();
  await expect(row).toContainText("Update", { timeout: 30_000 });

  await openPlugin(page, /^Probe/);
  await expect(
    page.getByRole("heading", { name: "Probe", level: 1 }),
  ).toBeVisible();
  await expect(page.getByText("Not enabled · 1.0.0")).toBeVisible();
  // The plugin is disabled, so its update opens from About's Version row rather than the header's action.
  await page.getByRole("button", { name: /^Version/ }).click();
  const sheet = page.getByRole("dialog", { name: "Update Probe" });
  await expect(sheet.getByLabel("Version")).toHaveValue("v1.1.0");
  await expect(sheet.getByLabel("Version")).not.toContainText("v1.1.0-rc.1");
  await expect(sheet).toContainText("It asks for nothing new.");
  await expect(sheet.getByLabel("Your password")).toHaveCount(0);
  await sheet.getByRole("button", { name: "Update to v1.1.0" }).click();
  await expect(sheet).toBeHidden();
  await expect(page.getByText("Not enabled · 1.1.0")).toBeVisible({
    timeout: 15_000,
  });
});

test("a user removes a plugin and its data", async ({ page }) => {
  test.setTimeout(60_000);
  await installV100(page);
  await page.goto("/settings/plugins");
  const row = installed(page)
    .getByRole("listitem")
    .filter({ hasText: "Probe" });
  await openPlugin(page, /^Probe/);
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "GitHub token" }).click();
  const token = page.getByRole("dialog", { name: "GitHub token" });
  await expect(token).toContainText("No token is set.");
  await token.getByRole("button", { name: "Close" }).click();

  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Remove" }).click();
  const sheet = page.getByRole("dialog", { name: "Remove Probe?" });
  await sheet.getByLabel("Also delete its data").check();
  await expect(sheet).toContainText(
    "This deletes 0 documents of 0 users, 0 shared documents, 0 settings and 0 enablings.",
  );
  await sheet.getByLabel("Type probe to confirm").fill("probe");
  await sheet.getByLabel("Your password").fill(tester.password);
  await sheet.getByRole("button", { name: "Remove", exact: true }).click();
  await expect(sheet).toBeHidden();
  await expect(page).toHaveURL(/\/settings\/plugins$/);
  await expect(row).toHaveCount(0, { timeout: 15_000 });
});

test("a wrong id removes nothing", async ({ page }) => {
  test.setTimeout(60_000);
  await installV100(page);
  await page.goto("/settings/plugins");
  const row = installed(page)
    .getByRole("listitem")
    .filter({ hasText: "Probe" });
  await openPlugin(page, /^Probe/);
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Remove" }).click();
  const sheet = page.getByRole("dialog", { name: "Remove Probe?" });
  await sheet.getByLabel("Also delete its data").check();
  await sheet.getByLabel("Type probe to confirm").fill("prob");
  await sheet.getByLabel("Your password").fill(tester.password);
  await sheet.getByRole("button", { name: "Remove", exact: true }).click();
  await expect(sheet).toContainText("Type probe to delete its data.");
  await expect(sheet).toBeVisible();
  await page.goto("/settings/plugins");
  await expect(row).toBeVisible();
});

test("a user changes a plugin's token", async ({ page }) => {
  test.setTimeout(60_000);
  await installV100(page);
  await page.goto("/settings/plugins");
  await openPlugin(page, /^Probe/);
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "GitHub token" }).click();
  const sheet = page.getByRole("dialog", { name: "GitHub token" });
  await expect(sheet).toContainText("No token is set.");
  await sheet.getByLabel("New token").fill("t0k-test");
  await sheet.getByLabel("Your password").fill(tester.password);
  await sheet.getByRole("button", { name: "Save token" }).click();
  await expect(sheet).toContainText("Saved.");
  await expect(sheet).toContainText("A token is set.");

  await sheet.getByLabel("Your password").fill(tester.password);
  await sheet.getByRole("button", { name: "Save token" }).click();
  await expect(sheet).toContainText("No token is set.");
});
