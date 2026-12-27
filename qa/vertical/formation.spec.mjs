import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { test, expect } from './http-fixture.mjs';
import { observe } from './observe.mjs';
import { cases, invalidCase } from './cases.mjs';

const read = path => JSON.parse(readFileSync(new URL(path, import.meta.url), 'utf8'));
const roster = read('../../content/catalog/v1/roster.json');
const encounter = roster.encounters.find(e => e.encounterId === 'sluice-echo');
const v2Root = fileURLToPath(new URL('../../contracts/battle/v2/', import.meta.url));

// This oracle is intentionally interpreted independently of Go. The case is
// specified by visible mechanics (who the flood hits and which team wins), not
// a bulk snapshot that can be blindly regenerated whenever the engine changes.


for (const c of cases) {
  test(c.name, async ({request, endpoint},info) => {
    const formation = encounter[c.key];
    expect(formation.map(p => p.heroId).sort()).toEqual(encounter.baseline.map(p => p.heroId).sort());
    const selection = {encounterId:encounter.encounterId, formation};
    await info.attach('selection', {body:JSON.stringify(selection),contentType:'application/json'});
    const response = await test.step('Submit five heroes to the Go HTTP service', async () =>
      request.post(endpoint, {data:selection, timeout:10000}));
    expect(response.status()).toBe(200);
    expect(response.headers()['content-type']).toMatch(/^application\/json\b/);
    const raw = await response.body();
    await info.attach('public-replay-v2', {body:raw,contentType:'application/json'});
    await test.step('Validate the exact HTTP response against the published schema', async () => {
      execFileSync(process.env.QA_CONTRACT_PYTHON || 'python3', ['-c', [
        'import json,sys',
        'from validate import validate',
        'validate(json.load(sys.stdin))',
      ].join('\n')], {cwd:v2Root,input:raw,timeout:15000});
    });
    const got = observe(JSON.parse(raw),formation,encounter,'spillway');
    await info.attach('observed-battle', {body:JSON.stringify(got,null,2),contentType:'application/json'});
    expect(got.rulesVersion).toBe('classic-skills-v2');
    expect(got.catalogVersion).toBe(roster.catalogVersion);
    expect(got.observedCast?.targets.sort()).toEqual([...c.targets].sort());
    expect(got.firstDefeat).not.toBeNull();
    expect(got.reason).toBe('elimination');
    expect(got.outcome).toBe(c.outcome);
  });
}

test(invalidCase, async ({request, endpoint},info) => {
  const formation = structuredClone(encounter.baseline);
  formation[4].heroId = formation[0].heroId;
  const response = await request.post(endpoint, {data:{encounterId:encounter.encounterId,formation}});
  const body = await response.body();
  await info.attach('rejected-formation', {body, contentType:'application/json'});
  expect(response.status()).toBe(422);
  expect(JSON.parse(body)).toEqual({error:{code:'invalid_formation'}});
});
