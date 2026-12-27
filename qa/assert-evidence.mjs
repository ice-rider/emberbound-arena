import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';

const results = 'out/allure-results';
const rows = readdirSync(results).filter(f => f.endsWith('-result.json')).map(f => JSON.parse(readFileSync(join(results,f),'utf8')));
const cases = rows.map(r => r.labels?.find(l=>l.name==='parentSuite')?.value).sort();
if (cases.join(',') !== 'desktop,portrait') throw Error('Expected exactly one desktop and one portrait Allure case; got '+JSON.stringify(cases));
for (const row of rows) {
  if (!row.name || !['passed','failed','broken'].includes(row.status)) throw Error('Missing or skipped fixture test');
  if (row.status !== 'passed' && !row.statusDetails?.message) throw Error('Missing failure diagnostic: '+row.name);
}
const html = 'out/report/index.html';
if (!statSync(html).isFile() || !statSync(html).size) throw Error('Missing offline Allure HTML');
console.log('Verified both fixture results and non-empty offline Allure HTML.');
