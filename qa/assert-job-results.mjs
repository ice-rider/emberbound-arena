import { pathToFileURL } from 'node:url';
export function assertJobResults(results) {
  const expected = ['readiness','go','typescript','storage','contracts','browser'];
  const bad = expected.filter(key => results[key]?.result !== 'success');
  if (bad.length) throw Error('Mandatory CI job did not succeed: '+bad.map(k=>k+'='+String(results[k]?.result)).join(', '));
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) assertJobResults(JSON.parse(process.env.RESULTS));
