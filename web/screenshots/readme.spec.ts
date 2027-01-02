import { mkdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test } from "@playwright/test";

const files = {
  "GET /api/v1/me": "me",
  "GET /api/v1/accounts": "accounts",
  "GET /api/v1/ui": "ui",
  "GET /api/v1/screens/home": "home",
  "GET /api/v1/screens/wealth": "wealth",
  "GET /api/v1/screens/holdings": "holdings",
};

const answers: Record<string, unknown> = Object.fromEntries(
  Object.entries(files).map(([route, file]) => [
    route,
    JSON.parse(
      readFileSync(join(import.meta.dirname, "data", `${file}.json`), "utf8"),
    ),
  ]),
);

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
