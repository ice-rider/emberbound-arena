import {defineConfig} from "@playwright/test";
import {resolve} from "node:path";
const base="http://127.0.0.1:4171";
export default defineConfig({testDir:"./campaign-ui",workers:1,retries:0,forbidOnly:true,timeout:85000,
projects:[{name:"compact-320",use:{viewport:{width:320,height:568},isMobile:true,hasTouch:true}},{name:"phone-390",use:{viewport:{width:390,height:844},isMobile:true,hasTouch:true}},{name:"desktop",use:{viewport:{width:1440,height:900}}}],
webServer:{command:process.env.CAMPAIGN_TEST_API||"./out/bin/guest-api",url:base+"/readyz",env:{DATABASE_URL:process.env.GUEST_TEST_DSN,HTTP_ADDR:"127.0.0.1:4171",FRONTEND_DIST:resolve("../frontend/dist"),BATTLE_CATALOG_PATH:resolve("../content/catalog/v1/roster.json")}},
use:{baseURL:base,browserName:"chromium",reducedMotion:"reduce",trace:"off",launchOptions:{executablePath:process.env.QA_CHROMIUM||undefined}},
reporter:[["list"],["allure-playwright",{resultsDir:"out/campaign-ui-allure-results"}]],outputDir:"./out/campaign-ui-playwright"});
