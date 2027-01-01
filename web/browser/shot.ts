import { join } from "node:path";
import type { Page } from "@playwright/test";

/**
 * Saves the page as name-scheme.png, or name.png without a scheme, when SCREENSHOTS_DIR is set, as for a review.
 * fullPage false saves only the viewport.
 */
export const saveShot = async (
  page: Page,
  name: string,
  scheme?: "light" | "dark",
  fullPage = true,
) => {
  if (!process.env.SCREENSHOTS_DIR) return;
  await page.screenshot({
    path: join(
      process.env.SCREENSHOTS_DIR,
      scheme ? `${name}-${scheme}.png` : `${name}.png`,
    ),
    fullPage,
    animations: "disabled",
  });
};

// Where a test saves its screenshots, light and dark, when SCREENSHOTS_DIR is set, as for a review.
export const shot = async (page: Page, name: string, fullPage = true) => {
  if (!process.env.SCREENSHOTS_DIR) return;
  for (const scheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme: scheme });
    await saveShot(page, name, scheme, fullPage);
  }
  await page.emulateMedia({ colorScheme: null });
};
