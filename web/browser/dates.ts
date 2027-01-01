import type { Locator } from "@playwright/test";

/** The last weekday at or before day (YYYY-MM-DD), as YYYY-MM-DD: the newest day a market publishes. */
export function lastWeekday(day: string): string {
  const date = new Date(`${day}T00:00:00Z`);
  while (date.getUTCDay() === 0 || date.getUTCDay() === 6) {
    date.setUTCDate(date.getUTCDate() - 1);
  }
  return date.toISOString().slice(0, 10);
}

/** Opens the date field label's calendar, moves from the month shown (a day of that month) to day, and picks day. */
export async function pickDay(
  scope: Locator,
  label: string,
  day: string,
  shown: string,
): Promise<void> {
  await scope.getByRole("button", { name: new RegExp(`^${label} `) }).click();
  const months = (d: string) =>
    Number(d.slice(0, 4)) * 12 + Number(d.slice(5, 7));
  const from = months(shown);
  const to = months(day);
  for (let m = from; m < to; m++) {
    await scope.getByRole("button", { name: "Next month" }).click();
  }
  for (let m = from; m > to; m--) {
    await scope.getByRole("button", { name: "Previous month" }).click();
  }
  await scope
    .locator("button[aria-pressed]", {
      hasText: new RegExp(`^${Number(day.slice(8))}$`),
    })
    .click();
}
