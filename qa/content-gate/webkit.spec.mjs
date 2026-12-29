import {test,expect} from "@playwright/test";
import {readFileSync} from "node:fs";
import {fileURLToPath} from "node:url";
import {inspectSpritePaint} from "../battle-acceptance/observe.mjs";
const R=fileURLToPath(new URL("../../",import.meta.url));
const json=p=>JSON.parse(readFileSync(R+"/"+p));
const extras=[...json("content/acquisition/v1/pool.json").recruits,...json("content/catalog/wave2/v1/extension.json").heroes];
const packs=json("frontend/dist/art/battle/index.v1.json").packs,byId=new Map(Object.entries(packs).flatMap(([pack,ids])=>ids.map((id,row)=>[id,{pack,row}])));
test("WebKit phone smoke: all seven new heroes in real expanded battle",async({page,browser},info)=>{
 const endpoint="/api/v1/battles/wave2/simulate",path=r=>new URL(r.url()).pathname,errors=[],posts=[];
 page.on("pageerror",e=>errors.push(e.message));
 page.on("request",r=>{if(r.method()==="POST"&&path(r)===endpoint)posts.push(r.postDataJSON())});
 const sessionResponse=page.waitForResponse(r=>path(r)==="/api/v1/session/guest"&&r.request().method()==="POST");
 const campaignResponse=page.waitForResponse(r=>path(r)==="/api/v1/campaign"&&r.request().method()==="GET");
 await page.goto("/");
 const session=await sessionResponse,campaign=await campaignResponse;
 expect(new URL(page.url()).protocol).toBe("https:");
 expect(session.status()).toBe(201);
 expect(campaign.status()).toBe(200);
 const cookie=(await page.context().cookies(page.url())).find(c=>c.name==="__Host-ember_guest");
 expect(Boolean(cookie?.secure&&cookie?.httpOnly&&cookie.sameSite==="Lax")).toBe(true);
 // Assert presence without logging the actual transient authentication token.
 const sent=(await campaign.request().allHeaders()).cookie??"";
 expect(/(?:^|;\s*)__Host-ember_guest=/.test(sent)).toBe(true);
 await expect(page.locator(".exp-wallet")).toHaveText("Кошелёк: 0 мон.");
 const profile=(await(await page.request.get("/api/v1/profile")).json()).id;
 expect(profile).toMatch(/^[a-f0-9-]{36}$/);
 const native=async p=>await(await page.request.get("/api/v1/"+p,{headers:{"X-Expected-Profile":profile}})).json();
 const beforeWallet=await native("profile/wallet"),beforeCampaign=await native("campaign");
 await page.getByRole("link",{name:"Учения",exact:true}).click();
 await page.getByRole("link",{name:"Учебный плац: 20 героев"}).click();
 await expect(page.getByRole("heading",{name:"Двадцать героев"})).toBeVisible({timeout:20000});
 for(const [i,h] of extras.entries()){
  const team=i<5?"attackers":"defenders",slot=page.locator(`[data-team="${team}"][data-slot="${i%5}"]`);
  await slot.click();await page.locator(`[data-pack="${byId.get(h.heroId).pack}"]`).click();
  const b=page.locator(`.w2-roster [data-hero="${h.heroId}"]`);
  await expect(b).toHaveAccessibleName(new RegExp(h.name+".*"+h.signature.display),{timeout:20000});await b.click();
  await expect(slot).toHaveAttribute("data-hero",h.heroId);
 }
 expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBe(390);
 const resultPromise=page.waitForResponse(r=>path(r)===endpoint&&r.status()===200);
 await page.locator(".w2-start").click();
 const body=await(await resultPromise).body(),r=JSON.parse(body);
 expect(r.catalogVersion).toBe("roster.v1-shoal.v1-wave2.v1");
 expect(r.initialFighters.map(h=>h.heroId).sort()).toEqual(extras.map(h=>h.heroId).sort());
 const actors={};for(const f of r.initialFighters){
  const n=r.events.filter(e=>e.actor===f.fighterId&&["move","cast"].includes(e.kind)).length;expect(n).toBeGreaterThan(0);actors[f.heroId]=n;
 }
 await expect(page.locator(".eb-arena canvas")).toBeVisible({timeout:25000});
 const rendered=await inspectSpritePaint(page);expect(rendered).toHaveLength(10);expect(rendered.every(x=>x.visible)).toBe(true);
 expect(rendered.map(x=>x.pack+":"+x.row).sort()).toEqual(extras.map(h=>{const x=byId.get(h.heroId);return x.pack+":"+x.row}).sort());
 await info.attach("webkit-real-combat",{body:await page.screenshot(),contentType:"image/png"});
 await info.attach("webkit-real-receipt",{body,contentType:"application/json"});
 await page.locator('[data-do="speed"]').click();
 const end=page.getByRole("dialog",{name:"Итог боя"});
 await expect(end).toBeVisible({timeout:Math.ceil(r.endTick*r.tickMs/2+20000)});
 expect((await end.textContent()).includes("Первая победа:")).toBe(false);
 await info.attach("webkit-real-result",{body:await page.screenshot(),contentType:"image/png"});
 expect(posts).toHaveLength(1);expect(await native("profile/wallet")).toEqual(beforeWallet);expect(await native("campaign")).toEqual(beforeCampaign);expect(errors).toEqual([]);
 await info.attach("webkit-summary",{body:JSON.stringify({browser:browser.version(),viewport:page.viewportSize(),battleId:r.battleId,actors,painted:rendered,events:r.events.length,postCount:posts.length,nativeUnchanged:true,networkEmulation:false,transport:"https-loopback",nativeSession:{sessionStatus:session.status(),campaignStatus:campaign.status(),secureCookieSent:true}}),contentType:"application/json"});
});
