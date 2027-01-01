import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { expect, type Page, test } from "@playwright/test";
import { formatDate, todayIn } from "../src/money";
import { lastWeekday } from "./dates";
import { enableMarket, marketDir } from "./market";
import { logIn } from "./session";

// Data freshness: Home shows a quiet line while a held instrument's price is more than five days older than the
// user's today, on the real clock the server runs by here (browser_test.go).

test.beforeEach(({ page }) => logIn(page.request));

const oldestDate = async (page: Page) =>
  (await (await page.request.get("/api/v1/data-status")).json()).quotes[0]
    ?.oldestDate;

test("Home shows a quiet line while a held price is stale, which links to Data and jobs and goes once it is fresh", async ({
  page,
}) => {
  await enableMarket(page);
  const equity = await (
    await page.request.post("/api/v1/instruments", {
      data: {
        symbol: "VWCE",
        exchange: "XETR",
        currency: "EUR",
        name: "Vanguard FTSE All-World",
      },
    })
  ).json();
  const brokerage = await (
    await page.request.post("/api/v1/brokerages", { data: { name: "Broker" } })
  ).json();
  const account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: "Main", brokerageId: brokerage.id, currency: "EUR" },
    })
  ).json();
  const buy = await page.request.post("/api/v1/transactions", {
    data: {
      type: "buy",
      accountId: account.id,
      date: "2026-11-10",
      instrumentId: equity.id,
      quantity: "2",
      price: "110",
      settlement: "external",
    },
  });
  expect(buy.status()).toBe(201);

  // The fake's prices end on 2026-11-13, a week before.
  await expect.poll(() => oldestDate(page)).toBe("2026-11-13");
  await page.goto("/");
  const line = page.getByRole("link", {
    name: "Some prices or exchange rates are more than five days old.",
  });
  await expect(line).toBeVisible();
  await line.click();
  await expect(page).toHaveURL(/\/settings\/jobs$/);
  await expect(page.getByRole("region", { name: "Data" })).toContainText(
    "Equities you hold: prices up to 13 Nov 2026",
  );

  // A fresh price, up to today: the fake's series is weekdays, so up to the last weekday.
  const fresh = lastWeekday(todayIn("Europe/Budapest"));
  writeFileSync(join(marketDir(), "history-first"), `until ${fresh}\n`);
  await page.getByRole("button", { name: "Run now prices" }).click();
  await expect.poll(() => oldestDate(page)).toBe(fresh);
  await page.reload();
  await expect(page.getByRole("region", { name: "Data" })).toContainText(
    `Equities you hold: prices up to ${formatDate(fresh, "en-GB")}`,
  );
  // Once every request answered, half a second ago, the line would show if it were to.
  await page.goto("/", { waitUntil: "networkidle" });
  await expect(line).toBeHidden();
});
