import { expect, test } from "@playwright/test";
import { logIn, tester } from "./session";

test.use({ timezoneId: "Europe/Budapest", locale: "hu-HU" });

test("a fresh install goes through onboarding to Home, logs out and logs in again", async ({
  page,
}) => {
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Welcome" })).toBeVisible();
  await expect(page.getByRole("navigation")).toHaveCount(0);
  const code = page.getByLabel("Setup code");
  await expect(code).toBeFocused();

  await code.fill("2222-2222-2222");
  await page.getByLabel("Username").fill(tester.username);
  await page.getByLabel("Password", { exact: true }).fill(tester.password);
  const confirm = page.getByLabel("Confirm password");
  await confirm.fill("other-password-for-tests");
  await page.getByRole("button", { name: "Create user" }).click();
  await expect(confirm).toHaveAccessibleDescription(
    "The passwords do not match.",
  );
  await expect(confirm).toBeFocused();
  await confirm.fill(tester.password);
  await page.getByRole("button", { name: "Create user" }).click();
  await expect(code).toHaveAccessibleDescription(/not the newest setup code/);
  await expect(code).toBeFocused();
  await code.fill(process.env.SETUP_CODE ?? "");
  await page.getByRole("button", { name: "Create user" }).click();

  // Step 2: no currency is chosen for the user, the time zone and the number and date format are the browser's, and
  // no other screen is reachable.
  await expect(
    page.getByRole("heading", { name: "Your preferences" }),
  ).toBeVisible();
  await expect(page.getByRole("navigation")).toHaveCount(0);
  const currency = page.getByLabel("Home currency");
  await expect(currency).toBeFocused();
  await expect(currency).toHaveValue("");
  await expect(page.getByLabel("Time zone")).toHaveValue("Europe/Budapest");
  const format = page.getByLabel("Number and date format");
  await expect(format).toHaveValue("hu-HU");
  await page.goto("/settings");
  await expect(
    page.getByRole("heading", { name: "Your preferences" }),
  ).toBeVisible();
  const cont = page.getByRole("button", { name: "Continue" });
  await expect(cont).toBeDisabled(); // the browser refuses an empty required select
  await currency.selectOption("HUF");
  await page.getByLabel("Time zone").selectOption("America/New_York");
  await format.selectOption("English (US)");
  await expect(cont).toBeEnabled();
  await cont.click();
  await expect(page.getByRole("heading", { name: "Prices" })).toBeVisible();
  await page.getByRole("button", { name: "Not now" }).click();
  await expect(page.getByRole("heading", { name: "Home" })).toBeAttached();
  await expect(page).toHaveURL(/\/$/);

  await page
    .getByRole("navigation", { name: "Main" })
    .getByRole("link", { name: "Settings" })
    .click();
  await expect(
    page.getByRole("link", { name: new RegExp(tester.username) }),
  ).toBeVisible();
  await page.getByRole("link", { name: /Region and currency/ }).click();
  await expect(format).toHaveValue("en-US");
  await page.goto("/settings");
  await page.getByRole("button", { name: "Log out" }).click();
  await expect(page.getByRole("heading", { name: "Log in" })).toBeVisible();
  await expect(page.getByRole("navigation")).toHaveCount(0);

  await page.getByLabel("Username").fill(tester.username.toLowerCase());
  await page.getByLabel("Password").fill("wrong-password-for-tests");
  await page.getByRole("button", { name: "Log in" }).click();
  await expect(page.getByRole("alert")).toHaveText(
    "The username or the password is wrong.",
  );
  await page.getByLabel("Password").fill(tester.password);
  await page.getByRole("button", { name: "Log in" }).click();
  await expect(page.getByRole("heading", { name: "Home" })).toBeAttached();
  await expect(page).toHaveURL(/\/$/);
});

test("a logged-out visitor to /settings logs in and lands on Settings", async ({
  page,
  request,
}) => {
  // request keeps its own cookies, so this only makes sure the user exists; the page stays logged out.
  await logIn(request);
  await page.goto("/settings");
  await expect(page.getByRole("heading", { name: "Log in" })).toBeVisible();
  await expect(page.getByLabel("Username")).toBeFocused();
  await page.getByLabel("Username").fill(tester.username);
  await page.getByLabel("Password").fill(tester.password);
  await page.getByRole("button", { name: "Log in" }).click();
  await expect(page.getByRole("heading", { name: "Settings" })).toBeVisible();
  await expect(page).toHaveURL(/\/settings$/);
});

test("a session that ended while a form was open shows login when it is saved", async ({
  page,
}) => {
  await logIn(page.request);
  await page.goto("/settings/account");
  const section = page.getByRole("region", { name: "Username" });
  await section.getByLabel("Username").fill(`${tester.username} Two`);
  // The session ends while the form is open: the browser forgets the cookie it would send.
  await page.context().clearCookies();
  await section.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("heading", { name: "Log in" })).toBeVisible();
  await expect(page.getByLabel("Username")).toBeVisible();
});

test("too many failed logins say how long to wait", async ({
  page,
  request,
}) => {
  await logIn(request);
  // The limit counts per minute of the clock: start early in one, so the six failures fall in the same minute.
  const second = new Date().getSeconds();
  if (second >= 45) await page.waitForTimeout((61 - second) * 1000);
  for (let i = 0; i < 5; i++) {
    const res = await request.post("/api/v1/session", {
      data: { username: "Nobody", password: "wrong-password-for-tests" },
    });
    expect(res.status()).toBe(401);
  }
  await page.goto("/");
  await page.getByLabel("Username").fill("Nobody");
  await page.getByLabel("Password").fill("wrong-password-for-tests");
  await page.getByRole("button", { name: "Log in" }).click();
  await expect(page.getByRole("alert")).toHaveText(
    /^Too many attempts\. Try again in \d+ seconds?\.$/,
  );
});
