import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, mkdirSync, rmSync, writeFileSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { tmpdir } from 'node:os';
import { assertProductEvidence } from './assert-product-evidence.mjs';
import { assertJobResults, assertBrowserParts, mandatoryJobs, browserParts } from './assert-job-results.mjs';
import { assertBrowserEvidence, browserEvidenceGroups } from './assert-browser-evidence.mjs';

test('required status rejects failed, skipped, cancelled and absent jobs', () => {
  assert(mandatoryJobs.includes('wave2gate'), 'independent content gate must be mandatory');
  assert(!browserParts.includes('wave2gate'), 'content gate must not become a compatibility shard');
  for (const [expected, verify] of [[mandatoryJobs, assertJobResults], [browserParts, assertBrowserParts]]) {
    const rows = Object.fromEntries(expected.map(k => [k,{result:'success'}]));
    assert.doesNotThrow(() => verify(rows));
    for (const key of expected) {
      for (const result of ['failure','skipped','cancelled', undefined]) assert.throws(() => verify({...rows,[key]:{result}}));
      const partial = {...rows}; delete partial[key]; assert.throws(() => verify(partial));
    }
    assert.throws(() => verify({...rows, additional:{result:'failure'}}));
  }
});

test('compatibility browser evidence rejects any missing or empty report or raw-result group', t => {
  const root = mkdtempSync(join(tmpdir(), 'browser-evidence-'));
  t.after(() => rmSync(root, {force:true,recursive:true}));
  const files = [];
  for (const [report, raw] of browserEvidenceGroups) {
    mkdirSync(join(root, report)); mkdirSync(join(root, raw));
    files.push(join(root, report, 'index.html'), join(root, raw, 'case-result.json'));
  }
  for (const file of files) writeFileSync(file, 'fixture');
  assert.doesNotThrow(() => assertBrowserEvidence(root));
  for (const file of files) {
    rmSync(file); assert.throws(() => assertBrowserEvidence(root), /Missing/);
    writeFileSync(file, ''); assert.throws(() => assertBrowserEvidence(root), /Missing/);
    writeFileSync(file, 'fixture');
  }
  // Earlier successful parts can be reused on a failed-only rerun, but a
  // retained partial or expired source part must never become a green archive.
  const [report, raw] = browserEvidenceGroups.at(-1);
  rmSync(join(root, report), {recursive:true}); rmSync(join(root, raw), {recursive:true});
  assert.throws(() => assertBrowserEvidence(root), /Missing complete browser report/);
});

test('reports cannot silently pass if the product journey or trace is absent', t => {
  const root = mkdtempSync(join(tmpdir(), 'product-evidence-'));
  t.after(() => rmSync(root, {force:true,recursive:true}));
  const dir = join(root,'product-allure-results'); mkdirSync(dir);
  const html = join(root,'product-report'); mkdirSync(html); writeFileSync(join(html,'index.html'),'html');
  assert.throws(() => assertProductEvidence(root), /Expected one/);
  const row = {name:'camp, battle and formation round trip', status:'passed', labels:[{name:'parentSuite',value:'portrait'}]};
  writeFileSync(join(dir,'case-result.json'),JSON.stringify(row));
  assert.throws(() => assertProductEvidence(root), /Missing product trace/);
});

test('declared attachments must resolve to local real evidence, not plausible metadata', t => {
  const root=mkdtempSync(join(tmpdir(),'allure-content-'));
  t.after(()=>rmSync(root,{recursive:true,force:true}));
  const dir=join(root,'product-allure-results');
  mkdirSync(dir);mkdirSync(join(root,'product-report'));writeFileSync(join(root,'product-report','index.html'),'HTML');
  const save=(file,data)=>writeFileSync(join(dir,file),Buffer.isBuffer(data)?data:JSON.stringify(data));
  for (const [project,[w,h]] of Object.entries({portrait:[360,800],desktop:[1366,768]})) {
    const labels=[{name:'parentSuite',value:project}], a=[];
    const put=(name,type,ext,data)=>{
      const source=project+'-'+name+ext;save(source,data);
      return {name,type,source};
    };
    const trace=Buffer.alloc(64);trace.writeUInt32LE(0x04034b50);
    a.push(put('trace','application/zip','.zip',trace));
    for (const screen of ['camp','battle','formation']) {
      const header=Buffer.alloc(45);Buffer.from('89504e470d0a1a0a','hex').copy(header);
      header.writeUInt32BE(13,8);header.write('IHDR',12);header.writeUInt32BE(w,16);header.writeUInt32BE(h,20);
      header.write('IEND',header.length-8);
      a.push(put(screen+'-screen','image/png','.png',header));
      a.push(put(screen+'-audit','application/json','.json',{layout:{width:w,actionBottom:40,navBottom:50,targets:[44],motion:'none'},rules:[]}));
    }
    save(project+'-journey-result.json',{name:'camp, battle and formation round trip',status:'passed',labels,steps:[{attachments:a}]});
    save(project+'-budget-result.json',{name:'production build fits the lightweight JS budget',status:'passed',labels,attachments:[
      put('asset-budget','application/json','.json',{files:4,gzipBytes:1000,limitBytes:256000})
    ]});
  }
  const run=()=>assertProductEvidence(root);
  assert.doesNotThrow(run);
  for (const [file,bad] of [
    ['portrait-camp-screen.png',Buffer.from('not PNG')],['portrait-camp-audit.json',Buffer.from('{')],
    ['portrait-camp-audit.json',{layout:{width:360},rules:[]}],
    ['portrait-asset-budget.json',{files:0,gzipBytes:0,limitBytes:256000}],
    ['portrait-asset-budget.json',{files:1,gzipBytes:256001,limitBytes:256000}],
  ]) {
    const p=join(dir,file), original=readFileSync(p);
    rmSync(p);assert.throws(run,'missing file '+file);save(file,bad);assert.throws(run,'malformed '+file);
    writeFileSync(p,original);assert.doesNotThrow(run);
  }
  const filename='portrait-budget-result.json';
  const row=JSON.parse(readFileSync(join(dir,filename),'utf8'));
  row.attachments[0].source='../product-report/index.html';save(filename,row);assert.throws(run,/Unsafe evidence path/);
});
