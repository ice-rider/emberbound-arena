import { rmSync } from 'node:fs';

// Allure appends to existing results, which would otherwise double-count local reruns.
for (const name of ['allure-results', 'report']) {
  rmSync(new URL('./out/' + name, import.meta.url), { recursive: true, force: true });
}
