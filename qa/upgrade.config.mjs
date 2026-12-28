import { defineConfig } from "@playwright/test";
import { resolve } from "node:path";
const base = process.env.UPGRADE_TEST_URL ?? "http://127.0.0.1:4172";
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
      use: { viewport: { width: 320, height: 568 }, hasTouch: true },
    },
    { name: "desktop", use: { viewport: { width: 1280, height: 800 } } },
  ],
  ...(process.env.UPGRADE_TEST_URL
    ? {}
    : {
        webServer: {
          command: "./out/bin/guest-api",
          url: base + "/readyz",
          env: {
            DATABASE_URL: process.env.UPGRADE_TEST_DSN,
            HTTP_ADDR: "127.0.0.1:4172",
            FRONTEND_DIST: resolve("../frontend/dist"),
            BATTLE_CATALOG_PATH: resolve("../content/catalog/v1/roster.json"),
          },
        },
      }),
  use: {
    baseURL: base,
    trace: "off",
    launchOptions: { executablePath: process.env.QA_CHROMIUM || undefined },
  },
});
