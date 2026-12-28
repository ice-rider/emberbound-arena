import { rmSync } from 'node:fs';

// Allure appends to existing results, which would otherwise double-count local reruns.
const mode = process.argv[2];
if (mode !== undefined && !['product', 'battle', 'daily'].includes(mode)) throw Error('Unknown report kind');
const prefix = mode ? mode + '-' : '';
for (const suffix of ['allure-results', 'report','playwright']) {
  rmSync(new URL('./out/' + prefix + suffix, import.meta.url), { recursive: true, force: true });
}
