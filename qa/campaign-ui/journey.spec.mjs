import {test,expect} from "@playwright/test";
import {execFileSync} from "node:child_process";
function sql(q){return execFileSync("psql",["-X","-qAt","-v","ON_ERROR_STOP=1","-d",process.env.GUEST_TEST_DSN,"-c",q],{encoding:"utf8"}).trim();}
test("real map, capped chest response loss/recovery, battle and chapter progression",async({page},info)=>{
 const errors=[];page.on("pageerror",e=>errors.push(e.message));
 await page.goto("/");await expect(page.locator(".world h1")).toHaveText("Угольный причал");await expect(page.locator(".world .waypoint small")).toContainText("КАМПАНИЯ");const resources=await page.evaluate(()=>performance.getEntriesByType("resource").map(r=>({path:new URL(r.name).pathname,bytes:r.encodedBodySize})));
 await info.attach("cold-root-bytes",{body:JSON.stringify(resources),contentType:"application/json"});
 await page.getByRole("link",{name:"Карта",exact:true}).click();
 await expect(page.locator(".exp-node")).toHaveCount(6);
 await expect(page.locator(".exp-node.available")).toHaveCount(1);
 const screenshot=async(name)=>{await info.attach(name,{body:await page.screenshot({fullPage:true}),contentType:"image/png"});};
 expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBe(page.viewportSize().width);
 await screenshot("initial-map-"+info.project.name);
 const id=await page.evaluate(async()=>(await(await fetch("/api/v1/profile")).json()).id);
 expect(id).toMatch(/^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/);
 // Deterministic capped preview by aging ONLY this disposable guest. No fixture awards.
 sql("UPDATE guest_profiles SET created_at=now()-interval '11 hours' WHERE id='"+id+"'");
 await page.getByRole("button",{name:"Обновить показания сундука"}).click();
 await expect(page.locator(".exp-chest h2")).toHaveText("1200 мон.");
 await expect(page.locator(".exp-chest p")).toContainText("остановлено");
 const keys=[];let dropped=false;
 await page.route("**/api/v1/profile/idle/claim",async route=>{
  keys.push(route.request().headers()["idempotency-key"]);
  if(dropped)return route.continue();
  dropped=true;const res=await route.fetch();expect(res.status()).toBe(200);
  expect((await res.json()).claimedCoins).toBe("1200");await route.abort("connectionreset");
 });
 await screenshot("capped-chest-"+info.project.name);
 await page.getByRole("button",{name:"Забрать",exact:true}).click();
 await expect(page.getByRole("button",{name:"Повторить ту же операцию"})).toBeVisible();
 await page.reload();
 await page.getByRole("button",{name:"Повторить ту же операцию"}).click();
 await expect(page.locator(".exp-wallet")).toContainText("1200");
 await expect(page.locator(".exp-notice")).toContainText("Получено: 1200");
 await expect(page.locator(".exp-chest h2")).toHaveText("0 мон.");
 await screenshot("claim-receipt-"+info.project.name);expect(keys).toHaveLength(2);expect(keys[1]).toBe(keys[0]);
 await page.getByRole("button",{name:/Глава II:/}).click();
 await expect(page.locator(".exp-node.locked")).toHaveCount(6);
 await expect(page.locator(".exp-fight")).toBeDisabled();
 await page.getByRole("button",{name:/Глава I:/}).click();
 const confirmed=page.waitForResponse(r=>r.url().endsWith("/campaign/battles"));
 await page.getByRole("link",{name:"Лагерь",exact:true}).click();
 await expect(page.locator(".world h1")).toHaveText("Угольный причал");
 await screenshot("native-hub-"+info.project.name);
 await page.locator("#action").click();const receipt=await(await confirmed).json();
 expect(receipt.battle.initialFighters.length).toBe(10);
 await expect(page.locator(".eb-arena canvas")).toBeVisible();
 await screenshot("campaign-battle-"+info.project.name);
 await page.locator('[data-do="speed"]').click();
 const result=page.getByRole("dialog",{name:"Итог боя"});
 await expect(result).toBeVisible({timeout:Math.ceil(receipt.battle.endTick*receipt.battle.tickMs/2+12000)});
 await expect(result).toContainText(receipt.firstClear?"Первая победа: +"+receipt.coinsGranted:"Награда за этот бой: "+receipt.coinsGranted);
 await screenshot("battle-receipt-"+info.project.name);
 await result.getByRole("button",{name:"На карту похода"}).click();
 await expect(page.locator(".exp-node")).toHaveCount(6);

 // Prerequisites are real wins through the public API; no fabricated clear flags.
 await page.evaluate(async()=>{
  const formation=["brannoc","orra","tovrin","neme","elun"].map((heroId,i)=>({slot:i+1,heroId}));
  for(let i=1;i<=6;i++){const res=await fetch("/api/v1/campaign/battles",{method:"POST",headers:{"Content-Type":"application/json","Idempotency-Key":crypto.randomUUID()},body:JSON.stringify({nodeId:"stage-1-"+i,formation})});if(!res.ok||(await res.json()).battle.outcome!=="attacker_win")throw Error("Stage "+i+" failed");}
 });
 await page.reload();await page.getByRole("button",{name:/Глава II:/}).click();
 await expect(page.locator('[data-node="stage-2-1"]')).toHaveClass(/available/);
 await expect(page.locator(".exp-fight")).toBeEnabled();
 await screenshot("chapter-two-"+info.project.name);
 expect(errors).toEqual([]);
});
