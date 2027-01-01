import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test } from "vitest";

/**
 * A screen's trail names the screens above it, never itself: each helper's last crumb is the screen in its
 * row, so that screen must not call it.
 */

const rows = [
  ["underWealth", "screens/Wealth.tsx", "Wealth"],
  ["underHoldings", "screens/Holdings.tsx", "HoldingsScreen"],
  ["underBrokerage", "screens/Brokerage.tsx", "BrokerageScreen"],
  ["underAccount", "screens/Account.tsx", "AccountScreen"],
  ["underPortfolio", "screens/Portfolio.tsx", "PortfolioScreen"],
  ["underSettings", "screens/Settings.tsx", "Settings"],
  ["underBackups", "screens/Backups.tsx", "BackupsScreen"],
  ["underAutomaticBackups", "screens/backups/Automatic.tsx", "AutomaticScreen"],
  ["underPlugins", "screens/Plugins.tsx", "PluginsScreen"],
] as const;

function bodyOf(file: string, fn: string): string {
  const source = readFileSync(join(import.meta.dirname, file), "utf8");
  const lines = source.split("\n");
  const start = lines.findIndex((line) =>
    line.startsWith(`export function ${fn}(`),
  );
  if (start === -1) {
    throw new Error(`export function ${fn}( not found in ${file}`);
  }
  let end = lines.length;
  for (let i = start + 1; i < lines.length; i += 1) {
    if (/^(function |export function |const |export const )/.test(lines[i])) {
      end = i;
      break;
    }
  }
  return lines.slice(start, end).join("\n");
}

test.each(rows.map(([helper, file, fn]) => [helper, fn, file] as const))(
  "%s is not called by %s's own screen %s",
  (helper, fn, file) => {
    const body = bodyOf(file, fn);
    expect(
      body.includes(`${helper}(`),
      `${helper} is called by ${fn} in ${file}`,
    ).toBe(false);
  },
);

test("every under* helper but underScope has a row", async () => {
  const names = Object.keys(await import("./trails"))
    .filter((name) => name.startsWith("under") && name !== "underScope")
    .sort();
  const helpers = rows.map(([helper]) => helper).sort();
  expect(names).toEqual(helpers);
});
