import { readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';

// The original compatibility archive contains these fourteen independently
// generated Allure report/result groups. Optional PNGs and traces also retain
// their original paths; the suite-specific evidence guards validate them.
export const browserEvidenceGroups = [
  ['inventory-report', 'inventory-allure-results'],
  ['collection-audit-report', 'collection-audit-allure-results'],
  ['practice-report', 'practice-allure-results'],
  ['guest-report', 'guest-allure-results'],
  ['daily-report', 'daily-allure-results'],
  ['campaign-ui-report', 'campaign-ui-allure-results'],
  ['wave2-ui-report', 'wave2-ui-allure-results'],
  ['collection-audit-ui-report', 'collection-audit-ui-allure-results'],
  ['upgrade-report', 'upgrade-allure-results'],
  ['equipment-ui-report', 'equipment-allure-results'],
  ['collection-report', 'collection-allure-results'],
  ['report', 'allure-results'],
  ['product-report', 'product-allure-results'],
  ['battle-report', 'battle-allure-results'],
];

function nonemptyFile(path) {
  const entry = statSync(path, { throwIfNoEntry: false });
  return entry?.isFile() && entry.size > 0;
}

export function assertBrowserEvidence(root) {
  for (const [report, raw] of browserEvidenceGroups) {
    if (!nonemptyFile(join(root, report, 'index.html'))) {
      throw Error('Missing complete browser report: ' + report);
    }
    const resultsPath = join(root, raw);
    const entry = statSync(resultsPath, { throwIfNoEntry: false });
    if (!entry?.isDirectory() || !readdirSync(resultsPath).some(file =>
      file.endsWith('-result.json') && nonemptyFile(join(resultsPath, file)))) {
      throw Error('Missing browser raw results: ' + raw);
    }
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  assertBrowserEvidence(process.argv[2]);
}
