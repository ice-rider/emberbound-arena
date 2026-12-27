import { readFile } from 'node:fs/promises';
import { test, expect } from '@playwright/test';

test('reporting fixture: selecting and deselecting a hero updates the visible count', async ({ page }) => {
  // All browser content is a checked-in synthetic fixture. No sessions, account data or network traffic.
  await page.context().route('**/*', route => route.abort());
  await page.setContent(await readFile(new URL('../fixtures/formation.html', import.meta.url), 'utf8'));
  const hero = page.getByRole('button', { name: 'Ember scout' });
  const count = page.getByRole('status');
  await test.step('Select the hero', async () => {
    await hero.click();
    await expect(hero).toHaveAttribute('aria-pressed', 'true');
    await expect(count).toHaveText('1 selected');
  });
  await test.step('Deselect the hero', async () => {
    await hero.click();
    await expect(count).toHaveText('0 selected');
  });
});
