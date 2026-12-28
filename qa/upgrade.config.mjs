import { defineConfig } from "@playwright/test";
export default defineConfig({
  testDir: "./upgrade-acceptance",
  workers: 1,
  retries: 0,
  forbidOnly: true,
  outputDir: "./out/upgrade-playwright",
  reporter: [
    ["list"],
    ["allure-playwright", { resultsDir: "out/upgrade-allure-results" }],
  ],
  projects: [
    {
      name: "mobile",
      use: { viewport: { width: 320, height: 650 }, hasTouch: true },
    },
    { name: "desktop", use: { viewport: { width: 1280, height: 800 } } },
  ],
  use: {
    baseURL: process.env.UPGRADE_TEST_URL,
    trace: "off",
    launchOptions: { executablePath: process.env.QA_CHROMIUM || undefined },
  },
});
