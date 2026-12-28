import {test,expect} from "@playwright/test";
import {execFileSync} from "node:child_process";
import AxeBuilder from "@axe-core/playwright";
function sql(q){return execFileSync("psql",["-X","-qAt","-v","ON_ERROR_STOP=1","-d",process.env.GUEST_TEST_DSN,"-c",q],{encoding:"utf8"}).trim();}
test("real map, capped chest response loss/recovery, battle and chapter progression",async({page},info)=>{
 const errors=[];page.on("pageerror",e=>errors.push(e.message));
 await page.goto("/");await expect(page.locator(".exp-title h1")).toHaveText("Солёные печи");await expect(page.locator(".exp-post h2")).toHaveText("Угольный причал");await expect(page.locator(".exp-patrol-unit")).toHaveCount(5);const resources=await page.evaluate(()=>performance.getEntriesByType("resource").map(r=>({path:new URL(r.name).pathname,bytes:r.encodedBodySize})));
 await info.attach("cold-root-bytes",{body:JSON.stringify(resources),contentType:"application/json"});
 await page.getByRole("link",{name:"Карта",exact:true}).click();
 await expect(page.locator(".exp-node")).toHaveCount(6);
 await expect(page.locator(".exp-node.available")).toHaveCount(1);
 const screenshot=async(name)=>{await info.attach(name,{body:await page.screenshot({fullPage:true}),contentType:"image/png"});};
 expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBe(page.viewportSize().width);
 const nativeAudit=async()=>{const result=await new AxeBuilder({page}).withTags(["wcag2a","wcag2aa","wcag21a","wcag21aa"]).analyze();expect(result.violations.map(v=>v.id)).toEqual([]);};
 await nativeAudit();
 const targets=await page.locator(".exp-fight,.exp-field-chest,.exp-open-chest,.exp-switch button,.exp-node").evaluateAll(items=>items.map(el=>{const r=el.getBoundingClientRect();return {width:r.width,height:r.height,bottom:r.bottom};}));
 expect(targets.every(r=>r.width>=44&&r.height>=44&&r.bottom<=page.viewportSize().height+1)).toBe(true);
 const assertChestAboveStatus=async()=>{
  const chest=await page.locator(".exp-field-chest").boundingBox();
  const patrol=await page.locator(".exp-patrol").boundingBox();
  const status=await page.locator(".exp-post-status").boundingBox();
  expect(chest).not.toBeNull();expect(patrol).not.toBeNull();expect(status).not.toBeNull();
  expect(chest.y).toBeGreaterThanOrEqual(patrol.y-1);
  expect(chest.y+chest.height).toBeLessThanOrEqual(status.y);
  await info.attach("chest-layout-"+info.project.name,{body:JSON.stringify({chest,patrol,status}),contentType:"application/json"});
 };
 await assertChestAboveStatus();
 await screenshot("initial-map-"+info.project.name);
 const id=await page.evaluate(async()=>(await(await fetch("/api/v1/profile")).json()).id);
 expect(id).toMatch(/^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/);
 // Deterministic capped preview by aging ONLY this disposable guest. No fixture awards.
 sql("UPDATE guest_profiles SET created_at=now()-interval '11 hours' WHERE id='"+id+"'");
 await page.getByRole("button",{name:"Награды",exact:true}).click();
 await expect(page.getByRole("dialog",{name:"Награды дозора"})).toBeVisible();
 await page.getByRole("button",{name:"Обновить показания сундука"}).click();
 await expect(page.locator(".exp-reward-coin h2")).toHaveText("1200 мон.");
 await expect(page.locator(".exp-chest p")).toContainText("остановлено");
 const keys=[],owners=[];let dropped=false;
 const originalCookies=await page.context().cookies();
 const second=await page.context().browser().newContext();
 const other=await second.newPage();await other.goto(new URL("/api/v1/profile",page.url()).href);
 const b=await other.evaluate(async()=>(await(await fetch("/api/v1/session/guest",{method:"POST"})).json()).id);
 expect(b).toMatch(/^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/);expect(b).not.toBe(id);
 const otherCookies=await second.cookies();await second.close();
 await page.route("**/api/v1/profile/idle/claim",async route=>{
  keys.push(route.request().headers()["idempotency-key"]);owners.push(route.request().headers()["x-expected-profile"]);
  if(dropped)return route.continue();
  dropped=true;const res=await route.fetch();expect(res.status()).toBe(200);
  expect((await res.json()).claimedCoins).toBe("1200");await route.abort("connectionreset");
 });
 await nativeAudit();
 await screenshot("capped-chest-"+info.project.name);
 await page.getByRole("button",{name:"Забрать",exact:true}).click();
 await expect(page.getByRole("button",{name:"Повторить ту же операцию"})).toBeVisible();
 // Switch the real browser cookie while old tab retains the old pending command.
 await page.context().addCookies(otherCookies);
 const blocked=page.waitForResponse(r=>r.url().endsWith("/profile/idle/claim"));
 await page.getByRole("button",{name:"Повторить ту же операцию"}).click();
 const denied=await blocked;expect(denied.status()).toBe(409);expect((await denied.json()).error.code).toBe("profile_changed");
 await expect(page.getByText("Профиль сменился.",{exact:false})).toBeVisible();
 await expect(page.locator(".exp-wallet")).toHaveCount(0);
 // A stale battle intent also cannot mutate the fresh account.
 const mismatch=await page.evaluate(async owner=>{
 const formation=["brannoc","orra","tovrin","neme","elun"].map((heroId,i)=>({slot:i+1,heroId}));
 const r=await fetch("/api/v1/campaign/battles",{method:"POST",headers:{"X-Expected-Profile":owner,"Idempotency-Key":crypto.randomUUID(),"Content-Type":"application/json"},body:JSON.stringify({nodeId:"stage-1-1",formation})});
 return {status:r.status,body:await r.json()};
 },id);
 expect(mismatch.status).toBe(409);expect(mismatch.body.error.code).toBe("profile_changed");
 await page.getByRole("button",{name:"Повторить загрузку"}).click();
 await expect(page.locator(".exp-wallet")).toHaveText("Кошелёк: 0 мон.");
 await expect(page.getByRole("button",{name:"Повторить ту же операцию"})).toHaveCount(0);
 await expect(page.locator(".exp-node.cleared")).toHaveCount(0);
 expect(sql("SELECT count(*) FROM resource_commands WHERE profile_id='"+b+"'")).toBe("0");
 expect(sql("SELECT count(*) FROM guest_idle_cursors WHERE profile_id='"+b+"'")).toBe("0");
 // Old guest is restored, the old journal survived and its exact original key is replayed.
 await page.context().addCookies(originalCookies);
 const blockedBattle=page.waitForResponse(r=>r.url().endsWith("/campaign/battles"));
 await page.locator(".exp-fight").click();
 const deniedBattle=await blockedBattle;
 expect(deniedBattle.status()).toBe(409);expect(deniedBattle.request().headers()["x-expected-profile"]).toBe(b);
 expect((await deniedBattle.json()).error.code).toBe("profile_changed");
 await expect(page.getByText("Профиль сменился.",{exact:false})).toBeVisible();
 expect(sql("SELECT count(*) FROM resource_commands WHERE profile_id='"+id+"'")).toBe("1");
 await page.reload();
 await page.getByRole("button",{name:"Повторить ту же операцию"}).click();
 await expect(page.locator(".exp-wallet")).toContainText("1200");
 await expect(page.locator(".exp-notice")).toContainText("Получено: 1200");
 await page.getByRole("button",{name:"Награды",exact:true}).click();
 await expect(page.locator(".exp-reward-coin h2")).toHaveText("0 мон.");
 await page.getByRole("button",{name:"Закрыть награды"}).click();
 await screenshot("claim-receipt-"+info.project.name);expect(keys).toHaveLength(3);expect(new Set(keys).size).toBe(1);expect(owners).toEqual([id,id,id]);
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
 await expect(page.locator(".eb-party .eb-portrait")).toHaveCount(5);
 await expect(page.locator(".eb-party progress")).toHaveCount(10);
 await screenshot("campaign-battle-"+info.project.name);
 await page.locator('[data-do="speed"]').click();
 const result=page.getByRole("dialog",{name:"Итог боя"});
 await expect(result).toBeVisible({timeout:Math.ceil(receipt.battle.endTick*receipt.battle.tickMs/2+12000)});
 await expect(result).toContainText(receipt.firstClear?"Первая победа: +"+receipt.coinsGranted:"Награда за этот бой: "+receipt.coinsGranted);
 await screenshot("battle-receipt-"+info.project.name);
 await result.getByRole("button",{name:"На карту похода"}).click();
 await expect(page.locator(".exp-node")).toHaveCount(6);

 // Prerequisites are real wins through the public API; no fabricated clear flags.
 await page.evaluate(async owner=>{
  const formation=["brannoc","orra","tovrin","neme","elun"].map((heroId,i)=>({slot:i+1,heroId}));
  for(let i=1;i<=6;i++){const res=await fetch("/api/v1/campaign/battles",{method:"POST",headers:{"X-Expected-Profile":owner,"Content-Type":"application/json","Idempotency-Key":crypto.randomUUID()},body:JSON.stringify({nodeId:"stage-1-"+i,formation})});if(!res.ok||(await res.json()).battle.outcome!=="attacker_win")throw Error("Stage "+i+" failed");}
 },id);
 await page.reload();await page.getByRole("button",{name:/Глава II:/}).click();
 await expect(page.locator('[data-node="stage-2-1"]')).toHaveClass(/available/);
 await expect(page.locator(".exp-fight")).toBeEnabled();
 await assertChestAboveStatus();
 await screenshot("chapter-two-"+info.project.name);
 expect(errors).toEqual([]);
});
