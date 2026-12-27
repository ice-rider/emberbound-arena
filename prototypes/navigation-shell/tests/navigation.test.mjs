import { after, before, test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import http from "node:http";
import { chromium } from "playwright";
import { createRequire } from "node:module";
const require=createRequire(import.meta.url);
const root=fileURLToPath(new URL("../",import.meta.url));
const results=path.join(root,"test-results");
let server,browser,base;
before(async()=>{
 await fs.mkdir(results,{recursive:true});
 server=http.createServer(async(req,res)=>{
   try {
     const name=new URL(req.url,"http://localhost").pathname;
     const file=path.resolve(root,"."+ (name === "/"?"/index.html":name));
     if(!file.startsWith(root)){res.writeHead(403).end();return;}
     const data=await fs.readFile(file);
     const mime={".html":"text/html",".css":"text/css",".js":"text/javascript",".svg":"image/svg+xml"};
     res.writeHead(200,{"Content-Type":mime[path.extname(file)] || "application/octet-stream"}).end(data);
   }catch{res.writeHead(404).end();}
 });
 await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));
 base="http://127.0.0.1:"+server.address().port;
 browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true});
});
after(async()=>{await browser?.close();if(server) await new Promise(done=>server.close(done));});
for (const [label,width,height,touch] of [["mobile",360,800,true],["desktop",1366,768,false]]) {
 test(label+" navigation, accessibility and geometry",async()=>{
  const context=await browser.newContext({viewport:{width,height},hasTouch:touch,isMobile:touch,deviceScaleFactor:1,reducedMotion:"reduce"});
  try {
   const page=await context.newPage();const errors=[];const report=[];
   page.on("pageerror",err=>errors.push(err.message));
   await page.goto(base);
   for(const [index,route] of ["camp","battle","formation"].entries()){
    const current=page.locator('nav [aria-current="page"][href="#'+route+'"]');
    await current.waitFor();assert.equal(await current.getAttribute("href"),"#"+route);
    assert.equal(await page.locator("h1").count(),1);
    await page.locator(".plate img").evaluate(img=>img.decode());
    const geometry=await page.evaluate(()=>({
     documentWidth:document.documentElement.scrollWidth,
     action:document.querySelector("#action").getBoundingClientRect().toJSON(),
     nav:document.querySelector("nav").getBoundingClientRect().toJSON(),
     animation:getComputedStyle(document.querySelector(".leaf")).animationName,
     controlHeights:[...document.querySelectorAll("nav a,button")].map(el=>el.getBoundingClientRect().height)
    }));
    assert.equal(geometry.documentWidth,width);
    assert.ok(geometry.action.bottom<=height && geometry.nav.bottom<=height,"action and navigation visible");
    assert.ok(geometry.controlHeights.every(v=>v>=44));
    assert.equal(geometry.animation,"none");
    await page.addScriptTag({path:require.resolve("axe-core/axe.min.js")});
    const audit=await page.evaluate(async()=>window.axe.run(document,{runOnly:{type:"tag",values:["wcag2a","wcag2aa","wcag21a","wcag21aa"]}}));
    assert.deepEqual(audit.violations.map(v=>v.id),[]);
    report.push({route,documentWidth:geometry.documentWidth,actionBottom:Math.round(geometry.action.bottom),navBottom:Math.round(geometry.nav.bottom),testedRules:audit.passes.length,violations:audit.violations.length});
    await page.screenshot({path:path.join(results,label+"-"+route+".png")});
    const action=page.getByRole("button");
    if(touch){await action.tap();}
    else{
      if(index===0){await page.keyboard.press("Tab");assert.equal(await page.locator(":focus").getAttribute("class"),"skip");await page.keyboard.press("Enter");}
      await page.keyboard.press("Tab");assert.ok(await action.evaluate(el=>el.matches(":focus-visible")&&getComputedStyle(el).outlineStyle!=="none"));
      await page.keyboard.press("Enter");
    }
    if(index<2)await page.waitForURL("**/#"+["battle","formation"][index]);
   }
   assert.match(await page.getByRole("status").innerText(),/Ольв/);
   await page.goBack();await page.waitForURL("**/#battle");
   await page.locator('nav [aria-current="page"][href="#battle"]').waitFor();
   const home=page.getByRole("link",{name:/Лагерь/});
   if(touch)await home.tap();else{await page.keyboard.press("Tab");await page.keyboard.press("Tab");assert.ok(await home.evaluate(el=>el.matches(":focus-visible")));await page.keyboard.press("Enter");}
   await page.waitForURL("**/#camp");assert.deepEqual(errors,[]);
   await fs.writeFile(path.join(results,label+".json"),JSON.stringify({browser:browser.version(),viewport:[width,height],report},null,2));
  }finally{await context.close();}
 });
}
