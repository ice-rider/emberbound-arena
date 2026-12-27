import { rmSync } from 'node:fs';

// Allure appends to existing results, which would otherwise double-count local reruns.
const prefix = process.argv[2] === 'product' ? 'product-' : '';
for (const suffix of ['allure-results', 'report','playwright']) {
  rmSync(new URL('./out/' + prefix + suffix, import.meta.url), { recursive: true, force: true });
}
