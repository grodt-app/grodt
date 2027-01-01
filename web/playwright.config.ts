import { defineConfig } from "@playwright/test";

// Run through `make acceptance`: a Go test starts a server per spec file and passes its address in BASE_URL.
const baseURL = process.env.BASE_URL;
if (!baseURL) {
  throw new Error(
    "BASE_URL is not set: run the browser tests with `make acceptance`",
  );
}

export default defineConfig({
  testDir: "browser",
  forbidOnly: true,
  reporter: "list",
  use: { baseURL, browserName: "chromium", headless: true },
});
