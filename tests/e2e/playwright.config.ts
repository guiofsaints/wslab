import { defineConfig } from "@playwright/test";

// The entry is reached exactly as a developer reaches it: real HTTPS on
// https://localhost:8443 with the project-local CA trusted by the browser's OS
// trust store (`make trust`). Certificate errors are never ignored.
const baseURL = process.env.WSLAB_ENTRY_URL ?? "https://localhost:8443";

export default defineConfig({
  testDir: ".",
  testMatch: "*.spec.ts",
  outputDir: "test-results",
  reporter: [["list"]],
  timeout: 30_000,
  retries: 0,
  workers: 1,
  use: {
    baseURL,
    ignoreHTTPSErrors: false,
    channel: process.env.WSLAB_E2E_CHANNEL ?? "chrome",
    headless: true,
    trace: "off",
    screenshot: "off",
  },
});
