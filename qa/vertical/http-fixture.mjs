import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { createInterface } from 'node:readline';
import { fileURLToPath } from 'node:url';
import { test as base, expect } from '@playwright/test';

const binary = fileURLToPath(new URL('../out/bin/battle-acceptance', import.meta.url));
const catalog = fileURLToPath(new URL('../../content/catalog/v1/roster.json', import.meta.url));
export {expect};
export const test = base.extend({
  endpoint: async ({}, use) => {
    const child = spawn(binary, [catalog], {stdio:['pipe','pipe','inherit']});
    const lines = createInterface({input:child.stdout});
    const exited = once(child, 'close');
    try {
      const first = await Promise.race([
        once(lines, 'line').then(([line])=>line),
        exited.then(([code])=>{ throw Error('acceptance server exited before startup: '+code); }),
      ]);
      if (!/^http:\/\/127\.0\.0\.1:[1-9]\d*$/.test(first)) throw Error('expected an ephemeral loopback listener');
      await use(first + '/api/v1/battles/simulate');
    } finally {
      lines.close();
      child.stdin.end();
      const [code] = await exited;
      if (code !== 0) throw Error('acceptance server exited with code '+code);
    }
  },
});
