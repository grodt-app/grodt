import { join } from "node:path";
import { expect, test } from "@playwright/test";

const outDir = process.env.OUT_DIR;
if (!outDir) {
  throw new Error("OUT_DIR is not set: run make screenshots");
}

const screens = [
  { name: "home", path: "/" },
  { name: "wealth", path: "/wealth" },
  { name: "holdings", path: "/holdings" },
];
const schemes = ["light", "dark"] as const;

for (const { name, path } of screens) {
  for (const scheme of schemes) {
    test(`${name} ${scheme}`, async ({ page }) => {
      const res = await page.request.post("/api/v1/session", {
        data: { username: "demo", password: "demo-grodt" },
      });
      expect(res.status()).toBe(201);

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
        path: join(outDir, `${name}-${scheme}.png`),
        animations: "disabled",
        caret: "hide",
      });
    });
  }
}
