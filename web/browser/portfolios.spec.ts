import { expect, type Page, test } from "@playwright/test";
import { logIn } from "./session";

test.beforeEach(({ page }) => logIn(page.request));

/** Opens the "more" menu of a detail screen and chooses action. */
async function more(page: Page, action: string) {
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: action }).click();
}

test("portfolios are added with an icon and the flag, reordered, edited and deleted", async ({
  page,
}) => {
  await page.goto("/wealth");
  const portfolios = page.getByRole("region", { name: "Portfolios" });
  await expect(portfolios).toContainText("You have no portfolios yet.");

  // The first, with an icon chosen with the keyboard, not long-term.
  await portfolios.getByRole("button", { name: "Add" }).click();
  let sheet = page.getByRole("dialog", { name: "Add portfolio" });
  await expect(sheet.getByText("New portfolio", { exact: true })).toBeVisible();
  await expect(sheet.getByLabel("Name")).toBeFocused();
  await sheet.getByLabel("Name").fill("Retirement");
  await expect(sheet.getByText("Retirement", { exact: true })).toBeVisible();
  await sheet.getByRole("button", { name: /^Icon/ }).click();
  sheet = page.getByRole("dialog", { name: "Icon" });
  await expect(sheet.getByRole("heading", { name: "Icon" })).toBeVisible();
  await expect(sheet.getByRole("radio", { name: "Default" })).toBeChecked();
  // No choice is highlighted before the user picks one; Tab moves to the first radio.
  await expect(sheet.locator("button:focus")).toHaveCount(0);
  await expect(sheet.locator("input[type=radio]:focus")).toHaveCount(0);
  await page.keyboard.press("Tab");
  await expect(sheet.getByRole("radio", { name: "Default" })).toBeFocused();
  for (let i = 0; i < 4; i++) await page.keyboard.press("ArrowRight");
  await expect(sheet.getByRole("radio", { name: "Savings" })).toBeChecked();
  await expect(sheet.getByRole("radio", { name: "Savings" })).toBeFocused();
  await expect(
    sheet.getByRole("group", { name: "Money" }).getByRole("radio"),
  ).toHaveCount(18);
  await sheet.getByRole("button", { name: "Back" }).click();
  sheet = page.getByRole("dialog", { name: "Add portfolio" });
  // The form page starts with Name, a text field, so it takes the focus.
  await expect(sheet.getByLabel("Name")).toBeFocused();
  await sheet.getByLabel("Currency").selectOption("HUF");
  await sheet.getByRole("switch", { name: "Long-term money" }).uncheck();
  await sheet.getByRole("button", { name: "Add portfolio" }).click();
  await expect(sheet).toBeHidden();
  const retirement = portfolios.getByRole("link", { name: /Retirement/ });
  await expect(retirement).toContainText("HUF");
  await expect(retirement).not.toContainText("Excluded");

  // The second, with no icon, goes last.
  await portfolios.getByRole("button", { name: "Add portfolio" }).click();
  sheet = page.getByRole("dialog", { name: "Add portfolio" });
  await sheet.getByLabel("Name").fill("Travel");
  await sheet.getByLabel("Currency").selectOption("EUR");
  await sheet.getByRole("button", { name: "Add portfolio" }).click();
  await expect(sheet).toBeHidden();
  const rows = portfolios.getByRole("link");
  await expect(rows).toHaveText([/Retirement/, /Travel/]);
  await expect(rows.nth(1)).not.toContainText("Excluded");

  // Reordered with the keyboard; focus stays on the row that moved.
  await portfolios.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Reorder portfolios" }).click();
  const reorder = page.getByRole("dialog", { name: "Reorder portfolios" });
  const save = reorder.getByRole("button", { name: "Save" });
  await expect(save).toBeDisabled(); // nothing to save until a row moves
  await expect(
    reorder.getByRole("button", { name: "Move Retirement up" }),
  ).toBeDisabled();
  await reorder.getByRole("button", { name: "Move Travel up" }).focus();
  await page.keyboard.press("Enter");
  await expect(
    reorder.getByRole("button", { name: "Move Travel down" }),
  ).toBeFocused();
  await expect(reorder.getByRole("listitem")).toHaveText([
    /Travel/,
    /Retirement/,
  ]);
  await save.click();
  await expect(reorder).toBeHidden();
  await expect(rows).toHaveText([/Travel/, /Retirement/]);
  await page.reload();
  await expect(rows).toHaveText([/Travel/, /Retirement/]);

  // Its own screen: edited, its icon removed again, then deleted.
  await retirement.click();
  await expect(page).toHaveURL(/\/portfolios\/[0-9a-f-]+$/);
  await expect(page.getByRole("heading", { name: "Retirement" })).toBeVisible();
  await more(page, "Edit");
  const edit = page.getByRole("dialog", { name: "Edit portfolio" });
  await expect(
    edit.getByRole("switch", { name: "Long-term money" }),
  ).not.toBeChecked();
  await edit.getByLabel("Name").fill("Pension");
  await edit.getByRole("button", { name: /^Icon/ }).click();
  const iconPage = page.getByRole("dialog", { name: "Icon" });
  await expect(iconPage.getByRole("radio", { name: "Savings" })).toBeChecked();
  await iconPage.getByRole("radio", { name: "Default" }).click();
  // A click on a choice goes back to the form page by itself.
  await expect(edit.getByLabel("Name")).toBeVisible();
  await edit.getByRole("switch", { name: "Long-term money" }).check();
  await edit.getByRole("button", { name: "Save" }).click();
  await expect(edit).toBeHidden();
  await expect(page.getByRole("heading", { name: "Pension" })).toBeVisible();
  await more(page, "Edit");
  await expect(
    edit.getByRole("switch", { name: "Long-term money" }),
  ).toBeChecked();
  await page.keyboard.press("Escape");
  await expect(edit).toBeHidden();

  await more(page, "Delete");
  await page
    .getByRole("dialog", { name: "Delete portfolio" })
    .getByRole("button", { name: "Delete" })
    .click();
  await expect(page.getByRole("heading", { name: "Wealth" })).toBeAttached();
  await expect(rows).toHaveText([/Travel/]);
  await expect(portfolios.getByRole("button", { name: "More" })).toBeHidden();
});

test("a toggle row with a long hint keeps its switch inside the row on a phone", async ({
  page,
}) => {
  const portfolio = await (
    await page.request.post("/api/v1/portfolios", {
      data: { name: "Pension", currency: "EUR" },
    })
  ).json();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.addStyleTag({
    content:
      '* { font-family: "Liberation Mono", "DejaVu Sans Mono", monospace !important; }',
  });
  await page.goto(`/portfolios/${portfolio.id}`);
  await more(page, "Edit");
  const edit = page.getByRole("dialog", { name: "Edit portfolio" });
  const toggle = edit.getByRole("switch", { name: "Long-term money" });
  await expect(toggle).toBeVisible();
  const row = toggle.locator("xpath=ancestor::label[1]");
  const switchBox = await toggle.boundingBox();
  const rowBox = await row.boundingBox();
  expect(switchBox).not.toBeNull();
  expect(rowBox).not.toBeNull();
  expect(switchBox!.x + switchBox!.width).toBeLessThanOrEqual(
    rowBox!.x + rowBox!.width,
  );
});
