import { existsSync, readFileSync, readdirSync } from 'node:fs';

const read = file => readFileSync(file, 'utf8');
const pct = (hit, total) => total ? (100 * hit / total).toFixed(1) + '%' : 'N/A (no measured code)';
const metrics = [];
const go = 'out/coverage/go.profile';
if (existsSync(go)) {
  let total = 0, hit = 0;
  const blocks = new Map();
  for (const line of read(go).trim().split('\n').slice(1)) {
    const match = /^(.+:\d+\.\d+,\d+\.\d+) (\d+) (\d+)$/.exec(line);
    if (!match) throw Error('Malformed Go coverage record');
    const [, location, count, hits] = match;
    const statements = Number(count);
    const previous = blocks.get(location);
    if (previous && previous.statements !== statements) throw Error('Contradictory Go coverage record');
    blocks.set(location, { statements, covered: previous?.covered || Number(hits) > 0 });
  }
  for (const { statements, covered } of blocks.values()) {
    total += statements;
    if (covered) hit += statements;
  }
  metrics.push(['Go · statements', pct(hit, total), hit + '/' + total]);
} else metrics.push(['Go · statements', 'N/A', 'No profile produced']);
const lcov = 'out/coverage/lcov.info';
if (existsSync(lcov)) {
  const lines = new Map(); let file;
  for (const entry of read(lcov).split(/\r?\n/)) {
    if (entry.startsWith('SF:')) file = entry.slice(3);
    if (!entry.startsWith('DA:')) continue;
    const match = /^DA:(\d+),(\d+)(?:,.*)?$/.exec(entry);
    if (!file || !match) throw Error('Malformed LCOV record');
    const key = file + ':' + match[1];
    lines.set(key, (lines.get(key) || false) || Number(match[2]) > 0);
  }
  const hit = [...lines.values()].filter(Boolean).length;
  metrics.push(['TS · lines', pct(hit, lines.size), hit + '/' + lines.size]);
} else metrics.push(['TS · lines', 'N/A', 'No LCOV produced']);
console.log('## PR test evidence\n\n| Product coverage | Measured | Evidence |\n|---|---:|---|');
for (const row of metrics) console.log('| ' + row.join(' | ') + ' |');
if (process.argv.includes('--coverage-only')) process.exit(0);
const results = 'out/allure-results';
const rows = existsSync(results) ? readdirSync(results).filter(f => f.endsWith('-result.json')).map(f => JSON.parse(read(results+'/'+f))) : [];
const outcomes = rows.reduce((a,r) => { a[r.status] = (a[r.status] || 0) + 1; return a; }, {});
console.log('\n**Browser reporting fixture** (not product coverage): ' + (rows.length ? Object.entries(outcomes).map(([k,v])=>v+' '+k).join(', ') : 'no result produced') + '.');
for (const row of rows.filter(r => ['failed','broken'].includes(r.status))) {
  // Static test name only. Full assertion / screenshot / trace live in Allure, not in the PR body.
  console.log('- ' + row.name.replace(/[\r\n]/g, ' '));
}
