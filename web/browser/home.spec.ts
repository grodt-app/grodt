import { expect, test } from "@playwright/test";
import type { Account, Brokerage, Portfolio } from "../src/api.gen";
import { todayIn } from "../src/money";
import { chooseType, pickInstrument } from "./chooser";
import { logIn } from "./session";

test.beforeEach(({ page }) => logIn(page.request));

test("a new user sees Start with your plan and Add a plan line opens the plan", async ({
  page,
}) => {
  await page.goto("/");
  await expect(
    page.getByRole("heading", { name: "Start with your plan" }),
  ).toBeVisible();
  await expect(
    page.getByText("Add what you mean to invest, and how often."),
  ).toBeVisible();
  await page.getByRole("link", { name: "Add a plan line" }).click();
  await expect(page).toHaveURL(/\/plan$/);
});

test("Home shows the month, invests in a plan line, marks it done and shows the years", async ({
  page,
}) => {
  const post = async <T>(path: string, data: unknown): Promise<T> => {
    const res = await page.request.post(path, { data });
    expect(res.status()).toBe(201);
    return res.json();
  };
  const brokerage = await post<Brokerage>("/api/v1/brokerages", {
    name: "Erste",
  });
  const account = await post<Account>("/api/v1/accounts", {
    name: "Main",
    brokerageId: brokerage.id,
    currency: "EUR",
  });
  const portfolio = await post<Portfolio>("/api/v1/portfolios", {
    name: "Retirement",
    currency: "EUR",
    longTerm: true,
  });
  const instrument = await page.request.post("/api/v1/instruments", {
    data: {
      symbol: "ASML",
      exchange: "XAMS",
      currency: "EUR",
      name: "ASML Holding",
    },
  });
  expect(instrument.status()).toBe(200);
  await post("/api/v1/plan-lines", {
    portfolioId: portfolio.id,
    amount: { amount: "100", currency: "EUR" },
    period: "monthly",
  });
  const today = todayIn("Europe/Budapest");
  const monthName = new Intl.DateTimeFormat("en-GB", {
    month: "long",
    timeZone: "UTC",
  }).format(new Date(`${today}T12:00:00Z`));

  await page.goto("/");
  await expect(page.getByRole("region", { name: "Total" })).toBeVisible();
  await expect(page.getByRole("heading", { name: monthName })).toBeVisible();
  const month = page.getByRole("region", { name: monthName });
  const row = month.getByRole("listitem").filter({ hasText: "Retirement" });
  await expect(row).toContainText("Retirement");
  await expect(row).toContainText("· Monthly");
  await expect(page.getByRole("region", { name: "Year by year" })).toHaveCount(
    0,
  );

  await row.getByRole("button", { name: "Invest" }).click();
  const sheet = page.getByRole("dialog", { name: "Add transaction" });
  await expect(sheet).toBeVisible();
  await chooseType(sheet, "Buy");
  await pickInstrument(sheet, "ASML · XAMS · EUR");
  await expect(
    sheet.getByRole("heading", { name: "Buy ASML", exact: true }),
  ).toBeVisible();
  await expect(sheet.getByLabel("Portfolio")).toHaveValue(portfolio.id);
  await expect(sheet.getByLabel("Account")).toHaveValue(account.id);
  await sheet.getByLabel("Total paid · EUR").fill("100");
  await sheet.getByLabel("Quantity").fill("1");
  await sheet.getByRole("button", { name: "Add buy" }).click();
  await expect(sheet).toBeHidden();

  await expect(row.getByRole("img", { name: "Done" })).toBeVisible();
  await expect(row.getByRole("button", { name: "Invest" })).toHaveCount(0);
  await expect(
    page.getByRole("region", { name: "Year by year" }),
  ).toBeVisible();

  await month.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Edit plan" }).click();
  await expect(page).toHaveURL(/\/plan$/);
});
