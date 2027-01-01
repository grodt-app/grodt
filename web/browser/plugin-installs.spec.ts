import { expect, test } from "@playwright/test";
import { logIn } from "./session";

test.beforeEach(({ page }) => logIn(page.request));

test("a user installs a plugin from the plugin directory", async ({ page }) => {
  await page.goto("/settings/plugins");
  await page.getByRole("button", { name: "Browse plugins" }).click();
  await expect(
    page.getByRole("heading", { name: "Add a plugin" }),
  ).toBeVisible();
  await expect(
    page.getByRole("region", { name: "Prices and equity search" }),
  ).toContainText("Yahoo Finance");
  await expect(
    page.getByRole("region", { name: "More plugins" }),
  ).toContainText("Probe");
  await page.getByLabel("Search plugins").fill("prob");
  await expect(page.getByText("Yahoo Finance")).toBeHidden();
  await expect(page.getByRole("link", { name: "Probe" })).toContainText(
    "grodt-app",
  );
  await page.getByRole("link", { name: "Probe" }).click();
  await expect(
    page.getByRole("heading", { level: 1, name: "Probe" }),
  ).toBeVisible();
  await expect(page.getByText("GitHub · grodt-app/plugin-probe")).toBeVisible();
  const version = page.getByRole("button", { name: /Version/ });
  await expect(version).toContainText("v1.1.0 (newest)");
  await version.click();
  const versions = page.getByRole("dialog", { name: "Version" });
  await expect(versions).toBeVisible();
  await expect(versions.getByText("v1.1.0-rc.1")).toBeHidden();
  await versions.getByLabel("Show pre-releases").check();
  await expect(versions.getByText("v1.1.0-rc.1")).toBeVisible();
  await versions.getByText("v1.0.0", { exact: true }).click();
  await expect(versions).toBeHidden();
  await expect(version).toContainText("v1.0.0");
  await page.getByRole("button", { name: "Install", exact: true }).click();
  await expect(page).toHaveURL(/\/settings\/plugins\/probe$/, {
    timeout: 15_000,
  });
  await expect(page.getByText("Running · 1.0.0")).toBeVisible({
    timeout: 15_000,
  });
});

test("a repository that does not exist says so", async ({ page }) => {
  await page.goto("/settings/plugins");
  await page.getByRole("button", { name: "Browse plugins" }).click();
  await page.getByRole("button", { name: /From a GitHub address/ }).click();
  const sheet = page.getByRole("dialog", { name: "From a GitHub address" });
  await sheet.getByLabel("Address").fill("nobody/nothing");
  await sheet.getByRole("button", { name: "Find plugin" }).click();
  await expect(
    sheet.getByText("Not found, or the token cannot read it."),
  ).toBeVisible();
  await expect(sheet.getByLabel("Token")).toBeVisible();
});
