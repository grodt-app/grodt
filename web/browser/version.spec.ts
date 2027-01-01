import { expect, test } from "@playwright/test";
import type { Meta } from "../src/api.gen";
import { logIn } from "./session";

test("Settings' Version row shows the version, and its page shows how to update without the updater", async ({
  page,
  request,
}) => {
  await logIn(page.request);
  const meta: Meta = await (await request.get("/api/v1/meta")).json();
  await page.goto("/settings");
  const row = page
    .getByRole("region", { name: "About" })
    .getByRole("link", { name: /Version/ });
  await expect(row).toBeVisible();
  await expect(row).toContainText(meta.serverVersion);

  await row.click();
  await expect(page).toHaveURL(/\/settings\/version$/);
  await expect(page.getByRole("heading", { name: "Version" })).toBeVisible();
  await expect(
    page.getByText(
      "The updater is off, so Grodt cannot update itself. To update, run this line on the server:",
    ),
  ).toBeVisible();
  await expect(page.getByLabel("Update command")).toContainText(
    "docker run --rm -q --pull always ghcr.io/grodt-app/grodt install | sh",
  );
});
