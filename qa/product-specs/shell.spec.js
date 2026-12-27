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
test('production shell: accessible document and mobile layout', async ({page},info) => {
  await page.context().route('**/*', route =>
    new URL(route.request().url()).origin === 'http://127.0.0.1:4189' ? route.continue() : route.abort());
  const response = await page.goto('/');
  expect(response?.status()).toBe(200);
  await expect(page.getByRole('main')).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  const {violations} = await new AxeBuilder({page}).withTags(['wcag2a','wcag2aa','wcag21a','wcag21aa']).analyze();
  // Only rule IDs/counts, not arbitrary DOM HTML, are persisted.
  await info.attach('axe-summary', { body: JSON.stringify(violations.map(v=>({id:v.id,impact:v.impact,count:v.nodes.length}))), contentType:'application/json' });
  expect(violations.filter(v=>['serious','critical'].includes(v.impact)).map(v=>v.id)).toEqual([]);
});
test('production build fits the lightweight JS budget', async ({},info) => {
  const files = jsFiles(new URL('../../frontend/dist/', import.meta.url).pathname);
  expect(files.length).toBeGreaterThan(0);
  const bytes = files.reduce((total,file)=>total+gzipSync(readFileSync(file),{level:9}).length,0);
  await info.attach('asset-budget',{body:JSON.stringify({gzipBytes:bytes, files:files.length, limitBytes:256000}),contentType:'application/json'});
  expect(bytes, 'All emitted JS chunks, including lazy chunks (gzip level 9)').toBeLessThanOrEqual(256000);
});
