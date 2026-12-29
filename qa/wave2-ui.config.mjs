import { defineConfig } from "@playwright/test";
import { resolve } from "node:path";
const baseURL = "http://127.0.0.1:4196";
export default defineConfig({
  testDir: "./wave2-ui",
  workers: 1,
  retries: 0,
  forbidOnly: true,
  timeout: 140000,
  projects: [
    {
      name: "compact-320",
      use: {
        viewport: { width: 320, height: 568 },
        isMobile: true,
        hasTouch: true,
      },
    },
    {
      name: "phone-390",
      use: {
        viewport: { width: 390, height: 844 },
        isMobile: true,
        hasTouch: true,
      },
    },
    { name: "desktop", use: { viewport: { width: 1440, height: 900 } } },
  ],
  webServer: {
    command: process.env.WAVE2_TEST_API || "./out/bin/guest-api",
    url: baseURL + "/readyz",
    env: {
      DATABASE_URL: process.env.WAVE2_TEST_DSN,
      HTTP_ADDR: "127.0.0.1:4196",
      FRONTEND_DIST: resolve("../frontend/dist"),
      BATTLE_CATALOG_PATH: resolve("../content/catalog/v1/roster.json"),
    },
  },
  use: {
    baseURL,
    browserName: "chromium",
    reducedMotion: "reduce",
    trace: "off",
    launchOptions: { executablePath: process.env.QA_CHROMIUM || undefined },
  },
  reporter: [
    ["list"],
    ["allure-playwright", { resultsDir: "out/wave2-ui-allure-results" }],
  ],
  outputDir: "./out/wave2-ui-playwright",
});
