import { cpSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { expect, type Page, test } from "@playwright/test";
import { logIn, tester } from "./session";
import { shot } from "./shot";

// Settings → Backups: a user's screen of the last and next backup, the backups by kind, the passphrase,
// automatic backups and the locations, and restoring. The server backed up once at its start, as a fresh install does.

/** The passphrase a test generates, so that a later test can check that Show reveals the same one. */
let passphrase = "";

const up = (page: Page) =>
  page.getByRole("navigation", { name: "Breadcrumb" }).getByRole("link").last();

type Screen = {
  backups: { name: string; kind: string; locations: string[] }[];
  locations: { id: string; name: string }[];
};

/** The Backups screen's answer, as the page gets it. */
async function backups(page: Page): Promise<Screen> {
  const res = await page.request.get("/api/v1/screens/backups");
  expect(res.status()).toBe(200);
  return (await res.json()) as Screen;
}

const names = (screen: Screen) => new Set(screen.backups.map((b) => b.name));

/** How many backups the local folder holds, as the Backups screen lists them. */
const localBackups = async (page: Page) =>
  (await backups(page)).backups.filter((b) => b.locations.includes("local"))
    .length;

test.beforeEach(({ page }) => logIn(page.request));

/**
 * Installs the test plugin as vault (acceptance/testdata/vault), whose backup destination "Probe folder" stores in the
 * folder of its setting backupDir, enables it as a user on page and sets that folder (PROBE_BACKUP_DIR,
 * browser_test.go). It returns the plugin's folder.
 */
async function enableVault(page: Page) {
  const dir = join(process.env.PLUGINS_DIR ?? "", "vault");
  cpSync(join("..", "acceptance", "testdata", "vault"), dir, {
    recursive: true,
  });
  const arch = process.arch === "x64" ? "amd64" : process.arch;
  cpSync(
    process.env.PROBE_BIN ?? "",
    join(dir, "bin", `${process.platform}-${arch}`),
  );
  // The server picks up a new plugin folder within about two seconds.
  await expect
    .poll(
      async () =>
        (
          await page.request.post("/api/v1/plugins/vault/enable", {
            data: { acknowledged: true },
          })
        ).status(),
      { timeout: 10_000 },
    )
    .toBe(200);
  const set = await page.request.put("/api/v1/plugins/vault/settings", {
    data: { settings: { backupDir: process.env.PROBE_BACKUP_DIR } },
  });
  expect(set.status()).toBe(200);
  return dir;
}

test("a user changes the schedule, backs up now, tests the local folder and keeps its keep count", async ({
  page,
}) => {
  await page.goto("/settings");
  await page.getByRole("link", { name: /Backups/ }).click();
  await expect(
    page.getByRole("heading", { level: 1, name: "Backups", exact: true }),
  ).toBeVisible();

  // Tester's time zone is Europe/Budapest (session.ts), the first user's, which the settings take until saved.
  const automatic = page.getByRole("region", {
    name: "Automatic backups",
    exact: true,
  });
  await expect(automatic).toContainText("Daily at 03:30");
  await automatic.getByText("Daily at 03:30", { exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Automatic backups", exact: true }),
  ).toBeVisible();

  const schedule = page.getByRole("region", { name: "Schedule", exact: true });
  await expect(
    schedule.getByRole("switch", {
      name: "Back up automatically",
      exact: true,
    }),
  ).toBeChecked();
  await schedule.getByLabel("Repeat").selectOption("weekly");
  await schedule.getByLabel("Day").selectOption({ label: "Wednesday" });
  await schedule.getByLabel("Time", { exact: true }).fill("02:15");
  await schedule.getByRole("button", { name: "Save", exact: true }).click();
  await expect(schedule.getByRole("status")).toHaveText("Saved.");

  // The main page says when the next one is, and the row says the schedule.
  await up(page).click();
  await expect(
    page.getByRole("status", { name: "Status", exact: true }),
  ).toContainText("02:15");
  await expect(automatic).toContainText("Weekly on Wednesday at 02:15");

  // Back up now, where automatic backups go: a manual backup, stored in the local folder.
  const before = names(await backups(page));
  await page.getByRole("button", { name: "Back up now", exact: true }).click();
  const now = page.getByRole("dialog", { name: "Back up now", exact: true });
  await page
    .getByRole("button", { name: /Where automatic backups go/ })
    .click();
  await expect(now).not.toBeVisible();
  await expect(
    page.getByRole("region", { name: "My backups", exact: true }),
  ).toContainText("1 manual backup", { timeout: 30_000 });
  await expect
    .poll(async () =>
      (await backups(page)).backups.some(
        (b) =>
          !before.has(b.name) &&
          b.kind === "manual" &&
          b.locations.includes("local"),
      ),
    )
    .toBe(true);

  // The local folder's page: Test passes, and its keep count is saved.
  await automatic
    .getByText("Weekly on Wednesday at 02:15", { exact: true })
    .click();
  await page
    .getByRole("region", { name: "Storing backups", exact: true })
    .getByRole("link", { name: /Local folder/ })
    .click();
  await expect(
    page.getByRole("heading", { name: "Local folder", exact: true }),
  ).toBeVisible();

  const status = page.getByRole("region", { name: "Status", exact: true });
  await status.getByRole("button", { name: "Test", exact: true }).click();
  await expect(status.getByRole("status")).toHaveText(
    "Test passed: it stored, listed, gave back and deleted a file.",
  );

  const settings = page.getByRole("region", { name: "Settings", exact: true });
  await expect(settings.getByText("Folder", { exact: true })).toBeVisible();
  await expect(settings.getByText(/^\/\S+/)).toBeVisible();
  await settings.getByLabel("Keep the newest").selectOption("3");
  await settings.getByRole("button", { name: "Save", exact: true }).click();
  await expect(settings.getByRole("status")).toHaveText("Saved.");
  await shot(page, "backups-location");
  await page.reload();
  await expect(
    page
      .getByRole("region", { name: "Settings", exact: true })
      .getByLabel("Keep the newest"),
  ).toHaveValue("3");
});

test("a user downloads a backup of the local folder", async ({ page }) => {
  await page.goto("/settings/backups/all");
  await expect(
    page.getByRole("heading", { name: "My backups", level: 1, exact: true }),
  ).toBeVisible();
  const list = page.getByRole("region", { name: /\d+ backups$/ });
  await list.getByRole("listitem").first().getByRole("button").click();
  const sheet = page.getByRole("dialog");
  const file = (
    await sheet.getByText(/^grodt-backup-.*\.db\.gz$/).textContent()
  )?.trim();
  expect(file).toMatch(/^grodt-backup-\d{8}T\d{6}Z(-manual)?\.db\.gz$/);

  await sheet.getByRole("button", { name: "Download", exact: true }).click();
  await sheet.getByLabel("Your password").fill("not-the-password");
  await sheet.getByRole("button", { name: /^Download / }).click();
  await expect(
    sheet.getByText("This is not your password.", { exact: true }),
  ).toBeVisible();

  await sheet.getByLabel("Your password").fill(tester.password);
  const downloadPromise = page.waitForEvent("download");
  await sheet.getByRole("button", { name: /^Download / }).click();
  const download = await downloadPromise;
  expect(download.suggestedFilename()).toBe(file);
});

test("a user generates a passphrase, saves the emergency kit and confirms it before a plugin's location takes backups", async ({
  page,
}) => {
  const vault = await enableVault(page);
  await page.goto("/settings/backups");
  // The probe's location is off this server: without a passphrase it cannot take backups, but its Test works.
  await page
    .getByRole("region", { name: "Automatic backups", exact: true })
    .getByRole("link")
    .click();
  await page
    .getByRole("region", { name: "Not in use", exact: true })
    .getByRole("link", { name: /Probe folder/ })
    .click();
  const store = page.getByRole("switch", {
    name: "Store backups here",
    exact: true,
  });
  await expect(store).toBeDisabled();
  await expect(
    page.getByRole("region", { name: "Settings", exact: true }),
  ).toContainText("Needs a passphrase first");
  writeFileSync(join(vault, "destination-folder"), "get");
  await page
    .getByRole("region", { name: "Status", exact: true })
    .getByRole("button", { name: "Test", exact: true })
    .click();
  await expect(
    page
      .getByRole("region", { name: "Status", exact: true })
      .getByRole("alert"),
  ).toHaveText("Test failed at get: the probe's get is switched to fail");
  writeFileSync(join(vault, "destination-folder"), "");
  await up(page).click();
  await up(page).click();

  const encryption = page.getByRole("region", {
    name: "Encryption",
    exact: true,
  });
  await expect(encryption).toContainText(
    "Locations other than this server need a passphrase, so that a backup never leaves it in the clear.",
  );
  await expect(encryption).toContainText("No passphrase");
  await shot(page, "backups-encryption-off");

  await encryption
    .getByRole("button", { name: "Generate", exact: true })
    .click();
  const generate = page.getByRole("dialog", {
    name: "Generate passphrase",
    exact: true,
  });
  await expect(generate).toBeVisible();
  await generate.getByLabel("Your password").fill("not-the-password");
  await generate
    .getByRole("button", { name: "Generate passphrase", exact: true })
    .click();
  await expect(generate).toContainText("This is not your password.");
  await generate.getByLabel("Your password").fill(tester.password);
  await generate
    .getByRole("button", { name: "Generate passphrase", exact: true })
    .click();

  const kit = page.getByRole("dialog", { name: "Emergency kit", exact: true });
  await expect(kit).toBeVisible();
  const confirmButton = kit.getByRole("button", {
    name: "I saved it, back up now",
    exact: true,
  });
  await expect(confirmButton).toBeDisabled();
  await expect(kit).toContainText("Copy or download the kit first.");

  const downloadPromise = page.waitForEvent("download");
  await kit
    .getByRole("button", { name: "Download emergency kit", exact: true })
    .click();
  const download = await downloadPromise;
  expect(download.suggestedFilename()).toBe("grodt-backup-emergency-kit.txt");
  const text = readFileSync(await download.path(), "utf8");
  expect(text).toMatch(/^Passphrase: [a-z]+(-[a-z]+){9}$/m);
  expect(text).toMatch(/^Generated: \d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ$/m);
  expect(text).toContain(
    "docker compose run --rm grodt restore --replace /backups/<file>",
  );
  expect(text).toContain("age -d -o backup.tar.gz <file>");
  passphrase = text.match(/^Passphrase: (.+)$/m)?.[1] ?? "";
  await expect(kit.locator("pre")).toHaveText(passphrase);
  await shot(page, "backups-kit");

  await expect(confirmButton).toBeEnabled();
  await confirmButton.click();
  await expect(kit).not.toBeVisible();
  await expect(
    page.getByText(
      /^(Backups are encrypted with the new passphrase from now on\.|A backup was already running, with the previous passphrase\. The next one uses the new passphrase\.)$/,
    ),
  ).toBeVisible();
  await expect(encryption).toContainText(
    "Backups are sealed with a passphrase. Without it none of them can be restored, and once this server is gone nobody can recover it: keep the emergency kit somewhere else.",
  );
  await shot(page, "backups-encryption");
  // Its run must finish before a manual one starts.
  await expect(
    page.getByRole("button", { name: "Back up now", exact: true }),
  ).toBeEnabled({ timeout: 30_000 });

  // The probe's location, off this server, can be turned on now.
  await page
    .getByRole("region", { name: "Automatic backups", exact: true })
    .getByRole("link")
    .click();
  await page
    .getByRole("region", { name: "Not in use", exact: true })
    .getByRole("link", { name: /Probe folder/ })
    .click();
  await expect(
    page.getByRole("heading", { name: "Probe folder", exact: true }),
  ).toBeVisible();
  await expect(store).toBeEnabled();
  await store.check();
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(
    page
      .getByRole("region", { name: "Settings", exact: true })
      .getByRole("status"),
  ).toHaveText("Saved.");
  await up(page).click();
  await up(page).click();

  // Back up now, choosing only the probe's location: its file goes there, and none to the local folder.
  const before = names(await backups(page));
  await page.getByRole("button", { name: "Back up now", exact: true }).click();
  const now = page.getByRole("dialog", { name: "Back up now", exact: true });
  await now.getByRole("button", { name: /Choose locations/ }).click();
  const choose = page.getByRole("dialog", {
    name: "Choose locations",
    exact: true,
  });
  await choose.getByRole("switch", { name: /Probe folder/ }).check();
  await choose.getByRole("button", { name: "Back up", exact: true }).click();
  await expect(choose).not.toBeVisible();
  const probe = (await backups(page)).locations.find(
    (l) => l.name === "Probe folder",
  );
  await expect
    .poll(async () =>
      (await backups(page)).backups.some(
        (b) =>
          !before.has(b.name) &&
          b.locations.length === 1 &&
          b.locations[0] === probe?.id,
      ),
    )
    .toBe(true);
  await expect
    .poll(() =>
      readdirSync(process.env.PROBE_BACKUP_DIR ?? "").some((name) =>
        /^grodt-backup-\d{8}T\d{6}Z(-manual)?\.db\.gz\.age$/.test(name),
      ),
    )
    .toBe(true);
  await shot(page, "backups-locations");
});

test("regenerating warns first, and cancelling at any step changes nothing", async ({
  page,
}) => {
  await page.goto("/settings/backups");
  const encryption = page.getByRole("region", {
    name: "Encryption",
    exact: true,
  });
  const regenerateButton = encryption.getByRole("button", {
    name: "Regenerate",
    exact: true,
  });
  await expect(regenerateButton).toBeVisible();

  await regenerateButton.click();
  const regenerate = page.getByRole("dialog", {
    name: "Regenerate passphrase",
    exact: true,
  });
  await expect(regenerate).toBeVisible();
  await expect(regenerate).toContainText(
    "The new passphrase applies to new backups only. Backups made before stay encrypted with the current passphrase, and only it opens them: keep its emergency kit as long as you keep those backups.",
  );
  await regenerate.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(regenerate).not.toBeVisible();

  await regenerateButton.click();
  const again = page.getByRole("dialog", {
    name: "Regenerate passphrase",
    exact: true,
  });
  await again.getByLabel("Your password").fill(tester.password);
  await again.getByRole("button", { name: "Continue", exact: true }).click();
  const kit = page.getByRole("dialog", { name: "Emergency kit", exact: true });
  await expect(kit).toBeVisible();
  await page.context().grantPermissions(["clipboard-read", "clipboard-write"]);
  await kit.getByRole("button", { name: "Copy", exact: true }).click();
  await expect(kit.getByRole("status")).toHaveText("Copied.");
  const savedButton = kit.getByRole("button", {
    name: "I saved it, back up now",
    exact: true,
  });
  await expect(savedButton).toBeEnabled();
  const clipboard = await page.evaluate(() => navigator.clipboard.readText());
  expect(clipboard).toMatch(/^[a-z]+(-[a-z]+){9}$/);
  await kit.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(kit).not.toBeVisible();
  await expect(
    page.getByText(
      "Backups are encrypted with the new passphrase from now on.",
      { exact: true },
    ),
  ).toHaveCount(0);

  await regenerateButton.click();
  const last = page.getByRole("dialog", {
    name: "Regenerate passphrase",
    exact: true,
  });
  await last.getByLabel("Your password").fill(tester.password);
  await last.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(kit).toBeVisible();
  const downloadPromise = page.waitForEvent("download");
  await kit
    .getByRole("button", { name: "Download emergency kit", exact: true })
    .click();
  const download = await downloadPromise;
  const text = readFileSync(await download.path(), "utf8");
  passphrase = text.match(/^Passphrase: (.+)$/m)?.[1] ?? "";
  await kit
    .getByRole("button", { name: "I saved it, back up now", exact: true })
    .click();
  await expect(kit).not.toBeVisible();
  await expect(
    page.getByText(
      /^(Backups are encrypted with the new passphrase from now on\.|A backup was already running, with the previous passphrase\. The next one uses the new passphrase\.)$/,
    ),
  ).toBeVisible();
});

test("copy works without the clipboard API", async ({ page }) => {
  // Grodt serves plain HTTP, where navigator.clipboard is undefined.
  await page.addInitScript(() => {
    Object.defineProperty(navigator, "clipboard", { value: undefined });
  });
  await page.goto("/settings/backups");
  const encryption = page.getByRole("region", {
    name: "Encryption",
    exact: true,
  });
  await encryption
    .getByRole("button", { name: "Regenerate", exact: true })
    .click();
  const regenerate = page.getByRole("dialog", {
    name: "Regenerate passphrase",
    exact: true,
  });
  await regenerate.getByLabel("Your password").fill(tester.password);
  await regenerate
    .getByRole("button", { name: "Continue", exact: true })
    .click();
  const kit = page.getByRole("dialog", { name: "Emergency kit", exact: true });
  await expect(kit).toBeVisible();
  await kit.getByRole("button", { name: "Copy", exact: true }).click();
  await expect(kit.getByRole("status")).toHaveText("Copied.");
  await expect(
    kit.getByRole("button", { name: "I saved it, back up now", exact: true }),
  ).toBeEnabled();
  await kit.getByRole("button", { name: "Cancel", exact: true }).click();
});

test("showing the passphrase with the password shows the one the kit had", async ({
  page,
}) => {
  await page.goto("/settings/backups");
  const encryption = page.getByRole("region", {
    name: "Encryption",
    exact: true,
  });
  await encryption.getByRole("button", { name: "Show", exact: true }).click();
  const show = page.getByRole("dialog", {
    name: "Show passphrase",
    exact: true,
  });
  await show.getByLabel("Your password").fill("not-the-password");
  await show
    .getByRole("button", { name: "Show passphrase", exact: true })
    .click();
  await expect(show).toContainText("This is not your password.");
  await show.getByLabel("Your password").fill(tester.password);
  await show
    .getByRole("button", { name: "Show passphrase", exact: true })
    .click();
  const shown = page.getByRole("dialog", { name: "Passphrase", exact: true });
  await expect(shown).toBeVisible();
  await expect(shown.locator("pre")).toHaveText(passphrase);
  await shown.getByRole("button", { name: "Done", exact: true }).click();
  await expect(shown).not.toBeVisible();
});

test("a restore of a backup with no passphrase shows a notice on Backups and beside Backups on Settings", async ({
  page,
}) => {
  await page.route("**/api/v1/screens/backups", async (route) => {
    try {
      const response = await route.fetch();
      const json = await response.json();
      json.settings.restoredUnencrypted = true;
      await route.fulfill({ response, json });
    } catch {
      // The page moved on and dropped the request: nobody waits for this answer.
    }
  });
  await page.route("**/api/v1/me", async (route) => {
    try {
      const response = await route.fetch();
      const json = await response.json();
      json.backupNotice = true;
      await route.fulfill({ response, json });
    } catch {
      // The page moved on and dropped the request: nobody waits for this answer.
    }
  });

  await page.goto("/settings");
  await expect(page.getByRole("link", { name: /Backups/ })).toContainText(
    "Not encrypted",
  );
  await page.getByRole("link", { name: /Backups/ }).click();
  await expect(
    page.getByText(
      "Restored from a backup with no passphrase: backups are not encrypted. Generate a passphrase to encrypt them.",
      { exact: true },
    ),
  ).toBeVisible();
  await page.unroute("**/api/v1/screens/backups");
  await page.unroute("**/api/v1/me");
});

test("a location shows four backups and See all opens its five, titled with it, and Manual keeps it in the address", async ({
  page,
}) => {
  // Five backups in the local folder, as "Back up now" would make them, through the API the screen uses. The first
  // test left its keep count at 3, so it must be raised first.
  const keep = await page.request.put("/api/v1/backup/locations/local", {
    data: { keep: 5 },
  });
  expect(keep.status()).toBe(200);
  while ((await localBackups(page)) < 5) {
    // Backups are named to the second, so one made in the same second would take the previous one's name.
    await page.waitForTimeout(1100);
    const before = await localBackups(page);
    const run = await page.request.post("/api/v1/backup/run", {
      data: { locations: ["local"] },
    });
    expect([200, 201]).toContain(run.status());
    await expect
      .poll(() => localBackups(page), { timeout: 10_000 })
      .toBeGreaterThan(before);
  }
  expect(await localBackups(page)).toBe(5);
  const local = (await backups(page)).locations.find((l) => l.id === "local");
  expect(local).toBeTruthy();
  const name = local?.name ?? "";
  expect(name).not.toBe("");

  // The location's page: the first four, and See all because there are more.
  await page.goto("/settings/backups/locations/local");
  await expect(
    page.getByRole("heading", { name, level: 1, exact: true }),
  ).toBeVisible();
  const here = page.getByRole("region", { name: "Backups here", exact: true });
  await expect(here.getByRole("listitem")).toHaveCount(4);
  await here.getByRole("link", { name: "See all", exact: true }).click();

  // All five, under the location's name.
  await expect(page).toHaveURL(/\/settings\/backups\/all\?location=local$/);
  await expect(
    page.getByRole("heading", { name, level: 1, exact: true }),
  ).toBeVisible();
  const list = page.getByRole("region", { name: "5 backups", exact: true });
  await expect(list.getByRole("listitem")).toHaveCount(5);

  // Manual keeps the location in the address.
  await page.getByRole("radio", { name: "Manual", exact: true }).click();
  await expect(page).toHaveURL(
    /\/settings\/backups\/all\/manual\?location=local$/,
  );
});
