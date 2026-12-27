import { existsSync, readFileSync, appendFileSync } from 'node:fs';
import { execFileSync } from 'node:child_process';

const marker = '.github/product-ci.required';
const currentMarker = existsSync(marker);
const base = process.env.QA_BASE_SHA;
let baseMarker = false;
if (process.env.GITHUB_EVENT_NAME === 'pull_request' && !base) throw Error('Pull request base SHA unavailable');
if (base) {
  if (!/^[a-f0-9]{40,64}$/.test(base)) throw Error('Invalid base commit');
  // Resolving the commit separately distinguishes a missing checkout from an absent path.
  execFileSync('git', ['cat-file','-e',base+'^{commit}']);
  baseMarker = Boolean(execFileSync('git',['ls-tree','--name-only',base,'--',marker],{encoding:'utf8'}).trim());
}
if (baseMarker && !currentMarker) throw Error('Cannot remove active product CI marker in a normal PR');
const strict = baseMarker || currentMarker;
const go = existsSync('backend/go.mod');
const manifest = 'frontend/package.json';
const scripts = existsSync(manifest) ? JSON.parse(readFileSync(manifest, 'utf8')).scripts || {} : {};
const required = ['format:check', 'lint', 'lint:fsd', 'typecheck', 'test:coverage', 'build', 'test:e2e'];
const missing = required.filter(name => !scripts[name]);
if (!existsSync('frontend/package-lock.json')) missing.push('frontend/package-lock.json');
if (process.env.GITHUB_OUTPUT) appendFileSync(process.env.GITHUB_OUTPUT, 'go='+go+'\nts='+(missing.length===0)+'\n');
const lines = [
  '## Product CI readiness',
  'Go: ' + (go ? 'enabled' : 'NOT ACTIVE: no backend/go.mod'),
  'TS: ' + (!missing.length ? 'enabled' : 'NOT ACTIVE; missing: ' + missing.join(', ')),
  'Full-pipeline gate (#16): ' + (strict ? 'enforced' : 'not yet activated; absence is not a pass'),
];
console.log(lines.join('\n'));
if (process.env.GITHUB_STEP_SUMMARY) appendFileSync(process.env.GITHUB_STEP_SUMMARY, lines.join('\n\n')+'\n');
if (strict && (!go || missing.length)) process.exitCode = 1;
