// make screenshots: the built web app (web/dist) with sample API answers; no Grodt server.
import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "screenshots",
  forbidOnly: true,
  reporter: "list",
  workers: 1,
  webServer: {
    command: "npm run preview -- --host 127.0.0.1 --port 58101 --strictPort",
    url: "http://127.0.0.1:58101",
    reuseExistingServer: false,
  },
  use: {
    baseURL: "http://127.0.0.1:58101",
    browserName: "chromium",
    headless: true,
    viewport: { width: 1280, height: 800 },
    deviceScaleFactor: 2,
  },
});
