import { defineConfig } from "@playwright/test";
export default defineConfig({
  testDir: "./guest-acceptance",
  workers: 1,
  retries: 0,
  forbidOnly: true,
  timeout: 45_000,
  outputDir: "./out/guest-playwright",
  reporter: [
    ["list"],
    ["allure-playwright", { resultsDir: "out/guest-allure-results" }],
  ],
  // Network traces may contain a bearer; only sanitized evidence is published.
  use: {
    browserName: "chromium",
    trace: "off",
    launchOptions: { executablePath: process.env.QA_CHROMIUM || undefined },
  },
});
