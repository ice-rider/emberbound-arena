import { lstatSync, readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import assert from 'node:assert/strict';
import { cases, invalidCase } from './vertical/cases.mjs';
import { observe, unchangedFighters } from './vertical/observe.mjs';
import { pathToFileURL } from 'node:url';

const journey = 'camp, battle and formation round trip';
const budget = 'production build fits the lightweight JS budget';
const sizes = {portrait:[360,800], desktop:[1366,768]};
const png = Buffer.from([137,80,78,71,13,10,26,10]);
const allAttachments = s => [...(s.attachments ?? []), ...(s.steps ?? []).flatMap(allAttachments)];
const positiveInt = n => Number.isSafeInteger(n) && n > 0;
const isFile = p => { const s = lstatSync(p); return s.isFile() && s.size > 0; };

function attachmentBytes(dir, list, name, types) {
  const match = list.filter(a => a.name === name && types.includes(a.type));
  if (match.length !== 1) throw Error('Missing product '+name+' or duplicate attachment');
  const source = match[0].source;
  if (typeof source !== 'string' || !/^[a-zA-Z0-9][a-zA-Z0-9_.-]*$/.test(source)) throw Error('Unsafe evidence path: '+name);
  const file = join(dir,source);
  if (!isFile(file)) throw Error('Empty or non-file attachment: '+name);
  return readFileSync(file);
}

function assertScreen(bytes, width, height) {
  if (bytes.length < 45 || !bytes.subarray(0,8).equals(png) ||
      bytes.readUInt32BE(8) !== 13 || bytes.toString('ascii',12,16) !== 'IHDR' ||
      bytes.readUInt32BE(16) !== width || bytes.readUInt32BE(20) !== height ||
      bytes.toString('ascii',bytes.length-8,bytes.length-4) !== 'IEND')
    throw Error('Invalid PNG screenshot or wrong viewport dimensions');
}

function assertAudit(bytes,width,height) {
  const {layout, rules} = JSON.parse(bytes.toString('utf8'));
  if (!Array.isArray(rules) || rules.length !== 0 || !layout || layout.width !== width ||
      layout.motion !== 'none' || ![layout.actionBottom,layout.navBottom].every(n=>Number.isFinite(n) && n>0 && n<=height) ||
      !Array.isArray(layout.targets) || !layout.targets.length || !layout.targets.every(n=>Number.isFinite(n) && n>=44))
    throw Error('Invalid passed screen audit');
}

export function assertProductEvidence(root = 'out') {
  const dir = join(root, 'product-allure-results');
  const rows = readdirSync(dir).filter(n => n.endsWith('-result.json')).map(n=>JSON.parse(readFileSync(join(dir,n),'utf8')));
  for (const [project,[width,height]] of Object.entries(sizes)) {
    for (const name of [journey, budget]) {
      const match = rows.filter(r => r.name===name && r.labels?.some(l=>l.name==='parentSuite' && l.value===project));
      if (match.length !== 1) throw Error('Expected one '+project+' result for '+name);
      const row = match[0], list = allAttachments(row);
      if (!['passed','broken','failed'].includes(row.status)) throw Error('Skipped/missing result: '+name);
      if (row.status !== 'passed' && !row.statusDetails?.message) throw Error('Missing failure diagnostic: '+name);
      if (name === budget) {
        const {gzipBytes,files,limitBytes} = JSON.parse(attachmentBytes(dir,list,'asset-budget',['application/json']).toString('utf8'));
        if (!positiveInt(gzipBytes) || !positiveInt(files) || limitBytes !== 256000 ||
            (row.status === 'passed' && gzipBytes>limitBytes)) throw Error('Invalid product asset-budget metrics');
        continue;
      }
      const trace = attachmentBytes(dir,list,'trace',['application/vnd.allure.playwright-trace','application/zip']);
      if (trace.length < 22 || trace.readUInt32LE(0)!==0x04034b50) throw Error('Invalid product trace ZIP: '+project);
      if (row.status === 'passed') for (const screen of ['camp','battle','formation']) {
        assertScreen(attachmentBytes(dir,list,screen+'-screen',['image/png']),width,height);
        assertAudit(attachmentBytes(dir,list,screen+'-audit',['application/json']),width,height);
      }
    }
  }
  if (!isFile(join(root,'product-report','index.html'))) throw Error('Missing product offline report');
}
// Keep API evidence independent of browser coverage: one set per build, not
// one per viewport. Validate real attachment bytes, not just manifest names.
export function assertVerticalEvidence(root = 'out') {
  const dir = join(root, 'product-allure-results');
  const results = readdirSync(dir).filter(n=>n.endsWith('-result.json'))
    .map(n=>JSON.parse(readFileSync(join(dir,n),'utf8')))
    .filter(r=>r.labels?.some(l=>l.name==='parentSuite' && l.value==='battle-api'));
  assert.deepEqual(results.map(r=>r.name).sort(),[...cases.map(c=>c.name),invalidCase].sort());
  const {encounters} = JSON.parse(readFileSync(new URL('../content/catalog/v1/roster.json',import.meta.url)));
  const encounter = encounters.find(e=>e.encounterId==='sluice-echo');
  const teams = [];
  for (const row of results) {
    if (['broken','failed'].includes(row.status) && row.statusDetails?.message) continue;
    assert.equal(row.status,'passed','skipped/undocumented API result: '+row.name);
    const bytes = key => JSON.parse(attachmentBytes(dir,allAttachments(row),key,['application/json']));
    if (row.name === invalidCase) {
      assert.deepEqual(bytes('rejected-formation'),{error:{code:'invalid_formation'}});
    } else {
      const c = cases.find(c=>c.name===row.name);
      const selection = bytes('selection'), replay = bytes('public-replay-v2');
      assert.deepEqual(selection,{encounterId:encounter.encounterId, formation:encounter[c.key]});
      assert.deepEqual(bytes('observed-battle'),observe(replay,selection.formation,encounter,'spillway'));
      assert.equal(replay.outcome,c.outcome);
      teams.push(unchangedFighters(replay));
    }
  }
  if (teams.length===2) assert.deepEqual(teams[0],teams[1],'changing slots changed combatant identity/stats');
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  assertProductEvidence();
  assertVerticalEvidence();
  console.log('Verified both product viewports, real PNGs, audits, trace ZIPs, measured budgets and offline Allure HTML.');
}
