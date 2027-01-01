import { expect, type Page, test } from "@playwright/test";
import { logIn, tester } from "./session";

// The fake GitHub of browser_test.go (acceptance/github_test.go): grodt-app/plugin-probe has the release v1.0.0 and the
// pre-release v1.1.0-rc.1, each an archive of the probe plugin.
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

test.beforeEach(({ page }) => logIn(page.request));

test("a user installs a plugin from GitHub and enables it", async ({
  page,
}) => {
  await page.goto("/settings/plugins");
  await page.getByRole("button", { name: "Install from GitHub" }).click();
  const sheet = page.getByRole("dialog", { name: "Install from GitHub" });
  await sheet.getByLabel("Repository").fill(repo);
  await sheet.getByRole("button", { name: "Find releases" }).click();
  const version = sheet.getByLabel("Version");
  await expect(version).toContainText("v1.1.0");
  await expect(version).toContainText("v1.0.0");
  await expect(version).not.toContainText("v1.1.0-rc.1");
  await sheet.getByLabel("Show pre-releases").check();
  await expect(version).toContainText("v1.1.0-rc.1");
  await sheet.getByLabel("Show pre-releases").uncheck();
  await expect(version).not.toContainText("v1.1.0-rc.1");
  await version.selectOption("v1.0.0");

  await sheet.getByRole("button", { name: "Preview" }).click();
  await expect(sheet.getByRole("heading", { name: "Probe" })).toBeVisible();
  await expect(sheet).toContainText("probe · 1.0.0");
  // The probe is not installation-wide: any user enables it for themselves, which starts it on the server.
  await expect(
    sheet.getByText(
      "Any user can enable it for themselves, which starts it on the server.",
    ),
  ).toBeVisible();
  await sheet.getByLabel("Your password").fill("wrong-password");
  await sheet.getByRole("button", { name: "Install", exact: true }).click();
  await expect(sheet.getByText("This is not your password.")).toBeVisible();
  await sheet.getByLabel("Your password").fill(tester.password);
  await sheet.getByRole("button", { name: "Install", exact: true }).click();
  await expect(sheet).toBeHidden();

  await listedAs(page, "probe", "disabled");
  await page.reload();
  const row = page
    .getByRole("region", { name: "Installed" })
    .getByRole("listitem")
    .filter({ hasText: "Probe" });
  await expect(row).toContainText("Not enabled");
  await page
    .getByRole("region", { name: "Installed" })
    .getByRole("link", { name: /^Probe/ })
    .click();
  await expect(page.getByText("GitHub · grodt-app/plugin-probe")).toBeVisible();
  await page.getByRole("button", { name: "Enable", exact: true }).click();
  await page
    .getByRole("dialog", { name: "Enable Probe?" })
    .getByRole("button", { name: "Enable" })
    .click();
  await expect(page.getByText("Running · 1.0.0")).toBeVisible();
});

test("a repository that does not exist says so", async ({ page }) => {
  await page.goto("/settings/plugins");
  await page.getByRole("button", { name: "Install from GitHub" }).click();
  const sheet = page.getByRole("dialog", { name: "Install from GitHub" });
  await sheet.getByLabel("Repository").fill("nobody/nothing");
  await sheet.getByRole("button", { name: "Find releases" }).click();
  await expect(
    sheet.getByText("Not found, or the token cannot read it."),
  ).toBeVisible();
});
