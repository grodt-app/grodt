import { expect, type Page, test } from "@playwright/test";
import type { Meta } from "../src/api.gen";
import { logIn } from "./session";

test.beforeEach(({ page }) => logIn(page.request));

function nav(page: Page) {
  return page.getByRole("navigation", { name: "Main" });
}

test("a phone has a bottom bar with Home marked as the current page", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Home" })).toBeAttached();
  const box = await nav(page).boundingBox();
  expect(box?.y).toBeGreaterThan(700);
  expect(box?.x).toBeGreaterThanOrEqual(8);
  expect((box?.x ?? 0) + (box?.width ?? 0)).toBeLessThanOrEqual(382);
  await expect(nav(page).getByRole("link", { name: "Home" })).toHaveAttribute(
    "aria-current",
    "page",
  );
  await expect(
    nav(page).getByRole("link", { name: "Settings" }),
  ).not.toHaveAttribute("aria-current");
  await expect(
    nav(page).getByRole("link", { name: "Settings" }).getByText("Settings"),
  ).toBeVisible();
  await expect(
    nav(page).getByRole("button", { name: /menu/ }),
  ).not.toBeVisible();
});

test("a wide screen has a left sidebar that collapses to icons", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto("/");
  const wide = await nav(page).boundingBox();
  expect(wide).toMatchObject({ x: 0, y: 0, height: 800 });
  await nav(page).getByRole("button", { name: "Collapse the menu" }).click();
  const narrow = await nav(page).boundingBox();
  expect(narrow?.width).toBeLessThan((wide?.width ?? 0) / 2);
  await expect(nav(page).getByRole("link", { name: "Settings" })).toBeVisible();
  await page.reload();
  await expect(
    nav(page).getByRole("button", { name: "Expand the menu" }),
  ).toBeVisible();
});

test("Wealth shows its sections empty, each with an Add action", async ({
  page,
}) => {
  await page.goto("/wealth");
  for (const name of ["Portfolios", "Brokerages"]) {
    const section = page.getByRole("region", { name });
    await expect(section.getByRole("button", { name: "Add" })).toBeVisible();
  }
});

test("Settings shows the server version, survives a reload, and back returns Home", async ({
  page,
  request,
}) => {
  const meta: Meta = await (await request.get("/api/v1/meta")).json();
  expect(meta.serverVersion).not.toBe("");
  await page.goto("/");
  await nav(page).getByRole("link", { name: "Settings" }).click();
  await expect(page).toHaveURL(/\/settings$/);
  const server = page.getByRole("region", { name: "About" });
  await expect(server.getByText(meta.serverVersion)).toBeVisible();
  await page.reload();
  await expect(page.getByRole("heading", { name: "Settings" })).toBeVisible();
  await expect(server.getByText(meta.serverVersion)).toBeVisible();
  await page.goBack();
  await expect(page.getByRole("heading", { name: "Home" })).toBeAttached();
});

test("Settings shows a friendly line with Retry when the server cannot be reached", async ({
  page,
}) => {
  test.setTimeout(30_000); // TanStack Query retries three times before it gives up
  await page.route("**/api/v1/meta", (route) =>
    route.fulfill({ status: 500, body: "boom" }),
  );
  await page.goto("/settings");
  const server = page.getByRole("region", { name: "About" });
  await expect(
    server.getByText("This could not be loaded just now."),
  ).toBeVisible({
    timeout: 20_000,
  });
  await expect(server).not.toContainText("boom");
  await page.unroute("**/api/v1/meta");
  await server.getByRole("button", { name: "Retry" }).click();
  await expect(server.getByText("Version")).toBeVisible();
});

test("an unknown address shows an error page with a way back to Home", async ({
  page,
}) => {
  await page.goto("/no/such/page");
  await expect(
    page.getByRole("heading", { name: "Page not found" }),
  ).toBeVisible();
  await page.getByRole("link", { name: "Back to Home" }).click();
  await expect(page).toHaveURL(/\/$/);
  await expect(page.getByRole("heading", { name: "Home" })).toBeAttached();
});

test("no screen loads anything the Content-Security-Policy blocks", async ({
  page,
}) => {
  await page.addInitScript(() => {
    const violations: string[] = [];
    (window as unknown as { cspViolations: string[] }).cspViolations =
      violations;
    document.addEventListener("securitypolicyviolation", (e) => {
      violations.push(`${e.violatedDirective} ${e.blockedURI}`);
    });
  });
  const violations = () =>
    page.evaluate(
      () => (window as unknown as { cspViolations: string[] }).cspViolations,
    );
  for (const address of [
    "/",
    "/wealth",
    "/holdings",
    "/transactions",
    "/settings",
    "/settings/plugins",
    "/settings/backups",
    "/settings/backups/automatic",
    "/settings/market-data",
    "/settings/jobs",
    "/settings/version",
    "/settings/region",
    "/settings/account",
  ]) {
    await page.goto(address);
    await expect(nav(page)).toBeVisible();
    await page.waitForLoadState("networkidle");
    expect(await violations(), address).toEqual([]);
  }
  await page.evaluate(() => {
    const style = document.createElement("style");
    style.textContent = "body { color: red; }";
    document.head.append(style);
  });
  await expect.poll(violations).toEqual([expect.stringMatching(/^style-src/)]);
});
