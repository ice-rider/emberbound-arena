import {test} from "node:test";
import assert from "node:assert/strict";
import {mkdtempSync,writeFileSync,rmSync,readFileSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {createHash} from "node:crypto";
import {verifyChromiumAttachments,verifyWebKitAttachments} from "./assert-evidence.mjs";

// Synthetic guard fixtures only: not game executions or Allure product evidence.
const png=Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jG1sAAAAASUVORK5CYII=","base64");
function fixture(t){
 const root=mkdtempSync(join(tmpdir(),"wave2-evidence-guard-"));
 t.after(()=>rmSync(root,{recursive:true,force:true}));
 const row={attachments:[],steps:[]};
 const put=(name,type,body)=>{
  const source=name+(type==="image/png"?".png":".json");
  writeFileSync(join(root,source),body);row.attachments.push({name,type,source});return source;
 };
 for(const name of ["cold-formation","starter-live","starter-completed","interrupted","recovered-selected-pack","expanded-live","expanded-completed","cached-replay"])put(name,"image/png",png);
 const records=[],heroes=[];
 for(const label of ["starter","expanded"]){
  const initialFighters=Array.from({length:10},(_,i)=>({heroId:label+i,fighterId:label+"f"+i}));
  heroes.push(...initialFighters.map(x=>x.heroId));
  const events=initialFighters.map((f,i)=>({kind:i===0?"move":"cast",actor:f.fighterId}));
  const body=Buffer.from(JSON.stringify({catalogVersion:"roster.v1-shoal.v1-wave2.v1",battleId:label,initialFighters,events}));
  put(label+"-real-replay","application/json",body);
  records.push({label,battleId:label,bodySha256:createHash("sha256").update(body).digest("hex"),events:events.length,actors:Object.fromEntries(initialFighters.map((f,i)=>[f.heroId,{move:i===0?1:0,cast:i===0?0:1}])),painted:initialFighters.map(()=>({visible:true}))});
 }
 return {root,row,data:{records,cards:heroes,active:heroes.slice()},put};
}
test("exact two receipts and eight PNGs are checked; move-only actors participate",t=>{
 const {root,row,data}=fixture(t);
 assert.equal(verifyChromiumAttachments(row,root,data),18);
});
test("missing and duplicate replay metadata must fail",t=>{
 const {root,row,data}=fixture(t);
 const x=row.attachments.pop();assert.equal(x.name,"expanded-real-replay");
 assert.throws(()=>verifyChromiumAttachments(row,root,data),/Expected starter and expanded/);
 row.attachments.push(x,x);
 assert.throws(()=>verifyChromiumAttachments(row,root,data),/Expected starter and expanded/);
});
test("missing screenshot metadata and missing attachment file must fail",t=>{
 const {root,row,data}=fixture(t);
 const i=row.attachments.findIndex(x=>x.name==="cached-replay"),x=row.attachments.splice(i,1)[0];
 assert.throws(()=>verifyChromiumAttachments(row,root,data),/cached-replay/);
 row.attachments.push(x);rmSync(join(root,x.source));
 assert.throws(()=>verifyChromiumAttachments(row,root,data),/ENOENT/);
});
test("empty, fake PNG and reused screenshot paths must fail",t=>{
 const {root,row,data}=fixture(t),x=row.attachments.find(x=>x.name==="cached-replay");
 writeFileSync(join(root,x.source),"");assert.throws(()=>verifyChromiumAttachments(row,root,data),/empty attachment/);
 writeFileSync(join(root,x.source),"not an image");assert.throws(()=>verifyChromiumAttachments(row,root,data),/Invalid PNG/);
 x.source=row.attachments.find(x=>x.name==="starter-live").source;
 assert.throws(()=>verifyChromiumAttachments(row,root,data),/Reused attachment/);
});
test("receipt content mismatch and fabricated actor summaries fail",t=>{
 const {root,row,data}=fixture(t),x=row.attachments.find(x=>x.name==="starter-real-replay"),p=join(root,x.source),original=readFileSync(p);
 writeFileSync(p,Buffer.concat([original,Buffer.from(" ")]));
 assert.throws(()=>verifyChromiumAttachments(row,root,data),/SHA-256 mismatch/);
 writeFileSync(p,original);data.records[0].actors.starter0.cast=99;
 assert.throws(()=>verifyChromiumAttachments(row,root,data),/actor action mismatch/);
});
test("WebKit requires both PNGs and a real structurally matching receipt",t=>{
 const {root,row,data,put}=fixture(t);
 row.attachments=[];
 put("webkit-real-combat","image/png",png);put("webkit-real-result","image/png",png);
 const raw=readFileSync(join(root,"expanded-real-replay.json"));
 put("webkit-real-receipt","application/json",raw);
 const d={...data.records[1],actors:Object.fromEntries(Object.keys(data.records[1].actors).map(id=>[id,1]))};
 assert.equal(verifyWebKitAttachments(row,root,d),9);
 rmSync(join(root,"webkit-real-result.png"));assert.throws(()=>verifyWebKitAttachments(row,root,d),/ENOENT/);
});
