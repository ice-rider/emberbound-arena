import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, mkdirSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';
const script = fileURLToPath(new URL('./summary.mjs', import.meta.url));

function summarize(t, profiles = {}) {
  const cwd = mkdtempSync(join(tmpdir(), 'qa-summary-'));
  t.after(() => rmSync(cwd, { recursive: true, force: true }));
  mkdirSync(join(cwd, 'out/coverage'), { recursive: true });
  for (const [file, text] of Object.entries(profiles)) writeFileSync(join(cwd, 'out/coverage', file), text);
  return spawnSync(process.execPath, [script], { cwd, encoding: 'utf8' });
}
test('missing profiles report unavailable instead of zero or 100%', t => {
  const { stdout, status } = summarize(t);
  assert.equal(status, 0);
  assert.match(stdout, /Go · statements \| N\/A/);
  assert.match(stdout, /TS · lines \| N\/A/);
});
test('Go statement weights and deduplicated LCOV lines stay independent', t => {
  const { stdout, status } = summarize(t, {
    'go.profile': 'mode: atomic\nsvc/a.go:1.1,2.2 3 0\nsvc/a.go:1.1,2.2 3 2\nsvc/a.go:3.1,4.2 1 0\n',
    'lcov.info': 'SF:hero.ts\nDA:1,0\nDA:2,0\nend_of_record\nSF:hero.ts\nDA:1,2\nend_of_record\n',
  });
  assert.equal(status, 0);
  assert.match(stdout, /Go · statements \| 75.0% \| 3\/4/);
  assert.match(stdout, /TS · lines \| 50.0% \| 1\/2/);
});
test('invalid input fails instead of producing a plausible percentage', t => {
  assert.notEqual(summarize(t, { 'go.profile': 'mode: count\ninvalid\n' }).status, 0);
  assert.notEqual(summarize(t, { 'lcov.info': 'DA:7,1\n' }).status, 0);
});
