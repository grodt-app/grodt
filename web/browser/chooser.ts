import type { Locator } from "@playwright/test";

/** The group of the chooser that holds the core type name, or the plugins' entries for any other. */
const groupOf = (name: string) =>
  ["Deposit", "Withdrawal", "Income", "Fee", "Transfer"].includes(name)
    ? "Cash"
    : ["Buy", "Sell", "Transfer of units"].includes(name)
      ? "Investments"
      : "From plugins";

/** Chooses a type (or a plugin's entry) from the Add transaction sheet's chooser, opening its group first. */
export async function chooseType(sheet: Locator, name: string) {
  await sheet.getByRole("button", { name: groupOf(name), exact: true }).click();
  await sheet.getByRole("button", { name, exact: true }).click();
}

/** Chooses the instrument named name on the sheet's pick page. */
export async function pickInstrument(sheet: Locator, name: string) {
  await sheet.getByRole("button", { name: `Choose ${name}` }).click();
}
