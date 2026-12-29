import assert from "node:assert/strict";
import {readFileSync,readdirSync,statSync} from "node:fs";
const dir="out/content-gate-allure-results";
const rows=readdirSync(dir).filter(x=>x.endsWith("-result.json")).map(f=>JSON.parse(readFileSync(dir+"/"+f)));
assert.equal(rows.length,4,"Three slow Chromium executions plus one real WebKit smoke, not 9 independent scenario-step tests");
assert.deepEqual(rows.map(x=>x.parameters.find(p=>p.name==="Project")?.value).sort(),["compact-320","desktop","phone-390","phone-webkit"]);
function attachments(row){return [...(row.attachments??[]),...(row.steps??[]).flatMap(attachments)]}
for(const r of rows){
 assert.equal(r.status,"passed");
 if(r.parameters.find(p=>p.name==="Project")?.value==="phone-webkit"){
  const attach=attachments(r),s=attach.filter(x=>x.name==="webkit-summary");
  assert.equal(s.length,1);const data=JSON.parse(readFileSync(dir+"/"+s[0].source));
  assert.equal(Object.keys(data.actors).length,10);assert.equal(data.painted.length,10);assert(data.events>0);assert.equal(data.postCount,1);assert.equal(data.networkEmulation,false);assert.equal(data.nativeUnchanged,true);
  for(const name of ["webkit-real-combat","webkit-real-receipt","webkit-real-result"]){let x=attach.filter(a=>a.name===name);assert.equal(x.length,1);assert(statSync(dir+"/"+x[0].source).size>0)}
  continue;
 }
 const data=attachments(r).filter(x=>x.name==="audit-network-and-fights");assert.equal(data.length,1);
 const d=JSON.parse(readFileSync(dir+"/"+data[0].source));
 assert.equal(new Set(d.cards).size,20);assert.equal(new Set(d.active).size,20);
 const a=d.records.find(x=>x.scenario==="cold"),b=d.records.find(x=>x.scenario==="cancel-and-retry"),c=d.records.find(x=>x.scenario==="cached-replay");
 assert(a&&b&&c);assert.equal(b.intentionalFailedRequests,1);assert.equal(c.postCount,2);assert.deepEqual(c.replayArt,[]);assert.equal(c.a11yPacks.length,4);assert.equal(c.sqlBusinessTables,16);assert.equal(c.unchanged,true);
 function distinctWire(entries,predicate){const seen=new Map();for(const e of entries.filter(predicate))seen.set(e.url,Math.max(e.wireBytes,seen.get(e.url)||0));return [...seen.values()].reduce((n,m)=>n+m,0)}
 assert(!a.wire.entries.some(e=>/shoal-v1|vault-v1|frontier-v1|hero-detail/.test(e.url)),"Slow starter journey eagerly loaded unrelated art");
 // Actual HTTP/CDP transfer totals include headers, repeated loads and uncompressed bytes.
 // Enforce an independent active-set wire cap, not reinterpret the build-time gzip figures.
 const sceneWire=distinctWire(a.wire.entries,()=>true),optionalWire=distinctWire(d.wire.entries,e=>/vault-v1|frontier-v1/.test(e.url));
 assert(sceneWire>0&&sceneWire<=1024*1024,"Unique active starter-scene art wire cap exceeded");
 assert(optionalWire>0&&optionalWire<=512*1024,"Unique optional Wave2 pack wire cap exceeded");
 console.log(r.parameters.find(p=>p.name==="Project").value,JSON.stringify({uniqueStarterSceneArtWireBytes:sceneWire,uniqueOptionalPackWireBytes:optionalWire}));
 const matches=d.records.filter(x=>x.battleId);assert.equal(matches.length,2);
 for(const match of matches){assert.equal(Object.keys(match.actors).length,10);assert(match.events>0);assert.equal(match.painted.length,10)}
 for(const x of attachments(r).filter(x=>x.name.endsWith("-real-replay"))){assert(statSync(dir+"/"+x.source).size>0)}
 assert.deepEqual(d.networkEmulation,{down:131072,up:65536,latency:180});
}
assert(statSync("out/content-gate-report/index.html").size>0);
console.log("Verified three separate slow-network Chromium executions (six real battles) and one mobile WebKit smoke (one real expanded battle).");
