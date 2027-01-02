import { defineConfig } from "@playwright/test";

// Run through `make screenshots`: scripts/screenshots.sh starts grodt demo and passes its address in BASE_URL.
const baseURL = process.env.BASE_URL;
if (!baseURL) {
  throw new Error("BASE_URL is not set: run make screenshots");
}

export default defineConfig({
  testDir: "screenshots",
  forbidOnly: true,
  reporter: "list",
  workers: 1,
  use: {
    baseURL,
    browserName: "chromium",
    headless: true,
    viewport: { width: 1280, height: 800 },
    deviceScaleFactor: 2,
  },
});
