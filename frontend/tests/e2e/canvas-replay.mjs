/**
 * Isolated renderer acceptance, deliberately separate from live API acceptance.
 * Usage: node frontend/tests/e2e/canvas-replay.mjs http://127.0.0.1:4197 /tmp/replay-evidence
 * Start the normal production static server with the real ART-07 assets first.
 */
import { mkdir, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import { createRequire } from "node:module";
import path from "node:path";
const require = createRequire(
  new URL("../../../qa/package.json", import.meta.url),
);
const { chromium } = require("@playwright/test");
const [baseURL, out] = process.argv.slice(2);
if (!baseURL || !out)
  throw Error("pass a running frontend URL and an evidence directory");
await mkdir(out, { recursive: true });
const browser = await chromium.launch({
  executablePath: process.env.QA_CHROMIUM || undefined,
});
try {
  for (const [name, width, height] of [
    ["portrait", 360, 800],
    ["desktop", 1366, 768],
  ]) {
    const page = await browser.newPage({
      viewport: { width, height },
      baseURL,
    });
    const errors = [];
    page.on("pageerror", (e) => errors.push(String(e)));
    await page.clock.install({ time: new Date("2026-01-01T12:00:00Z") });
    await page.clock.pauseAt(new Date("2026-01-01T12:00:01Z"));
    await page.goto("/battle-lab.html");
    await page.locator("canvas").waitFor();
    await page.clock.runFor(17);
    const control = (s) => page.locator('[data-do="' + s + '"]');
    const capture = async (tag) =>
      page.screenshot({ path: path.join(out, name + "-" + tag + ".png") });
    const snap = async () => ({
      clock: await page.locator("output").innerText(),
      allies: await page.locator('[data-army="attacker"]').innerText(),
      enemies: await page.locator('[data-army="defender"]').innerText(),
      result: await page.locator("strong").innerText(),
    });
    const inspect = async (n) => {
      await page.locator("canvas").focus();
      await page.keyboard.press("Escape");
      for (let i = 0; i <= n; i++) await page.keyboard.press("ArrowRight");
      return page.locator(".eb-inspect").innerText();
    };
    const recorded = { initial: await snap() };
    assert.match(recorded.initial.allies, /5/);
    assert.match(recorded.initial.enemies, /5/);
    const unitBefore = await inspect(0);
    assert.match(unitBefore, /110\/110/);
    await page.keyboard.press("Escape");
    await capture("t0");
    await page.clock.runFor(5030);
    recorded.five = await snap();
    assert.match(recorded.five.clock, /0:05/);
    await capture("t5");
    await page.clock.runFor(175);
    await capture("action");
    const after = await inspect(0);
    assert.notEqual(after, unitBefore);
    assert.match(after, /энергия [1-9]/);
    await page.keyboard.press("Escape");
    await control("pause").dispatchEvent("click");
    const frozen = await snap();
    await page.clock.runFor(1900);
    assert.deepEqual(await snap(), frozen);
    await page.setViewportSize({ width: width - 8, height: height - 16 });
    await page.clock.runFor(32);
    assert.deepEqual(await snap(), frozen);
    await page.setViewportSize({ width, height });
    await control("pause").dispatchEvent("click");
    await page.clock.runFor(3500);
    recorded.final = await snap();
    assert.match(recorded.final.enemies, /4/);
    assert.match(recorded.final.result, /Ничья/);
    const finalDetail = await inspect(5);
    assert.match(finalDetail, /HP 0\/110/);
    await page.keyboard.press("Escape");
    await capture("final");
    await control("restart").dispatchEvent("click");
    await control("speed").dispatchEvent("click");
    await page.clock.runFor(4300);
    assert.deepEqual(await snap(), recorded.final);
    assert.equal(await inspect(5), finalDetail);
    assert(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    );
    assert.deepEqual(errors, []);
    await writeFile(
      path.join(out, name + "-observations.json"),
      JSON.stringify({ ...recorded, unitBefore, after, finalDetail }, null, 2),
    );
    await page.close();
  }
} finally {
  await browser.close();
}
