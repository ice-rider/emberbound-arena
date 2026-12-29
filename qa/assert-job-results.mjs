import { pathToFileURL } from 'node:url';
export const browserParts = ["browser_api","browser_campaign","browser_wave2","browser_collection","browser_battles"];
export const mandatoryJobs = ['readiness','go','typescript','storage','contracts',...browserParts,'browser','wave2gate'];
function assertExpected(results, expected) {
  // Any additional declared dependency also has to succeed; keep the explicit
  // list so a missing mandatory needs edge cannot be hidden by that rule.
  const keys = new Set([...expected,...Object.keys(results ?? {})]);
  const bad = [...keys].filter(key => results?.[key]?.result !== 'success');
  if (bad.length) throw Error('Mandatory CI job did not succeed: '+bad.map(k=>k+'='+String(results?.[k]?.result)).join(', '));
}
export function assertJobResults(results) { assertExpected(results, mandatoryJobs); }
export function assertBrowserParts(results) { assertExpected(results, browserParts); }
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const assertResults = process.argv[2] === '--browser-parts' ? assertBrowserParts : assertJobResults;
  assertResults(JSON.parse(process.env.RESULTS));
}
