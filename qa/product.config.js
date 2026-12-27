import { defineConfig } from '@playwright/test';
export default defineConfig({
  projects:[
    { name:'battle-api', testDir:'./vertical', testMatch:'formation.spec.mjs' },
    { name:'portrait', use:{viewport:{width:360,height:800}, isMobile:true, hasTouch:true} },
    { name:'desktop', use:{viewport:{width:1366,height:768}} },
  ],
  testDir: './product-specs', workers: 1, retries: 0, forbidOnly: true,
  outputDir: './out/product-playwright',
  webServer: {
    command: 'python3 -m http.server 4189 --bind 127.0.0.1 --directory ../frontend/dist',
    url: 'http://127.0.0.1:4189', reuseExistingServer: false,
  },
  reporter: [['list'], ['allure-playwright', { resultsDir:'out/product-allure-results' }]],
  use: {
    baseURL:'http://127.0.0.1:4189', reducedMotion:'reduce',
    trace:'on', screenshot:'only-on-failure',
    launchOptions: { executablePath: process.env.QA_CHROMIUM || undefined },
  },
});
