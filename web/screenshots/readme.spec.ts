import { mkdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test } from "@playwright/test";

const answers: Record<string, unknown> = {
  "GET /api/v1/me": JSON.parse(
    readFileSync(join(import.meta.dirname, "data", "me.json"), "utf8"),
  ),
  "GET /api/v1/accounts": JSON.parse(
    readFileSync(join(import.meta.dirname, "data", "accounts.json"), "utf8"),
  ),
  "GET /api/v1/ui": JSON.parse(
    readFileSync(join(import.meta.dirname, "data", "ui.json"), "utf8"),
  ),
  "GET /api/v1/screens/home": JSON.parse(
    readFileSync(join(import.meta.dirname, "data", "home.json"), "utf8"),
  ),
  "GET /api/v1/screens/wealth": JSON.parse(
    readFileSync(join(import.meta.dirname, "data", "wealth.json"), "utf8"),
  ),
  "GET /api/v1/screens/holdings": JSON.parse(
    readFileSync(join(import.meta.dirname, "data", "holdings.json"), "utf8"),
  ),
};

const out = join(import.meta.dirname, "..", "..", "docs", "screenshots");
mkdirSync(out, { recursive: true });

const screens = [
  { name: "home", path: "/" },
  { name: "wealth", path: "/wealth" },
  { name: "holdings", path: "/holdings" },
] as const;

const schemes = ["light", "dark"] as const;

for (const { name, path } of screens) {
  for (const scheme of schemes) {
    test(`${name} ${scheme}`, async ({ page }) => {
      await page.clock.setFixedTime(new Date("2026-12-16T10:00:00Z"));

      const unanswered: string[] = [];
      await page.route("**/api/**", (route) => {
        const request = route.request();
        const key = `${request.method()} ${new URL(request.url()).pathname}`;
        const answer = answers[key];
        if (answer !== undefined) {
          return route.fulfill({ json: answer });
        }
        unanswered.push(key);
        return route.fulfill({ status: 404, json: {} });
      });

      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(path);
      await page.waitForLoadState("networkidle");
      await expect(page.getByRole("main")).toBeVisible();
      await page.evaluate(() => document.fonts.ready);

      if (name === "home") {
        const height = await page.evaluate(
          () => document.documentElement.scrollHeight,
        );
        await page.setViewportSize({ width: 1280, height });
        await page.waitForLoadState("networkidle");
      }

      await page.screenshot({
        path: join(out, `${name}-${scheme}.png`),
        animations: "disabled",
        caret: "hide",
      });

      expect(
        unanswered,
        "API calls without a sample answer: add one to web/screenshots/data",
      ).toEqual([]);
    });
  }
}
