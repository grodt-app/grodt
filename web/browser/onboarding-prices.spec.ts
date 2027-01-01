import { expect, test } from "@playwright/test";

test.use({ timezoneId: "Europe/Budapest", locale: "hu-HU" });

test("the setup address fills in the code, and the first user installs and enables Yahoo Finance", async ({
  page,
}) => {
  const code = process.env.SETUP_CODE ?? "";
  await page.goto(`/setup#${code}`);
  await expect(page.getByLabel("Setup code")).toHaveValue(code);
  await page.getByLabel("Username").fill("Tester");
  await page.getByLabel("Password", { exact: true }).fill("password-for-tests");
  await page.getByLabel("Confirm password").fill("password-for-tests");
  await page.getByRole("button", { name: "Create user" }).click();

  await expect(
    page.getByRole("heading", { name: "Your preferences" }),
  ).toBeVisible();
  await expect(page).not.toHaveURL(/#/);
  await page.getByLabel("Home currency").selectOption("EUR");
  await page.getByRole("button", { name: "Continue" }).click();

  await expect(page.getByRole("heading", { name: "Prices" })).toBeVisible();
  await expect(page.getByLabel("Token, for a private repository")).toHaveCount(
    0,
  );
  await expect(page.getByLabel("Your password")).toHaveCount(0);
  await page.getByRole("button", { name: "Install and enable" }).click();
  await expect(page.getByRole("heading", { name: "Home" })).toBeAttached({
    timeout: 30_000,
  });

  const list = await (await page.request.get("/api/v1/plugins")).json();
  const probe = list.items.find((p: { id: string }) => p.id === "probe");
  expect(probe).toBeDefined();
  expect(probe.status).not.toBe("disabled");
  expect(probe.status).not.toBe("unavailable");
});
