import { existsSync, readFileSync, appendFileSync } from 'node:fs';
const strict = existsSync('.github/product-ci.required');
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
