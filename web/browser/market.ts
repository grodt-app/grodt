import { cpSync } from "node:fs";
import { join } from "node:path";
import { expect, type Page } from "@playwright/test";

/** The folder of the test plugin market (acceptance/testdata/market) once enableMarket installed it. */
export const marketDir = () => join(process.env.PLUGINS_DIR ?? "", "market");

/**
 * Installs the test plugin as market, the market-data providers First Market and Second Market, and enables it, then
 * waits until it runs.
 */
export async function enableMarket(page: Page) {
  const dir = marketDir();
  cpSync(join("..", "acceptance", "testdata", "market"), dir, {
    recursive: true,
  });
  const arch = process.arch === "x64" ? "amd64" : process.arch;
  cpSync(
    process.env.PROBE_BIN ?? "",
    join(dir, "bin", `${process.platform}-${arch}`),
  );
  await expect
    .poll(
      async () =>
        (
          await page.request.post("/api/v1/plugins/market/enable", {
            data: { acknowledged: true },
          })
        ).status(),
      { timeout: 10_000 },
    )
    .toBe(200);
  await expect
    .poll(
      async () =>
        (await (await page.request.get("/api/v1/plugins")).json()).items.find(
          (p: { id: string }) => p.id === "market",
        )?.status,
    )
    .toBe("running");
}
