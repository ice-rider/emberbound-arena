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
    command: 'mkdir -p ../qa/out && go build -mod=readonly -trimpath -o ../qa/out/product-server ./cmd/api && exec ../qa/out/product-server',
    cwd: '../backend',
    env: { HTTP_ADDR: '127.0.0.1:4189', FRONTEND_DIST:'../frontend/dist', BATTLE_CATALOG_PATH:'../content/catalog/v1/roster.json', DATABASE_URL:'postgres://qa:qa@127.0.0.1:5432/qa?sslmode=disable' },
    timeout: 120000,
    url: 'http://127.0.0.1:4189', reuseExistingServer: false,
  },
  reporter: [['list'], ['allure-playwright', { resultsDir:'out/product-allure-results' }]],
  use: {
    baseURL:'http://127.0.0.1:4189', reducedMotion:'reduce',
    trace:'on', screenshot:'only-on-failure',
    launchOptions: { executablePath: process.env.QA_CHROMIUM || undefined },
  },
});
