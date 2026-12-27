import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { tmpdir } from 'node:os';
import { assertProductEvidence } from './assert-product-evidence.mjs';
import { assertJobResults } from './assert-job-results.mjs';

test('required status rejects failed, skipped, cancelled and absent jobs', () => {
  const rows = Object.fromEntries(['readiness','go','typescript','storage','contracts','browser'].map(k => [k,{result:'success'}]));
  assert.doesNotThrow(() => assertJobResults(rows));
  for (const result of ['failure','skipped','cancelled', undefined]) assert.throws(() => assertJobResults({...rows,go:{result}}));
  delete rows.browser; assert.throws(() => assertJobResults(rows));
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
