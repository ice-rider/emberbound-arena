import { registerNavigationJourney } from '../../frontend/tests/e2e/navigation.mjs';
import { test, expect } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { gzipSync } from 'node:zlib';
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';

function jsFiles(dir) {
  return readdirSync(dir, { withFileTypes:true }).flatMap(entry => {
    const file = join(dir,entry.name);
    if (entry.isDirectory()) return jsFiles(file);
    return /\.(m?js)$/.test(file) ? [file] : [];
  });
}
registerNavigationJourney({ test, expect, AxeBuilder });
test('production build fits the lightweight JS budget', async ({},info) => {
  const files = jsFiles(new URL('../../frontend/dist/', import.meta.url).pathname);
  expect(files.length).toBeGreaterThan(0);
  const bytes = files.reduce((total,file)=>total+gzipSync(readFileSync(file),{level:9}).length,0);
  await info.attach('asset-budget',{body:JSON.stringify({gzipBytes:bytes, files:files.length, limitBytes:256000}),contentType:'application/json'});
  expect(bytes, 'All emitted JS chunks, including lazy chunks (gzip level 9)').toBeLessThanOrEqual(256000);
});
