import { defineConfig } from "@playwright/test";
import { resolve } from "node:path";
const port = 4188;
const baseURL = `http://127.0.0.1:${port}`;
export default defineConfig({
  testDir: "./battle-acceptance",
  testMatch: "**/*.spec.mjs",
  workers: 1,
  retries: 0,
  forbidOnly: true,
  timeout: 160_000,
  outputDir: "./out/battle-playwright",
  reporter: [
    ["list"],
    ["allure-playwright", { resultsDir: "out/battle-allure-results" }],
  ],
  use: { baseURL, trace: "on", screenshot: "only-on-failure" },
  webServer: {
    command: "go run -mod=readonly ./cmd/api",
    cwd: resolve(import.meta.dirname, "../backend"),
    url: baseURL + "/",
    timeout: 90_000,
    reuseExistingServer: false,
    env: {
      HTTP_ADDR: `127.0.0.1:${port}`,
      FRONTEND_DIST: resolve(import.meta.dirname, "../frontend/dist"),
      BATTLE_CATALOG_PATH: resolve(
        import.meta.dirname,
        "../content/catalog/v1/roster.json",
      ),
    },
  },
  projects: [
    {
      name: "phone-chromium",
      grep: /@portrait-flow/,
      use: {
        browserName: "chromium",
        viewport: { width: 360, height: 800 },
        isMobile: true,
        hasTouch: true,
        launchOptions: { executablePath: process.env.QA_CHROMIUM || undefined },
      },
    },
    {
      name: "desktop-chromium",
      grep: /@desktop-flow/,
      use: {
        browserName: "chromium",
        viewport: { width: 1366, height: 768 },
        launchOptions: { executablePath: process.env.QA_CHROMIUM || undefined },
      },
    },
    {
      name: "phone-webkit",
      grep: /@webkit-smoke/,
      use: {
        browserName: "webkit",
        viewport: { width: 360, height: 800 },
        isMobile: true,
        hasTouch: true,
        launchOptions: { executablePath: process.env.QA_WEBKIT || undefined },
      },
    },
  ],
});
