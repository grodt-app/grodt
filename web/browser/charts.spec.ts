import { expect, test } from "@playwright/test";
import type { Account, Brokerage } from "../src/api.gen";
import { todayIn } from "../src/money";
import { logIn } from "./session";

// Charts: Wealth's sparkline and an account's chart, from their screen endpoints; a range switch that keeps
// the old chart until the new one arrives, and a scrub tooltip.

test("a chart switches range keeping the old one and scrubs to a date's amount", async ({
  page,
}) => {
  await logIn(page.request);
  const post = async <T>(path: string, data: unknown): Promise<T> => {
    const res = await page.request.post(path, { data });
    expect(res.status()).toBe(201);
    return res.json();
  };
  const b = await post<Brokerage>("/api/v1/brokerages", { name: "Charted" });
  const a = await post<Account>("/api/v1/accounts", {
    name: "Charted main",
    brokerageId: b.id,
    currency: "EUR",
  });
  const today = todayIn("Europe/Budapest");
  const daysAgo = (n: number) => {
    const d = new Date(`${today}T12:00:00Z`);
    d.setUTCDate(d.getUTCDate() - n);
    return d.toISOString().slice(0, 10);
  };
  await post("/api/v1/transactions", {
    type: "deposit",
    accountId: a.id,
    date: daysAgo(20),
    amount: { amount: "1000", currency: "EUR" },
  });
  await post("/api/v1/transactions", {
    type: "withdrawal",
    accountId: a.id,
    date: daysAgo(3),
    amount: { amount: "100", currency: "EUR" },
  });

  await page.goto(`/accounts/${a.id}`);
  const hero = page.getByRole("region", { name: "Value" });
  const chart = hero.getByRole("slider", { name: "Charted main over time" });
  await expect(chart).toBeVisible();
  await expect(hero.getByRole("radio", { name: "All" })).toBeChecked();
  // Ending at or above its start (nothing, the day before the deposit) it went up.
  await expect(chart).toHaveAttribute("data-direction", "up");

  // The old chart stays, dimmed, until the week's arrives.
  let release = () => {};
  const held = new Promise<void>((r) => {
    release = r;
  });
  const week = (url: URL) =>
    url.pathname.startsWith("/api/v1/screens/account/") &&
    url.searchParams.get("range") === "1W";
  await page.route(week, async (route) => {
    await held;
    await route.continue();
  });
  await hero.getByRole("radio", { name: "1W" }).check();
  const panel = chart.locator("..");
  await expect(panel).toHaveAttribute("aria-busy", "true");
  await expect(chart).toBeVisible();
  release();
  await expect(panel).not.toHaveAttribute("aria-busy");
  await expect(hero.getByRole("radio", { name: "1W" })).toBeChecked();
  // A week: 1000 at the start, 900 now.
  await expect(chart).toHaveAttribute("data-direction", "down");

  // Scrubbing: the pointer at the start shows its date and full amount.
  const box = await chart.boundingBox();
  if (!box) throw new Error("the chart has no box");
  await page.mouse.move(box.x + 1, box.y + box.height / 2);
  await expect(hero.getByText("€1,000.00", { exact: true })).toBeVisible();
  // The keyboard moves along it too: End is today.
  await chart.focus();
  await page.keyboard.press("End");
  await expect(chart).toHaveAttribute("aria-valuetext", /: €900\.00$/);
  await page.keyboard.press("Home");
  await expect(chart).toHaveAttribute("aria-valuetext", /: €1,000\.00$/);

  // Wealth's sparkline, in the total hero.
  await page.goto("/wealth");
  const worth = page.getByRole("region", { name: "Total" });
  await expect(
    worth.getByRole("slider", { name: "Total over time" }),
  ).toBeVisible();
  await expect(worth.getByRole("radio", { name: "All" })).toBeChecked();
});
