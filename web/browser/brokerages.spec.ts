import { expect, type Page, test } from "@playwright/test";
import type { Account, Brokerage } from "../src/api.gen";
import { logIn } from "./session";

test.beforeEach(({ page }) => logIn(page.request));

/** Opens the "more" menu of a detail screen and chooses action. */
async function more(page: Page, action: string) {
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: action }).click();
}

test("a brokerage and an account are added, the account renamed on its screen, and both deleted", async ({
  page,
}) => {
  await page.goto("/wealth");
  const brokerages = page.getByRole("region", { name: "Brokerages" });
  await brokerages.getByRole("button", { name: "Add" }).click();
  const sheet = page.getByRole("dialog", { name: "Add brokerage" });
  await expect(sheet.getByLabel("Name")).toBeFocused();
  await sheet.getByLabel("Name").fill("Erste Bank");
  await expect(sheet.getByText("Erste Bank")).toBeVisible();
  await sheet.getByRole("button", { name: "Add brokerage" }).click();
  await expect(sheet).toBeHidden();
  const row = brokerages.getByRole("link", { name: /Erste Bank/ });
  await expect(row).toContainText("No accounts");
  await expect(row).toContainText("EB");

  await row.click();
  await expect(page).toHaveURL(/\/brokerages\/[0-9a-f-]+$/);
  await expect(page.getByRole("heading", { name: "Erste Bank" })).toBeVisible();
  await expect(
    page
      .getByRole("navigation", { name: "Main" })
      .getByRole("link", { name: "Wealth" }),
  ).toHaveAttribute("aria-current", "page");
  const accounts = page.getByRole("region", { name: "Accounts" });
  await accounts.getByRole("button", { name: "Add" }).click();
  const add = page.getByRole("dialog", { name: "Add account" });
  await expect(add.getByText("New account")).toBeVisible();
  await expect(add.locator('[data-kind="empty"]')).toBeVisible();
  await add.getByLabel("Name").fill("Main");
  await expect(add.getByText("Main")).toHaveText("Main");
  await add.getByLabel("Currency").selectOption("HUF");
  await add.getByRole("button", { name: "Add account" }).click();
  await expect(add).toBeHidden();
  await expect(accounts.getByRole("link", { name: /Main/ })).toContainText(
    "HUF",
  );

  await accounts.getByRole("link", { name: /Main/ }).click();
  await expect(page).toHaveURL(/\/accounts\/[0-9a-f-]+$/);
  await expect(page.getByRole("heading", { name: "Main" })).toBeVisible();
  const details = page.getByRole("region", { name: "Details" });
  await expect(details).toContainText("Erste Bank");
  await expect(details).toContainText("HUF");

  // Escape closes the sheet and gives focus back to the "more" button.
  await more(page, "Edit");
  const edit = page.getByRole("dialog", { name: "Edit account" });
  await expect(edit.getByLabel("Name")).toHaveValue("Main");
  await page.keyboard.press("Escape");
  await expect(edit).toBeHidden();
  await expect(page.getByRole("button", { name: "More" })).toBeFocused();
  await more(page, "Edit");
  await edit.getByLabel("Name").fill("Everyday");
  await edit.getByLabel("Currency").selectOption("EUR");
  await edit.getByRole("button", { name: "Save" }).click();
  await expect(edit).toBeHidden();
  await expect(page.getByRole("heading", { name: "Everyday" })).toBeVisible();
  await expect(details).toContainText("EUR");

  await more(page, "Delete");
  await page
    .getByRole("dialog", { name: "Delete account" })
    .getByRole("button", { name: "Delete" })
    .click();
  await expect(page.getByRole("heading", { name: "Erste Bank" })).toBeVisible();
  await expect(accounts).toContainText("This brokerage has no accounts yet.");

  await more(page, "Delete");
  await page
    .getByRole("dialog", { name: "Delete brokerage" })
    .getByRole("button", { name: "Delete" })
    .click();
  await expect(page.getByRole("heading", { name: "Wealth" })).toBeAttached();
  await expect(brokerages).toContainText("You have no brokerages yet.");
});

test("a brokerage's back link is named Wealth and leads to the Wealth heading", async ({
  page,
}) => {
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", {
      data: { name: "Backlink Bank" },
    })
  ).json();
  await page.goto(`/brokerages/${b.id}`);
  const back = page
    .getByRole("navigation", { name: "Breadcrumb" })
    .getByRole("link", { name: "Wealth", exact: true });
  await expect(back).toBeVisible();
  await back.click();
  await expect(page).toHaveURL(/\/wealth$/);
  await expect(
    page.getByRole("heading", { level: 1, name: "Wealth" }),
  ).toBeVisible();
});

test("a brokerage that has an account is not deleted, and a duplicate name is refused, each saying why", async ({
  page,
}) => {
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", {
      data: { name: "Revolut" },
    })
  ).json();
  const a: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Stocks", brokerageId: b.id, currency: "USD" },
    })
  ).json();
  expect(a.brokerageId).toBe(b.id);

  await page.goto(`/brokerages/${b.id}`);
  await more(page, "Delete");
  const del = page.getByRole("dialog", { name: "Delete brokerage" });
  await del.getByRole("button", { name: "Delete" }).click();
  await expect(del.getByRole("alert")).toHaveText(
    "This brokerage still has accounts. Delete them or move them to another brokerage first.",
  );
  await del.getByRole("button", { name: "Close" }).click();
  await expect(del).toBeHidden();

  await page
    .getByRole("region", { name: "Accounts" })
    .getByRole("button", { name: "Add account" })
    .click();
  const add = page.getByRole("dialog", { name: "Add account" });
  await add.getByLabel("Name").fill("STOCKS");
  await add.getByLabel("Currency").selectOption("USD");
  await add.getByRole("button", { name: "Add account" }).click();
  await expect(add.getByLabel("Name")).toHaveAccessibleDescription(
    "This brokerage has an account with this name already.",
  );
  await expect(add.getByLabel("Name")).toBeFocused();
});
