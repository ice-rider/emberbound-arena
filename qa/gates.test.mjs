import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { mkdtempSync, mkdirSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
function sandbox(t) {
  const dir=mkdtempSync(join(tmpdir(),'qa-gates-')); t.after(()=>rmSync(dir,{recursive:true,force:true})); return dir;
}
const command = (cwd, script, env={}) => spawnSync(process.execPath,[fileURLToPath(new URL(script,import.meta.url))], {
  cwd, encoding:'utf8', env:{ PATH:process.env.PATH, ...env },
});
test('a PR cannot silently remove activated product gates', t => {
  const cwd=sandbox(t);
  const git=(...args)=>execFileSync('git',args,{cwd,encoding:'utf8'}).trim();
  git('init','-q'); mkdirSync(join(cwd,'.github')); writeFileSync(join(cwd,'.github/product-ci.required'),'');
  git('add','.github'); git('-c','user.name=fixture','-c','user.email=synthetic@invalid.example','commit','-qm','fixture');
  const env={GITHUB_EVENT_NAME:'pull_request',QA_BASE_SHA:git('rev-parse','HEAD')};
  assert.notEqual(command(cwd,'./product-readiness.mjs',env).status,0,'missing production hooks must fail after activation');
  rmSync(join(cwd,'.github/product-ci.required'));
  const removed=command(cwd,'./product-readiness.mjs',env);
  assert.notEqual(removed.status,0); assert.match(removed.stderr,/Cannot remove/);
  assert.notEqual(command(cwd,'./product-readiness.mjs',{GITHUB_EVENT_NAME:'pull_request'}).status,0);
  assert.equal(command(cwd,'./product-readiness.mjs').status,0,'a never-activated checkout is explicitly not active');
});
test('successful reporter output requires both distinct viewports and an offline HTML report', t => {
  const cwd=sandbox(t); mkdirSync(join(cwd,'out/allure-results'),{recursive:true}); mkdirSync(join(cwd,'out/report'));
  const result=(id,viewport)=>writeFileSync(join(cwd,'out/allure-results',id+'-result.json'), JSON.stringify({name:'fixture',status:'passed',labels:[{name:'parentSuite',value:viewport}]}));
  const run=()=>command(cwd,'./assert-evidence.mjs').status;
  assert.notEqual(run(),0,'empty reporter output must fail');
  result('a','portrait'); result('b','portrait');
  writeFileSync(join(cwd,'out/report/index.html'),'<!doctype html>');
  assert.notEqual(run(),0,'duplicate project must fail');
  result('b','desktop'); assert.equal(run(),0);
  rmSync(join(cwd,'out/report/index.html')); assert.notEqual(run(),0,'missing report must fail');
});
