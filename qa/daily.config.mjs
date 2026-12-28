import { defineConfig } from "@playwright/test";
export default defineConfig({
  testDir: "./daily-cycle",
  testMatch: "cycle.spec.mjs",
  workers: 1,
  retries: 0,
  forbidOnly: true,
  timeout: 120_000,
  outputDir: "./out/daily-playwright",
  reporter: [
    ["list"],
    ["allure-playwright", { resultsDir: "out/daily-allure-results" }],
  ],
  use: { trace: "off" },
});
