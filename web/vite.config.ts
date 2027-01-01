/// <reference types="vitest/config" />
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react()],
  // Unit tests only: the Playwright specs in browser/ run with make acceptance.
  test: {
    include: ["src/**/*.test.{ts,tsx}", "piggybank/src/**/*.test.{ts,tsx}"],
  },
});
