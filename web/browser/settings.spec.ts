import { expect, test } from "@playwright/test";
import { logIn, tester } from "./session";

test.beforeEach(({ page }) => logIn(page.request));

test("the home currency, time zone and number and date format are changed in Settings and stay after a reload", async ({
  page,
}) => {
  await page.goto("/settings/region");
  const section = page.getByRole("region", {
    name: "Currency, time zone and formats",
  });
  const format = section.getByLabel("Number and date format");
  const currency = section.getByLabel("Home currency");
  await expect(currency).toHaveValue("EUR");
  await expect(currency).toHaveCSS("appearance", "none");
  expect((await currency.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(
    48,
  );
  await expect(section.getByLabel("Time zone")).toHaveValue("Europe/Budapest");
  await currency.selectOption("USD");
  await section.getByLabel("Time zone").selectOption("Asia/Tokyo");
  await format.selectOption("Hungarian");
  await section.getByRole("button", { name: "Save" }).click();
  await expect(section.getByRole("status")).toHaveText("Saved.");
  await page.reload();
  await expect(section.getByLabel("Home currency")).toHaveValue("USD");
  await expect(section.getByLabel("Time zone")).toHaveValue("Asia/Tokyo");
  await expect(format).toHaveValue("hu-HU");
});

test("an invalid username is refused next to the field, and a new one is saved", async ({
  page,
}) => {
  await page.goto("/settings/account");
  const section = page.getByRole("region", { name: "Username" });
  const field = section.getByLabel("Username");
  await field.fill("Tester Two");
  await section.getByRole("button", { name: "Save" }).click();
  await expect(field).toHaveAccessibleDescription(/Use 1 to 32 letters/);
  await expect(field).toBeFocused();
  await field.fill("tester");
  await section.getByRole("button", { name: "Save" }).click();
  await expect(section.getByRole("status")).toHaveText("Saved.");
  await page.goto("/settings");
  await expect(page.getByRole("link", { name: /tester/ })).toBeVisible();
  await page.goto("/settings/account");
  await field.fill(tester.username);
  await section.getByRole("button", { name: "Save" }).click();
  await expect(section.getByRole("status")).toHaveText("Saved.");
  await page.goto("/settings");
  await expect(
    page.getByRole("link", { name: new RegExp(tester.username) }),
  ).toBeVisible();
});

// Last in this file: the tests above log in with the old password.
test("a changed password is the one that logs in", async ({ page }) => {
  const newPassword = "new-password-for-tests";
  await page.goto("/settings/account");
  const section = page.getByRole("region", { name: "Password" });
  await section.getByLabel("Current password").fill("wrong-password-for-tests");
  await section.getByLabel("New password", { exact: true }).fill(newPassword);
  const confirm = section.getByLabel("Confirm new password");
  await confirm.fill("other-password-for-tests");
  await section.getByRole("button", { name: "Change password" }).click();
  await expect(confirm).toHaveAccessibleDescription(
    "The passwords do not match.",
  );
  await expect(confirm).toBeFocused();
  await confirm.fill(newPassword);
  await section.getByRole("button", { name: "Change password" }).click();
  await expect(
    section.getByLabel("Current password"),
  ).toHaveAccessibleDescription("This is not your current password.");
  await section.getByLabel("Current password").fill(tester.password);
  await section.getByRole("button", { name: "Change password" }).click();
  await expect(section.getByRole("status")).toHaveText(/Password changed/);
  await expect(section.getByLabel("New password", { exact: true })).toHaveValue(
    "",
  );
  await expect(confirm).toHaveValue("");

  await page.goto("/settings");
  await page.getByRole("button", { name: "Log out" }).click();
  await expect(page.getByRole("heading", { name: "Log in" })).toBeVisible();
  await page.getByLabel("Username").fill(tester.username);
  await page.getByLabel("Password").fill(tester.password);
  await page.getByRole("button", { name: "Log in" }).click();
  await expect(page.getByRole("alert")).toHaveText(
    "The username or the password is wrong.",
  );
  await page.getByLabel("Password").fill(newPassword);
  await page.getByRole("button", { name: "Log in" }).click();
  await expect(page.getByRole("heading", { name: "Home" })).toBeAttached();
});
