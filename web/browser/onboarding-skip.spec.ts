import { expect, test } from "@playwright/test";

test.use({ timezoneId: "Europe/Budapest", locale: "hu-HU" });

test("the first user skips Prices, and Home says no provider is enabled", async ({
  page,
}) => {
  const code = process.env.SETUP_CODE ?? "";
  await page.goto(`/setup#${code}`);
  await page.getByLabel("Username").fill("Tester");
  await page.getByLabel("Password", { exact: true }).fill("password-for-tests");
  await page.getByLabel("Confirm password").fill("password-for-tests");
  await page.getByRole("button", { name: "Create user" }).click();

  await expect(
    page.getByRole("heading", { name: "Your preferences" }),
  ).toBeVisible();
  await page.getByLabel("Home currency").selectOption("EUR");
  await page.getByRole("button", { name: "Continue" }).click();
  await expect(page.getByRole("heading", { name: "Prices" })).toBeVisible();
  await page.getByRole("button", { name: "Not now" }).click();

  await expect(page.getByRole("heading", { name: "Home" })).toBeAttached();
  const notice = page.getByRole("link", {
    name: "No market-data provider is enabled: install one in Settings → Plugins.",
  });
  await expect(notice).toBeVisible();
  await notice.click();
  await expect(page).toHaveURL(/\/settings\/plugins$/);
});
