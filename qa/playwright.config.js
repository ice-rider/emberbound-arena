import { defineConfig } from '@playwright/test';

export default defineConfig({
  testDir: './specs',
  outputDir: './out/playwright',
  retries: 0,
  workers: 1,
  forbidOnly: true,
  reporter: [['list'], ['allure-playwright', { resultsDir: 'out/allure-results' }]],
  use: {
    browserName: 'chromium',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    launchOptions: { executablePath: process.env.QA_CHROMIUM || undefined },
  },
  projects: [
    { name: 'portrait', use: { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true } },
    { name: 'desktop', use: { viewport: { width: 1366, height: 768 } } },
  ],
});
