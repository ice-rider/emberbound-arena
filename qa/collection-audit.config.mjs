import { defineConfig } from "@playwright/test";
export default defineConfig({
  testDir: "./collection-audit-ui",
  workers: 1,
  retries: 0,
  forbidOnly: true,
  timeout: 170000,
  outputDir: "./out/collection-audit-ui-playwright",
  reporter: [
    ["list"],
    [
      "allure-playwright",
      { resultsDir: "out/collection-audit-ui-allure-results" },
    ],
  ],
  projects: [
    {
      name: "compact-320",
      use: {
        viewport: { width: 320, height: 568 },
        isMobile: true,
        hasTouch: true,
      },
    },
    { name: "desktop", use: { viewport: { width: 1440, height: 900 } } },
  ],
  use: {
    baseURL: "http://127.0.0.1:4197",
    browserName: "chromium",
    trace: "off",
    reducedMotion: "reduce",
    launchOptions: { executablePath: process.env.QA_CHROMIUM || undefined },
  },
});
