import { expect, test } from "@playwright/test";
import type { Portfolio } from "../src/api.gen";
import { logIn } from "./session";

test.beforeEach(({ page }) => logIn(page.request));

test("plan lines are added, edited and deleted, and a line can have no portfolio", async ({
  page,
}) => {
  const portfolio: Portfolio = await (
    await page.request.post("/api/v1/portfolios", {
      data: { name: "Retirement", currency: "EUR" },
    })
  ).json();

  await page.goto("/plan");
  const plan = page.getByRole("region", { name: "Plan" });
  await expect(plan).toContainText("No plan lines yet.");

  await plan.getByRole("button", { name: "Add line" }).click();
  let sheet = page.getByRole("dialog", { name: "Plan line" });
  await sheet.getByLabel("Portfolio").selectOption(portfolio.id);
  await sheet.getByLabel("Amount").fill("25");
  await sheet.getByLabel("How often").selectOption("weekly");
  await sheet.getByRole("button", { name: "Save" }).click();
  await expect(sheet).toBeHidden();
  const row = plan.getByRole("button", { name: /Retirement/ });
  await expect(row).toContainText("Retirement");
  await expect(row).toContainText("€25.00 · Weekly");

  await row.click();
  sheet = page.getByRole("dialog", { name: "Plan line" });
  await sheet.getByLabel("How often").selectOption("monthly");
  await sheet.getByRole("button", { name: "Save" }).click();
  await expect(sheet).toBeHidden();
  await expect(plan.getByRole("button", { name: /Retirement/ })).toContainText(
    "· Monthly",
  );

  await plan.getByRole("button", { name: /Retirement/ }).click();
  sheet = page.getByRole("dialog", { name: "Plan line" });
  await sheet.getByRole("button", { name: "Delete line" }).click();
  const confirm = page.getByRole("dialog", { name: "Delete line" });
  await confirm.getByRole("button", { name: "Delete" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(plan).toContainText("No plan lines yet.");

  await plan.getByRole("button", { name: "Add line" }).click();
  sheet = page.getByRole("dialog", { name: "Plan line" });
  await sheet.getByLabel("Portfolio").selectOption("");
  await sheet.getByLabel("Amount").fill("25");
  await sheet.getByRole("button", { name: "Save" }).click();
  await expect(sheet).toBeHidden();
  await expect(plan).toContainText("No portfolio");
});
