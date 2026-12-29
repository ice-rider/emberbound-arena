import {test,expect} from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import {readFileSync} from "node:fs";
import {fileURLToPath} from "node:url";
import {execFileSync} from "node:child_process";
import crypto from "node:crypto";
import {inspectSpritePaint} from "../battle-acceptance/observe.mjs";
const R=fileURLToPath(new URL("../../",import.meta.url));
const j=p=>JSON.parse(readFileSync(R+"/"+p));
const starters=j("content/catalog/v1/roster.json").heroes;
const extras=[...j("content/acquisition/v1/pool.json").recruits,...j("content/catalog/wave2/v1/extension.json").heroes];
const ids=new Map([...starters,...extras].map(h=>[h.heroId,h]));
const packs=j("frontend/dist/art/battle/index.v1.json").packs,byId=new Map(Object.entries(packs).flatMap(([pack,ids])=>ids.map((id,row)=>[id,{pack,row}])));
const endpoint="/api/v1/battles/wave2/simulate",urlpath=u=>new URL(u).pathname;
const sum=b=>crypto.createHash("sha256").update(b).digest("hex");
function snapshot(profile){
 expect(profile).toMatch(/^[a-f0-9-]{36}$/);
 const tables=["guest_heroes","guest_campaign_clears","guest_campaign_battles","guest_idle_cursors","resource_commands","resource_lines","resource_wallets","guest_equipment_instances","guest_equipped_items","guest_ticket_grants","guest_recruitment","guest_hero_copies","guest_starter_copy_choices","guest_practice_state","guest_practice_slots","guest_practice_battles"];
 const sql=tables.map(t=>`SELECT '${t}',md5(coalesce(string_agg(to_jsonb(r)::text,'|' ORDER BY to_jsonb(r)::text),'')) FROM ${t} r WHERE profile_id='${profile}'`).join(" UNION ALL ");
 return execFileSync("psql",["-XAt","-v","ON_ERROR_STOP=1",process.env.QA124_DSN,"-c",sql],{encoding:"utf8"}).trim().split("\n").sort();
}
test("independent content gate: 20 cards, two actual fights, three throttled scenarios",async({page,browser},info)=>{
 const logs=[],errors=[],posts=[],completed=[],records=[],activeIDs=new Set(),cardIDs=new Set(),a11yPacks=new Set();
 const rep=info.project.name;
 page.on("pageerror",e=>errors.push(e.message));
 page.on("request",r=>{logs.push({path:urlpath(r.url()),method:r.method()});if(r.method()==="POST"&&urlpath(r.url())===endpoint)posts.push(r.postDataJSON());});
 const cdp=await page.context().newCDPSession(page);
 await cdp.send("Network.enable");
 const reqs=new Map();
 cdp.on("Network.responseReceived",e=>{reqs.set(e.requestId,{url:urlpath(e.response.url),status:e.response.status,cache:e.response.fromDiskCache||e.response.fromServiceWorker||false})});
 cdp.on("Network.loadingFinished",e=>{const r=reqs.get(e.requestId);if(r)completed.push({...r,wireBytes:e.encodedDataLength})});
 const shot=async n=>info.attach(n,{body:await page.screenshot(),contentType:"image/png"});
 const wire=()=>({all:completed.reduce((n,r)=>n+r.wireBytes,0),art:completed.filter(r=>r.url.startsWith("/art/")).reduce((n,r)=>n+r.wireBytes,0),entries:completed.filter(r=>r.url.startsWith("/art/"))});
 await page.goto("/");
 await expect(page.locator(".exp-wallet")).toHaveText("Кошелёк: 0 мон.");
 await expect(page.locator(".exp-count")).toHaveText("10");
 const profile=(await (await page.request.get("/api/v1/profile")).json()).id;
 expect(profile).toMatch(/^[a-f0-9-]{36}$/);
 const native=async p=>await(await page.request.get("/api/v1/"+p,{headers:{"X-Expected-Profile":profile}})).json();
 const beforeWallet=await native("profile/wallet"),beforeCampaign=await native("campaign"),beforeRecruits=await native("profile/recruitment"),beforeDb=snapshot(profile);
 expect(beforeDb).toHaveLength(16);expect(logs.some(r=>/vault-v1|frontier-v1|wave2\.json|wave2\.css/.test(r.path))).toBe(false);
 const coldNative=wire(); completed.length=0;logs.length=0;
 const down=128*1024,up=64*1024,latency=180;
 await cdp.send("Network.emulateNetworkConditions",{offline:false,latency,downloadThroughput:down,uploadThroughput:up,connectionType:"cellular3g"});
 const openPack=async pack=>{
  const tab=page.locator(`[data-pack="${pack}"]`);await tab.click();
  const want=packs[pack].slice().sort();
  await expect.poll(async()=>await page.locator(".w2-roster [data-hero]").evaluateAll(els=>els.map(e=>e.dataset.hero).sort()),{timeout:20000}).toEqual(want);
  for(const id of want){
   const b=page.locator(`.w2-roster [data-hero="${id}"]`);const name=ids.get(id).name,skill=ids.get(id).signature.display;
   await expect(b).toHaveAccessibleName(new RegExp(name+".*"+skill));
   await expect(b.locator("b")).toHaveText(name);await expect(b.locator("small")).toHaveText(skill);
   const css=await b.locator(".w2-face").evaluate(e=>getComputedStyle(e).backgroundImage);
   expect(css).toContain("/art/battle/"+pack+"/portraits.webp");
   const box=await b.boundingBox();expect(box.height).toBeGreaterThanOrEqual(44);expect(box.width).toBeGreaterThanOrEqual(44);
   cardIDs.add(id);
  }
  if(!a11yPacks.has(pack)){const axe=await new AxeBuilder({page}).include(".wave2").withTags(["wcag2a","wcag2aa","wcag21a","wcag21aa"]).analyze();expect(axe.violations.map(v=>({id:v.id,nodes:v.nodes.map(n=>n.target)}))).toEqual([]);a11yPacks.add(pack)}
 };
 const select=async(heroes)=>{
  for (const [i,h] of heroes.entries()){
   const team=i<5?"attackers":"defenders",slot=page.locator(`[data-team="${team}"][data-slot="${i%5}"]`);
   if(await slot.getAttribute("data-hero")===h.heroId)continue;
   await slot.click();await openPack(byId.get(h.heroId).pack);await page.locator(`.w2-roster [data-hero="${h.heroId}"]`).click();
   await expect(slot).toHaveAttribute("data-hero",h.heroId);
  }
 };
 const fight=async(heroes,label)=>{
  await select(heroes);
  const x=await page.locator(".w2-start").boundingBox(),v=page.viewportSize();
  expect(x.y+x.height).toBeLessThanOrEqual(v.height);expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBe(v.width);
  const wait=page.waitForResponse(r=>urlpath(r.url())===endpoint&&r.status()===200);
  await page.locator(".w2-start").click();const response=await wait,body=await response.body(),r=JSON.parse(body);
  expect(r.catalogVersion).toBe("roster.v1-shoal.v1-wave2.v1");
  expect(r.initialFighters.map(h=>h.heroId).sort()).toEqual(heroes.map(h=>h.heroId).sort());expect(r.events.length).toBeGreaterThan(0);
  const casts=new Map();
  for(const f of r.initialFighters){
   const evs=r.events.filter(e=>e.actor===f.fighterId&&["move","cast"].includes(e.kind));
   expect(evs.length,`No movement or cast for ${f.heroId}`).toBeGreaterThan(0);activeIDs.add(f.heroId);
   casts.set(f.heroId,{move:evs.filter(e=>e.kind==="move").length,cast:evs.filter(e=>e.kind==="cast").length});
  }
  await expect(page.locator(".eb-arena canvas")).toBeVisible({timeout:20000});
  const painted=await inspectSpritePaint(page);expect(painted).toHaveLength(10);expect(painted.every(p=>p.visible)).toBe(true);
  expect(painted.map(p=>p.pack+":"+p.row).sort()).toEqual(heroes.map(h=>{const p=byId.get(h.heroId);return p.pack+":"+p.row}).sort());
  await shot(label+"-live");
  await info.attach(label+"-real-replay",{body,contentType:"application/json"});
  const timing=await page.evaluate(()=>new Promise(resolve=>{let samples=[];let start=performance.now();function t(x){samples.push(x);if(x-start>1000)resolve(samples);else requestAnimationFrame(t)}requestAnimationFrame(t)}));
  await page.locator('[data-do="speed"]').click();
  const end=page.getByRole("dialog",{name:"Итог боя"});
  await expect(end).toBeVisible({timeout:Math.ceil(r.endTick*r.tickMs/2+16000)});
  expect((await end.textContent()).includes("Первая победа:")).toBe(false);await shot(label+"-completed");
  records.push({label,battleId:r.battleId,bodySha256:sum(body),events:r.events.length,actors:Object.fromEntries(casts),painted,wallClockRaf:timing.length-1,elapsedMs:timing.at(-1)-timing[0]});
  return end;
 };
 await test.step("01 Cold selected pack only, actual slow transfer and real starter battle",async()=>{
  await page.getByRole("link",{name:"Учения",exact:true}).click();
  await page.getByRole("link",{name:"Учебный плац: 20 героев"}).click();
  await expect(page.getByRole("heading",{name:"Двадцать героев"})).toBeVisible({timeout:20000});
  await openPack("v1");await shot("cold-formation");
  expect(a11yPacks.has("v1")).toBe(true);
  const end=await fight(starters,"starter");
  expect(logs.some(x=>/shoal-v1|vault-v1|frontier-v1|hero-detail/.test(x.path))).toBe(false);
  records.push({scenario:"cold",wire:wire(),paths:logs.map(x=>x.path)});
  await end.getByRole("button",{name:"Повтор",exact:true}).click();await expect(page.locator(".eb-arena canvas")).toBeVisible();expect(posts).toHaveLength(1);
  await page.getByRole("link",{name:"Состав",exact:true}).click();await expect(page.getByRole("heading",{name:"Двадцать героев"})).toBeVisible({timeout:15000});
 });
 await test.step("02 Superseded slow selection and one interrupted real request, retry", async()=>{
  const delayed=page.waitForRequest(r=>urlpath(r.url()).endsWith("/vault-v1/manifest.json"));
  await page.locator('[data-pack="vault-v1"]').click();await delayed;
  await openPack("frontier-v1");
  await expect(page.locator('[data-pack="frontier-v1"]')).toHaveAttribute("aria-pressed","true");
  await expect.poll(()=>completed.some(r=>r.url.endsWith("/vault-v1/heroes.webp")),{timeout:15000}).toBe(true);
  expect(await page.locator(".w2-roster [data-hero]").evaluateAll(els=>els.map(e=>e.dataset.hero).sort())).toEqual(packs["frontier-v1"].slice().sort());
  let failed=0;await page.route("**/shoal-v1/manifest.json",async route=>{failed++;await route.abort("connectionreset")},{times:1});
  await page.locator('[data-pack="shoal-v1"]').click();await expect(page.getByRole("button",{name:"Повторить"})).toBeVisible({timeout:12000});
  expect(failed).toBe(1);await shot("interrupted");
  await page.getByRole("button",{name:"Повторить"}).click();
  await expect.poll(async()=>await page.locator(".w2-roster [data-hero]").count(),{timeout:20000}).toBe(3);
  await openPack("shoal-v1");await openPack("vault-v1");await openPack("frontier-v1");
  records.push({scenario:"cancel-and-retry",intentionalFailedRequests:failed,retainedLatest:"frontier-v1",cards:[...cardIDs]});await shot("recovered-selected-pack");
 });
 await test.step("03 Actual expanded 5×5 + cached replay, no additional POST or art fetch",async()=>{
  const end=await fight(extras,"expanded");
  expect([...cardIDs].sort()).toEqual([...ids.keys()].sort());expect([...activeIDs].sort()).toEqual([...ids.keys()].sort());
  expect(posts).toHaveLength(2);const last=logs.length;
  await end.getByRole("button",{name:"Повтор",exact:true}).click();await expect(page.locator(".eb-arena canvas")).toBeVisible();
  expect(posts).toHaveLength(2);expect(logs.slice(last).some(p=>p.path.startsWith("/art/"))).toBe(false);
  await shot("cached-replay");
  expect(snapshot(profile)).toEqual(beforeDb);expect(await native("profile/wallet")).toEqual(beforeWallet);expect(await native("campaign")).toEqual(beforeCampaign);expect(await native("profile/recruitment")).toEqual(beforeRecruits);
  expect(errors).toEqual([]);expect(a11yPacks.size).toBe(4);records.push({scenario:"cached-replay",a11yPacks:[...a11yPacks],postCount:posts.length,replayArt:logs.slice(last).filter(p=>p.path.startsWith("/art/")),sqlBusinessTables:beforeDb.length,unchanged:true});
 });
 await info.attach("audit-network-and-fights",{body:JSON.stringify({networkEmulation:{down,up,latency},coldNative,wire:wire(),cards:[...cardIDs],active:[...activeIDs],records,browser:browser.version(),logs},null,2),contentType:"application/json"});
 await cdp.detach();
});
