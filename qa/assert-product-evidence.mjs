import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, basename } from 'node:path';
import { pathToFileURL } from 'node:url';

const journey = 'camp, battle and formation round trip';
const budget = 'production build fits the lightweight JS budget';
const projects = ['portrait', 'desktop'];

// Verify the actual Playwright/Allure attachment, not just a similarly named
// file in another project's output or a leftover ZIP from a previous run.
export function assertProductEvidence(root = 'out') {
  const dir = join(root, 'product-allure-results');
  const results = readdirSync(dir).filter(n => n.endsWith('-result.json'))
    .map(n => JSON.parse(readFileSync(join(dir, n), 'utf8')));
  for (const project of projects) {
    for (const name of [journey, budget]) {
      const match = results.filter(r => r.name === name && r.labels?.some(l => l.name === 'parentSuite' && l.value === project));
      if (match.length !== 1) throw Error('Expected one ' + project + ' result for ' + name);
      const row = match[0];
      if (!['passed', 'broken', 'failed'].includes(row.status)) throw Error('Skipped/missing result: '+name);
      if (row.status !== 'passed' && !row.statusDetails?.message) throw Error('Missing failure diagnostic: '+name);
      if (name !== journey) continue;
      const allAttachments = s => [...(s.attachments ?? []), ...(s.steps ?? []).flatMap(allAttachments)];
      const list = allAttachments(row);
      const attachment = list.find(a => a.name === 'trace' || a.name === 'trace.zip');
      if (!attachment || basename(attachment.source) !== attachment.source) throw Error('Missing product trace: '+project);
      const raw = readFileSync(join(dir,attachment.source));
      if (raw.readUInt32LE(0)!==0x04034b50) throw Error('Invalid product trace ZIP: '+project);
      if (row.status === 'passed') {
        for (const screen of ['camp','battle','formation']) {
          if (!list.some(a => a.name === screen+'-screen' && a.type === 'image/png')) throw Error('Missing '+screen+' screenshot');
          if (!list.some(a => a.name === screen+'-audit' && a.type === 'application/json')) throw Error('Missing '+screen+' audit');
        }
      }
    }
  }
  if (!statSync(join(root, 'product-report', 'index.html')).size) throw Error('Missing product offline report');
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  assertProductEvidence();
  console.log('Verified both real product journeys, screenshots, traces, bundle budgets and offline Allure HTML.');
}
