import { execFileSync } from "node:child_process";
import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test } from "@playwright/test";
import { formatDate, todayIn } from "../src/money";
import { lastWeekday } from "./dates";
import { logIn } from "./session";

// The test jobs' folder (GRODT_TEST_JOBS, set by browser_test.go): a job's file says what its next calls do.
const script = (job: string, line: string) =>
  writeFileSync(join(process.env.GRODT_TEST_JOBS ?? "", job), `${line}\n`);

test.beforeEach(({ page }) => logIn(page.request));

test("a user sees every job with its schedule, state and last result, and Run now shows what a run answered", async ({
  page,
}) => {
  await page.goto("/settings");
  await page.getByRole("link", { name: /Data and jobs/ }).click();
  await expect(
    page.getByRole("heading", { name: "Data and jobs" }),
  ).toBeVisible();
  const row = (id: string) =>
    page
      .getByRole("region", { name: "Jobs" })
      .getByRole("listitem")
      .filter({ has: page.getByText(id, { exact: true }) });

  // Housekeeping ran at start, for its latest daily slot.
  await expect(row("housekeeping")).toContainText(
    "Schedule 15 3 * * * (UTC). Next run",
  );
  await expect(row("housekeeping")).toContainText("Succeeded");
  await expect(row("housekeeping")).toContainText(
    "Expired sessions removed: 0.",
  );
  await expect(row("test")).toContainText("Only when started");
  await expect(row("test")).toContainText("Never run");

  script("test", "done fetched 3 prices");
  await page.getByRole("button", { name: "Run now test", exact: true }).click();
  await expect(row("test")).toContainText("Succeeded. fetched 3 prices");

  script("test", "error the provider is down");
  await page.getByRole("button", { name: "Run now test", exact: true }).click();
  await expect(row("test")).toContainText("Retrying");
  await expect(row("test")).toContainText("Failed, trying again");
  await expect(row("test")).toContainText("the provider is down");

  script("test-owner", "notready no rate published yet");
  await page.getByRole("button", { name: "Run now test-owner" }).click();
  await expect(row("test-owner")).toContainText("Waiting");
  await expect(row("test-owner")).toContainText("Waiting until");
  await expect(row("test-owner")).toContainText("no rate published yet");
});

test("another user sees every job, with only their own runs of an owner job", async ({
  browser,
}) => {
  execFileSync(process.env.GRODT_BIN ?? "", ["create-user", "Eve"], {
    input: "eve-password-for-tests\n",
  });
  const eve = await (await browser.newContext()).newPage();
  const login = await eve.request.post("/api/v1/session", {
    data: { username: "Eve", password: "eve-password-for-tests" },
  });
  expect(login.status()).toBe(201);
  await eve.request.patch("/api/v1/me", {
    data: { homeCurrency: "EUR", timeZone: "Europe/Budapest" },
  });
  await eve.goto("/settings/jobs");
  const rows = eve.getByRole("region", { name: "Jobs" }).getByRole("listitem");
  const owner = rows.filter({ hasText: "test-owner" });
  await expect(owner).toHaveCount(1);
  await expect(owner).toContainText("test-owner");
  await expect(owner).toContainText("Never run");
  await expect(
    owner.getByRole("button", { name: "Run now test-owner" }),
  ).toBeVisible();
  await expect(rows.filter({ hasText: "housekeeping" })).toHaveCount(1);
});

test("the Data section shows the latest exchange rate date", async ({
  page,
}) => {
  await page.goto("/settings/jobs");
  const data = page.getByRole("region", { name: "Data" });
  await expect(data).toContainText("No exchange rates stored yet");

  // A dollar account queues the fx job, which fetches from the test's fake (browser_test.go), published up to today:
  // the newest rate is the last weekday's.
  const rateDay = lastWeekday(todayIn("UTC"));
  const brokerage = await (
    await page.request.post("/api/v1/brokerages", { data: { name: "Broker" } })
  ).json();
  const account = await page.request.post("/api/v1/accounts", {
    data: { name: "Dollars", brokerageId: brokerage.id, currency: "USD" },
  });
  expect(account.status()).toBe(201);
  await expect
    .poll(
      async () =>
        (await (await page.request.get("/api/v1/data-status")).json()).fxDate,
    )
    .toBe(rateDay);
  await page.reload();
  // Tester's format is en-GB: the request that created them asked for no language.
  await expect(data).toContainText(
    `Exchange rates up to ${formatDate(rateDay, "en-GB")}`,
  );

  // The server writes the date in the user's number and date format.
  const patch = await page.request.patch("/api/v1/me", {
    data: { locale: "hu-HU" },
  });
  expect(patch.status()).toBe(200);
  await page.reload();
  await expect(data).toContainText(
    `Exchange rates up to ${formatDate(rateDay, "hu-HU")}`,
  );
});
