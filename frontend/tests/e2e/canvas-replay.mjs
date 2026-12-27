/** Browser acceptance over the canonical, real Go battle.v2 recording.
 * Run after production build: node frontend/tests/e2e/canvas-replay.mjs http://127.0.0.1:4197 /tmp/replay-evidence
 * This temporary HTML route exists only inside Playwright. No fixtures ship with the game.
 */
import { createRequire } from "node:module";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import path from "node:path";
const require = createRequire(
  new URL("../../../qa/package.json", import.meta.url),
);
const { chromium } = require("@playwright/test");
const [baseURL, out] = process.argv.slice(2);
if (!baseURL || !out)
  throw Error("pass a running frontend URL and an evidence directory");
await mkdir(out, { recursive: true });
const result = JSON.parse(
  await readFile(
    new URL(
      "../../../contracts/battle/v2/examples/result.json",
      import.meta.url,
    ),
    "utf8",
  ),
);
const heroNames = Object.fromEntries(
  JSON.parse(
    await readFile(
      new URL("../../../content/catalog/v1/roster.json", import.meta.url),
      "utf8",
    ),
  ).heroes.map((h) => [h.heroId, h.name]),
);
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
    await page.route("**/__local-v2-check", (route) =>
      route.fulfill({
        contentType: "text/html",
        body: "<!doctype html><html lang='ru'><head><meta charset='utf-8'><meta name='viewport' content='width=device-width, initial-scale=1'><title>Local QA</title><link rel='stylesheet' href='/battlefield.css'><style>html,body{margin:0}</style></head><body><main id='field'></main></body></html>",
      }),
    );
    await page.goto("/__local-v2-check");
    await page.evaluate(
      async ({ result, heroNames }) => {
        const mod = await import("/widgets/battlefield/index.js");
        window.view = await mod.mountBattlefield(
          document.getElementById("field"),
          result,
          new URL("/art/battle/v1/", location.href),
          { fixture: true, heroNames },
        );
      },
      { result, heroNames },
    );
    const snapshot = () =>
      page.evaluate(() => {
        const r = window.view.replay;
        return {
          time: r.time,
          cursor: r.cursor,
          outcome: r.outcome ?? null,
          fighters: [...r.units].map(([id, f]) => ({
            id,
            hp: f.hp,
            energy: f.energy,
            position: f.position,
            visual: r.displayPosition(id),
            effects: { ...r.effects.get(id) },
          })),
          defeated: [...r.defeated],
        };
      });
    const snap = async (tag) => {
      const s = await snapshot();
      await page.screenshot({
        path: path.join(out, name + "-" + tag + ".png"),
      });
      return s;
    };
    await page.clock.runFor(17);
    const first = await snap("t0");
    assert.equal(first.fighters.length, 10);
    await page.clock.runFor(5010);
    const five = await snap("t5");
    assert.equal(five.time >= 5000, true);
    assert.notDeepEqual(
      first.fighters.map((f) => f.position),
      five.fighters.map((f) => f.position),
    );
    assert(
      five.fighters.some(
        (f) =>
          f.hp < result.initialFighters.find((x) => x.fighterId === f.id).hp,
      ),
    );
    const timeTo = async (ms) => {
      let now = (await snapshot()).time;
      if (ms > now) await page.clock.runFor(ms - now + 17);
    };
    const marker = (effect, start) =>
      result.events
        .filter(
          (e) =>
            e.kind === "effect_applied" &&
            e.effect === effect &&
            e.tick * result.tickMs > start,
        )
        .find((e) => {
          const end = result.events.find(
            (x) =>
              x.kind === "effect_ended" &&
              x.target === e.target &&
              x.effect === effect &&
              x.seq > e.seq,
          );
          return end && (end.tick - e.tick) * result.tickMs >= 70;
        });
    const shieldMarker = marker("shield", five.time);
    assert(shieldMarker, "canonical battle must contain an observable shield");
    await timeTo(shieldMarker.tick * result.tickMs + 4);
    const shield = await snap("shield");
    assert(
      shield.fighters.some(
        (f) => f.id === shieldMarker.target && f.effects.shield > 0,
      ),
    );
    const controlMarker = marker("control", shield.time);
    assert(
      controlMarker,
      "canonical battle must contain an observable control interval",
    );
    await timeTo(controlMarker.tick * result.tickMs + 4);
    const control = await snap("control");
    assert(
      control.fighters.some(
        (f) => f.id === controlMarker.target && f.effects.control === 1,
      ),
    );
    await page.locator('[data-do="pause"]').dispatchEvent("click");
    const frozen = await snapshot();
    await page.clock.runFor(2000);
    assert.deepEqual(await snapshot(), frozen);
    await page.setViewportSize({ width: width - 8, height: height - 16 });
    await page.clock.runFor(32);
    assert.deepEqual(await snapshot(), frozen);
    await page.setViewportSize({ width, height });
    await page.locator('[data-do="pause"]').dispatchEvent("click");
    await timeTo(result.endTick * result.tickMs + 32);
    const final = await snap("final");
    assert.equal(final.outcome, result.outcome);
    assert.deepEqual(
      final.defeated,
      result.events.filter((e) => e.kind === "defeat").map((e) => e.target),
    );
    assert(final.fighters.every((f) => Object.keys(f.effects).length === 0));
    await page.locator('[data-do="restart"]').dispatchEvent("click");
    await page.locator('[data-do="speed"]').dispatchEvent("click");
    await page.clock.runFor((result.endTick * result.tickMs) / 2 + 80);
    assert.deepEqual(await snapshot(), final);
    assert(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    );
    assert.deepEqual(errors, []);
    await writeFile(
      path.join(out, name + "-observations.json"),
      JSON.stringify({ first, five, shield, control, final }, null, 2),
    );
    await page.close();
    console.log(
      name +
        " PASS: real Go output, shield, control, motion, state invariant, t=0/5/final",
    );
  }
} finally {
  await browser.close();
}
