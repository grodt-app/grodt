import { cpSync } from "node:fs";
import { join } from "node:path";
import { type APIRequestContext, expect } from "@playwright/test";

// An obviously fake password, so that the secret scan does not flag it.
export const tester = { username: "Tester", password: "password-for-tests" };

/**
 * Creates the first user, Tester, if the server has none yet, and logs request in as them. A Tester who has not done
 * onboarding step 2 gets EUR and Europe/Budapest, so that the app opens on Home.
 */
export async function logIn(request: APIRequestContext) {
  const { needed } = await (await request.get("/api/v1/setup")).json();
  const res = needed
    ? await request.post("/api/v1/setup", {
        data: { setupCode: process.env.SETUP_CODE, ...tester },
      })
    : await request.post("/api/v1/session", { data: tester });
  expect(res.status()).toBe(201);
  if ((await res.json()).homeCurrency === null) {
    const patch = await request.patch("/api/v1/me", {
      data: { homeCurrency: "EUR", timeZone: "Europe/Budapest" },
    });
    expect(patch.status()).toBe(200);
  }
}

/**
 * Installs the test plugin in the spec's plugin folder as the market-data providers First Market and Second Market
 * (acceptance/testdata/market), which find fixed listings, and enables it as a user on request.
 */
export async function enableMarket(request: APIRequestContext) {
  const dir = join(process.env.PLUGINS_DIR ?? "", "market");
  cpSync(join("..", "acceptance", "testdata", "market"), dir, {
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
          await request.post("/api/v1/plugins/market/enable", {
            data: { acknowledged: true },
          })
        ).status(),
      { timeout: 10_000 },
    )
    .toBe(200);
}
