import {readFileSync,readdirSync} from "node:fs";
import {createHash} from "node:crypto";
import {gzipSync} from "node:zlib";
import {resolve,relative} from "node:path";
import {fileURLToPath} from "node:url";
import assert from "node:assert/strict";
const R=fileURLToPath(new URL("../../",import.meta.url)),V=resolve(R,"frontend/dist");
const read=p=>readFileSync(resolve(R,p)),j=p=>JSON.parse(read(p));
const sha=(b,method="sha256")=>createHash(method).update(b).digest("hex");
const blob=b=>sha(Buffer.concat([Buffer.from(`blob ${b.length}\0`),b]),"sha1");
const a=j("art/hero-template/accepted-provenance.json"),b=j("art/hero-template/wave2-provenance.json");
const packs={...a.packs,...b.packs},known={...a.publicRuntimeFiles,...b.publicRuntimeFiles,...a.separateSharedResources};
const roster=j("content/catalog/v1/roster.json").heroes,recruits=j("content/acquisition/v1/pool.json").recruits,extension=j("content/catalog/wave2/v1/extension.json").heroes;
assert.deepEqual([roster.length,recruits.length,extension.length],[10,3,7]);
assert.equal(blob(read("content/catalog/wave2/v1/extension.json")),b.acceptedMechanicsGitBlobSha1,"Wave2 source/art provenance mismatch");
const cards=new Map([...roster,...recruits,...extension].map(x=>[x.heroId,x]));assert.equal(cards.size,20);
assert.equal(Object.values(packs).flat().length,20);assert.deepEqual(Object.values(packs).flat().sort(),[...cards.keys()].sort());
for(const p of [a,b]){assert.deepEqual(p.thirdPartyAssets,[]);assert.match(p.archivedEditableSha256,/^[a-f0-9]{64}$/);for(const h of Object.values(p.heroes)){assert.match(h.sourceMaster.sha256,/^[a-f0-9]{64}$/);assert(h.sourceMaster.bytes>0)}}
known["art/classic-campaign.webp"]={sha256:"84dcf22fc4eeac75d99554c4151cf80db3336d12ae6da459ec0514f7d5e291c4",bytes:read("frontend/public/art/classic-campaign.webp").length};
for(const [path,d] of Object.entries(known)){let src=path==="art/classic-campaign.webp"?"frontend/public/"+path:path;const bytes=read(src);assert.equal(bytes.length,d.bytes,path);assert.equal(sha(bytes),d.sha256,path)}
const native={"content/catalog/v1/roster.json":"175622c582913451523290a334123cedd1b1e83f","content/acquisition/v1/pool.json":"5d9138f29aaf29923ea404608b6d2d0c97b19ae1","content/campaign/v1/campaign.json":"df2a483f6688a2154bc5ac17484e0e67319f3d14","content/equipment/v1/equipment.json":"c63718f80c90aa2dbf101b463da92ef8d6e791b0"};
for(const [p,h] of Object.entries(native))assert.equal(blob(read(p)),h,"Stage03 native content changed: "+p);
const svg={"art/watch-terrace.svg":"88a621ad194feada6f31d08fc73bf11b8c1cbd9a","art/waymarks.svg":"0a40939e9d3b76ed9f1f08b0bcb86da7e4e492bd"};
const generated="art/battle/index.v1.json";
function* files(p){for(const x of readdirSync(p,{withFileTypes:true})){const path=resolve(p,x.name);if(x.isDirectory())yield* files(path);else if(x.isFile())yield path;else throw Error("Unexpected non-file in deployed art "+path)}}
for(const f of files(resolve(V,"art"))){const p=relative(V,f),bytes=readFileSync(f);if(p===generated){assert.deepEqual(JSON.parse(bytes),{version:1,packs});continue}if(svg[p]){assert.equal(blob(bytes),svg[p]);continue}assert(known[p],"Unregistered art file "+p);assert.equal(sha(bytes),known[p].sha256,p)}
const webp=(p,wh)=>{const i=readFileSync(resolve(V,p));assert.equal(i.toString("ascii",0,4),"RIFF");assert.equal(i.toString("ascii",8,16),"WEBPVP8X");assert(i[20]&16,"Alpha flag missing "+p);const w=i.readUIntLE(24,3)+1,h=i.readUIntLE(27,3)+1;if(wh)assert.deepEqual([w,h],wh,p);else assert(w>64&&h>64,p);return sha(i)};
const rows=[];
for(const [pack,ids] of Object.entries(packs)){
 const path="art/battle/"+pack,m=JSON.parse(readFileSync(resolve(V,path,"manifest.json")));
 assert.equal(m.facing,"right");assert.equal(m.heroCell,96);assert.equal(m.portraitCell,64);assert.deepEqual(Object.values(m.poses).sort((a,b)=>a-b),[0,1,2,3,4,5,6]);
 assert.deepEqual(Object.keys(m.heroes).sort(),ids.slice().sort());
 assert.deepEqual(Object.values(m.heroes).map(x=>x.row).sort((a,b)=>a-b),Array.from({length:ids.length},(_,i)=>i));
 webp(path+"/heroes.webp",[672,96*ids.length]);webp(path+"/portraits.webp",[64*ids.length,64]);
 for(const id of ids){const h=cards.get(id);assert(h.name&&h.title&&h.role&&h.school&&h.signature.id&&h.signature.display);for(const k of ["hp","attack","defense"])assert(h.baseStats[k]>0);rows.push({id,pack,row:m.heroes[id].row,hqSha256:webp("art/hero-detail/"+id+".webp")})}
}
const bytes=paths=>paths.reduce((n,f)=>n+gzipSync(readFileSync(f),{level:9}).byteLength,0);
const optionalArt=bytes(["vault-v1","frontier-v1"].flatMap(x=>[...files(resolve(V,"art/battle",x))]));
const optionalHQ=bytes(extension.map(h=>resolve(V,"art/hero-detail",h.heroId+".webp")));
const optionalCode=bytes([...files(resolve(V,"pages/wave2")),resolve(V,"wave2.css"),resolve(V,"content/wave2.json")]);
assert(optionalArt<=491520&&optionalHQ<=458752&&optionalCode<=12288,"Optional pack exceeds stage04 approved transfer budget");
console.log(JSON.stringify({heroCount:cards.size,cards:rows,registeredProvenanceFiles:Object.keys(known).length,sourceArchives:[a.archivedEditableSha256,b.archivedEditableSha256],nativeBaseline:"Stage03 3c996a399bb03798e7bb6618b72babb6c75b9e53",optionalGzipBytes:{art:optionalArt,hq:optionalHQ,code:optionalCode},limitations:"Public runtime hashes/headers and provenance declarations only; private source ZIPs and decoded alpha cells separately checked by QA-09, no legal authorship clearance"},null,2));
