import assert from "node:assert/strict";
import {createHash} from "node:crypto";
import {readFileSync,readdirSync,lstatSync} from "node:fs";
import {join} from "node:path";
import {pathToFileURL} from "node:url";

const dir="out/content-gate-allure-results";
const chromiumShots=["cold-formation","starter-live","starter-completed","interrupted","recovered-selected-pack","expanded-live","expanded-completed","cached-replay"];
const replayNames=["starter-real-replay","expanded-real-replay"];
const sorted=xs=>[...xs].sort();
function attachments(row){return [...(row.attachments??[]),...(row.steps??[]).flatMap(attachments)]}
function getAttachment(row,root,name,type,used){
 const selected=attachments(row).filter(x=>x.name===name);
 assert.equal(selected.length,1,"Expected exactly one attachment: "+name);
 const {source,type:actualType}=selected[0];
 assert.equal(actualType,type,"Wrong attachment type: "+name);
 assert(typeof source==="string"&&/^[A-Za-z0-9][A-Za-z0-9_.-]*$/.test(source),"Invalid attachment filename: "+name);
 assert(!used.has(source),"Reused attachment file: "+name);used.add(source);
 const path=join(root,source),stat=lstatSync(path);
 assert(stat.isFile()&&stat.size>0,"Missing or empty attachment file: "+name);
 return readFileSync(path);
}
function getPng(row,root,name,used){
 const raw=getAttachment(row,root,name,"image/png",used);
 const signature=Buffer.from([137,80,78,71,13,10,26,10]);
 assert(raw.length>=45&&raw.subarray(0,8).equals(signature)&&raw.readUInt32BE(8)===13&&raw.toString("ascii",12,16)==="IHDR"&&raw.readUInt32BE(16)>0&&raw.readUInt32BE(20)>0&&raw.subarray(-12,-4).equals(Buffer.from([0,0,0,0,73,69,78,68])),"Invalid PNG screenshot: "+name);
}
function readReceipt(raw,summary,kind){
 const r=JSON.parse(raw);
 assert.equal(r.catalogVersion,"roster.v1-shoal.v1-wave2.v1");
 assert.equal(r.battleId,summary.battleId);
 assert(r.battleId&&Array.isArray(r.events)&&r.events.length>0);
 assert.equal(r.events.length,summary.events,"Receipt event count mismatch");
 assert(Array.isArray(r.initialFighters)&&r.initialFighters.length===10);
 const heroes=r.initialFighters.map(f=>f.heroId);
 assert(heroes.every(x=>typeof x==="string"&&x.length>0)&&new Set(heroes).size===10);
 assert.equal(new Set(r.initialFighters.map(f=>f.fighterId)).size,10);
 assert.deepEqual(sorted(Object.keys(summary.actors)),sorted(heroes),"Receipt actor identity mismatch");
 assert.equal(summary.painted.length,10);
 assert(summary.painted.every(x=>x.visible===true),"Missing visible fighter");
 let castsObserved=0;
 for(const f of r.initialFighters){
  const n={move:0,cast:0};
  for(const e of r.events)if(e.actor===f.fighterId&&Object.hasOwn(n,e.kind))n[e.kind]++;
  // Participation contract is a real move OR cast; a hero can die before casting.
  assert(n.move+n.cast>0,"No gameplay action for "+f.heroId);
  assert.deepEqual(summary.actors[f.heroId],kind==="webkit"?n.move+n.cast:n,"Receipt actor action mismatch: "+f.heroId);
  if(n.cast>0)castsObserved++;
 }
 return {heroes,castsObserved};
}

export function verifyChromiumAttachments(row,root,d,used=new Set()){
 assert.deepEqual(sorted(attachments(row).filter(x=>x.name.endsWith("-real-replay")).map(x=>x.name)),sorted(replayNames),"Expected starter and expanded replay receipts");
 for(const name of chromiumShots)getPng(row,root,name,used);
 const matches=d.records.filter(x=>x.battleId);
 assert.deepEqual(sorted(matches.map(x=>x.label)),["expanded","starter"],"Expected both named battle summaries");
 const results=matches.map(match=>{
  const raw=getAttachment(row,root,match.label+"-real-replay","application/json",used);
  assert.match(match.bodySha256,/^[a-f0-9]{64}$/);
  assert.equal(createHash("sha256").update(raw).digest("hex"),match.bodySha256,"Replay SHA-256 mismatch: "+match.label);
  return readReceipt(raw,match,"chromium");
 });
 assert.equal(new Set(matches.map(x=>x.battleId)).size,2,"Reused battle ID");
 const heroes=results.flatMap(x=>x.heroes);
 assert.equal(new Set(heroes).size,20,"Expected 20 distinct actual fighters");
 assert.deepEqual(sorted(heroes),sorted(d.cards),"Card roster and recorded fights differ");
 assert.deepEqual(sorted(heroes),sorted(d.active),"Participating roster and recorded fights differ");
 return results.reduce((n,r)=>n+r.castsObserved,0);
}

export function verifyWebKitAttachments(row,root,data,used=new Set()){
 for(const name of ["webkit-real-combat","webkit-real-result"])getPng(row,root,name,used);
 const raw=getAttachment(row,root,"webkit-real-receipt","application/json",used);
 return readReceipt(raw,data,"webkit").castsObserved;
}
export function assertContentEvidence(root=dir,report="out/content-gate-report/index.html"){
 const rows=readdirSync(root).filter(x=>x.endsWith("-result.json")).map(f=>JSON.parse(readFileSync(join(root,f))));
 assert.equal(rows.length,4,"Three slow Chromium executions plus one real WebKit smoke, not 9 independent scenario-step tests");
 assert.deepEqual(rows.map(x=>x.parameters.find(p=>p.name==="Project")?.value).sort(),["compact-320","desktop","phone-390","phone-webkit"]);
 for(const r of rows){
  const project=r.parameters.find(p=>p.name==="Project")?.value,used=new Set();
  assert.equal(r.status,"passed");
  if(project==="phone-webkit"){
   const data=JSON.parse(getAttachment(r,root,"webkit-summary","application/json",used));
   assert.equal(Object.keys(data.actors).length,10);assert.equal(data.painted.length,10);assert(data.events>0);assert.equal(data.postCount,1);assert.equal(data.networkEmulation,false);assert.equal(data.nativeUnchanged,true);
   assert.equal(data.transport,"https-loopback");assert.deepEqual(data.nativeSession,{sessionStatus:201,campaignStatus:200,secureCookieSent:true});
   const castsObserved=verifyWebKitAttachments(r,root,data,used);
   console.log(project,JSON.stringify({participatingHeroes:10,heroesObservedCasting:castsObserved}));
   continue;
  }
  const d=JSON.parse(getAttachment(r,root,"audit-network-and-fights","application/json",used));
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
  const castsObserved=verifyChromiumAttachments(r,root,d,used);
  console.log(project,JSON.stringify({uniqueStarterSceneArtWireBytes:sceneWire,uniqueOptionalPackWireBytes:optionalWire,participatingHeroes:20,heroesObservedCasting:castsObserved}));
  assert.deepEqual(d.networkEmulation,{down:131072,up:65536,latency:180});
 }
 assert(lstatSync(report).isFile()&&lstatSync(report).size>0);
 console.log("Verified three separate slow-network Chromium executions (six real battles) and one mobile WebKit smoke (one real expanded battle).");
}
if(process.argv[1]&&import.meta.url===pathToFileURL(process.argv[1]).href)assertContentEvidence();
