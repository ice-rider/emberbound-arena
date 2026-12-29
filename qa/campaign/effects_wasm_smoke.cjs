// Exercise the actual production-style JS host bridge. Its entropy is always
// fresh. Equality after removing the two random battle/snapshot IDs tests
// current deterministic rules; byte parity with injected *test-only* entropy
// is enforced separately by real native and Go-WASM HTTP-service tests.
const fs = require("node:fs");
const path = require("node:path");
const assert = require("node:assert/strict");
const crypto = require("node:crypto");
const { performance } = require("node:perf_hooks");

globalThis.crypto ??= crypto.webcrypto;
globalThis.performance ??= performance;
const [wasm, runtime, nativeReplay] = process.argv.slice(2);
require(path.resolve(runtime));
const root = path.resolve(__dirname, "../..");
const files = [
    "content/catalog/v1/roster.json",
    "content/acquisition/v1/pool.json",
    "content/catalog/wave2/v1/extension.json",
    "content/catalog/enhanced/v1/effects.json",
    "content/catalog/enhanced/v1/kits.json",
].map(p => new Uint8Array(fs.readFileSync(path.join(root,p))));
function picks(ids) { return ids.map((heroId,i) => ({ slot:i+1,heroId })); }
const intent = { attackers:picks(["iven","orra","neme","vey","saeli"]),
    defenders:picks(["kirsa","elun","brannoc","drost","tovrin"]) };
const endpoint = "/api/v1/battles/effects/simulate";
function post(body, requestPath=endpoint) {
    return emberEffectsHandle("POST",requestPath,"application/json",new Uint8Array(Buffer.from(JSON.stringify(body))));
}
function comparable(raw) { const result=JSON.parse(raw); delete result.battleId; delete result.snapshotId; return result; }
(async () => {
    const go = new Go();
    const { instance } = await WebAssembly.instantiate(fs.readFileSync(wasm),go.importObject);
    void go.run(instance);
    for(let i=0;i<100 && typeof globalThis.emberEffectsInit!=="function";i++)await new Promise(r=>setTimeout(r,5));
    assert.equal(typeof globalThis.emberEffectsHandle,"function");
    assert.equal(post(intent).status,503);
    const changed = files[4].slice();
    changed[0] ^= 1;
    assert.equal(emberEffectsInit(...files.slice(0,4),changed),false);
    assert.equal(emberEffectsInit(...files),true);
    assert.equal(emberEffectsInit(...files),false);
    const start=performance.now();
    const a=post(intent), b=post(intent);
    assert.equal(a.status,200);assert.equal(b.status,200);
    assert.equal(a.headers["Cache-Control"],"no-store");
    assert.equal(a.headers["Content-Type"],"application/json");
    assert.notEqual(JSON.parse(a.body).battleId,JSON.parse(b.body).battleId);
    assert.deepEqual(comparable(a.body),comparable(b.body));
    assert.deepEqual(comparable(a.body),comparable(fs.readFileSync(nativeReplay,"utf8")));
    assert.equal(post({...intent,seed:"0000000000000042"}).status,400);
    assert.equal(post(intent,endpoint+"?seed=1").status,400);
    assert.equal(post({...intent,attackers:picks(["tesra","orra","neme","vey","saeli"])}).status,422);
    const result=JSON.parse(a.body);
    console.log(JSON.stringify({actualBridge:"pass",fullResultBytes:Buffer.byteLength(a.body),
        ticks:result.endTick+1,events:result.events.length,twoCallsMS:performance.now()-start,
        sameNativeExceptFreshBattleAndSnapshotIDs:true,wasmBytes:fs.statSync(wasm).size}));
    process.exit(0);
})().catch(err=>{console.error(err);process.exit(1)});
