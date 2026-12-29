import AxeBuilder from "@axe-core/playwright";
import { test, expect } from "@playwright/test";
import { readFileSync } from "node:fs";
import { inspectSpritePaint } from "../battle-acceptance/observe.mjs";
const json = (p) =>
  JSON.parse(readFileSync(new URL("../../" + p, import.meta.url), "utf8"));
const starter = json("content/catalog/v1/roster.json").heroes;
const extras = [
  ...json("content/acquisition/v1/pool.json").recruits,
  ...json("content/catalog/wave2/v1/extension.json").heroes,
];
const names = new Map([...starter, ...extras].map((h) => [h.heroId, h.name]));
const byId = new Map();
for (const pack of ["v1", "shoal-v1", "vault-v1", "frontier-v1"]) {
  const m = json("art/battle/" + pack + "/manifest.json");
  for (const [id, s] of Object.entries(m.heroes))
    byId.set(id, { pack, row: s.row });
}
const endpoint = "/api/v1/battles/wave2/simulate",
  path = (url) => new URL(url).pathname;
test("real expanded training: all20 heroes in two played encounters, native rewards unchanged", async ({
  page,
}, info) => {
  const logs = [],
    posts = [],
    errors = [];
  page.on("request", (r) => {
    logs.push(path(r.url()));
    if (r.method() === "POST" && path(r.url()) === endpoint)
      posts.push(r.postDataJSON());
  });
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto("/");
  await expect(page.locator(".exp-wallet")).toHaveText("Кошелёк: 0 мон.");
  await expect(page.locator(".exp-count")).toHaveText("10");
  const profile = (await (await page.request.get("/api/v1/profile")).json()).id;
  expect(profile).toMatch(/^[a-f0-9-]{36}$/);
  expect(
    logs.some((p) => /vault-v1|frontier-v1|wave2\.json|wave2\.css/.test(p)),
  ).toBe(false);
  const grab = async (p) =>
    await (
      await page.request.get("/api/v1/" + p, {
        headers: { "X-Expected-Profile": profile },
      })
    ).json();
  const originalMap = await grab("campaign");
  const originalWallet = await grab("profile/wallet");
  await page.getByRole("link", { name: "Учения", exact: true }).click();
  await page.getByRole("link", { name: "Учебный плац: 20 героев" }).click();
  await expect(
    page.getByRole("heading", { name: "Двадцать героев" }),
  ).toBeVisible();
  await expect(
    page.getByText("Коллекция и прогресс не изменяются.", { exact: false }),
  ).toBeVisible();
  expect(logs.some((p) => /vault-v1|frontier-v1/.test(p))).toBe(false);
  const select = async (team, i, id) => {
    const slot = page.locator(`[data-team="${team}"][data-slot="${i}"]`);
    if ((await slot.getAttribute("data-hero")) === id) return;
    await slot.click();
    await page.locator(`[data-pack="${byId.get(id).pack}"]`).click();
    await page.locator(`.w2-roster [data-hero="${id}"]`).click();
    await expect(slot).toHaveAttribute("data-hero", id);
  };
  const snapshots = [];
  for (const [round, heroes] of [
    [1, starter],
    [2, extras],
  ]) {
    for (const [i, h] of heroes.entries())
      await select(i < 5 ? "attackers" : "defenders", i % 5, h.heroId);
    await expect(page.locator(".w2-start")).toBeVisible();
    const nav = await page.locator("nav").boundingBox(),
      start = await page.locator(".w2-start").boundingBox();
    expect(start.y + start.height).toBeLessThanOrEqual(
      page.viewportSize().height,
    );
    expect(nav.y + nav.height).toBeLessThanOrEqual(
      page.viewportSize().height + 1,
    );
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth),
    ).toBe(page.viewportSize().width);
    await info.attach("formation-" + round, {
      body: await page.screenshot(),
      contentType: "image/png",
    });
    const preBattle = logs.length;
    const resultPromise = page.waitForResponse(
      (r) => path(r.url()) === endpoint && r.status() === 200,
    );
    await page.locator(".w2-start").click();
    const result = await (await resultPromise).json();
    expect(result.catalogVersion).toBe("roster.v1-shoal.v1-wave2.v1");
    expect(result.initialFighters.map((h) => h.heroId).sort()).toEqual(
      heroes.map((h) => h.heroId).sort(),
    );
    expect(result.events.length).toBeGreaterThan(0);
    await expect(page.locator(".eb-arena canvas")).toBeVisible();
    const duringBattle = logs
      .slice(preBattle)
      .filter((p) => p.startsWith("/art/battle/"));
    const unexpected =
      round === 1
        ? /\/(shoal-v1|vault-v1|frontier-v1)\//
        : /\/v1\/(heroes|portraits)\.webp$/;
    expect(duringBattle.some((p) => unexpected.test(p))).toBe(false);
    const rendered = await inspectSpritePaint(page);
    expect(rendered).toHaveLength(10);
    expect(rendered.every((x) => x.visible)).toBe(true);
    expect(rendered.map((x) => x.pack + ":" + x.row).sort()).toEqual(
      heroes
        .map((h) => {
          const p = byId.get(h.heroId);
          return p.pack + ":" + p.row;
        })
        .sort(),
    );
    for (const h of heroes.slice(0, 5))
      await expect(page.locator(".eb-party")).toContainText(
        names.get(h.heroId),
      );
    await info.attach("actual-combat-" + round, {
      body: await page.screenshot(),
      contentType: "image/png",
    });
    await page.locator('[data-do="speed"]').click();
    const end = page.getByRole("dialog", { name: "Итог боя" });
    await expect(end).toBeVisible({
      timeout: Math.ceil((result.endTick * result.tickMs) / 2 + 12000),
    });
    await info.attach("actual-result-" + round, {
      body: await page.screenshot(),
      contentType: "image/png",
    });
    expect(await end.textContent()).not.toContain("Первая победа:");
    snapshots.push({
      round,
      battleId: result.battleId,
      heroes: result.initialFighters.map((h) => h.heroId),
      events: result.events.length,
      endTick: result.endTick,
      outcome: result.outcome,
    });
    if (round === 1) {
      const before = logs.length;
      await end.getByRole("button", { name: "Повтор", exact: true }).click();
      await expect(page.locator(".eb-arena canvas")).toBeVisible();
      expect(posts).toHaveLength(1);
      expect(logs.slice(before).some((p) => p.startsWith("/art/battle/"))).toBe(
        false,
      );
      expect(logs.some((p) => /vault-v1|frontier-v1|hero-detail/.test(p))).toBe(
        false,
      );
      await page.getByRole("link", { name: "Состав", exact: true }).click();
      await expect(
        page.getByRole("heading", { name: "Двадцать героев" }),
      ).toBeVisible();
    } else {
      const start = logs.length;
      await end.getByRole("button", { name: "Повтор", exact: true }).click();
      await expect(page.locator(".eb-arena canvas")).toBeVisible();
      expect(logs.slice(start).some((p) => p.startsWith("/art/battle/"))).toBe(
        false,
      );
      expect(posts).toHaveLength(2);
      await page.getByRole("link", { name: "Состав", exact: true }).click();
    }
  }
  expect(posts).toHaveLength(2);
  expect(logs.some((p) => p.includes("/hero-detail/"))).toBe(false);
  expect(await grab("campaign")).toEqual(originalMap);
  expect(await grab("profile/wallet")).toEqual(originalWallet);
  expect(errors).toEqual([]);
  await info.attach("network-and-real-battles", {
    body: JSON.stringify({
      snapshots,
      posts,
      artRequests: logs.filter((p) => p.startsWith("/art/battle/")),
      unchangedNative: true,
    }),
    contentType: "application/json",
  });
});

test("every training roster card has the visible accessible name and selection state", async ({
  page,
}, info) => {
  await page.goto("/?mode=wave2#formation");
  await expect(
    page.getByRole("heading", { name: "Двадцать героев" }),
  ).toBeVisible();
  const checked = [];
  for (const pack of ["v1", "shoal-v1", "vault-v1", "frontier-v1"]) {
    const heroes = [...starter, ...extras].filter(
      (h) => byId.get(h.heroId).pack === pack,
    );
    await page.locator(`[data-pack="${pack}"]`).click();
    await expect(page.locator(".w2-roster [data-hero]")).toHaveCount(
      heroes.length,
    );
    for (const [i, h] of heroes.entries()) {
      const card = page.locator(`.w2-roster [data-hero="${h.heroId}"]`);
      // Native label-in-name: the exact name and skill shown in the card, in order.
      await expect(card).toHaveAccessibleName(
        h.name + " " + h.signature.display,
      );
      await page
        .locator(`[data-team="attackers"][data-slot="${i % 5}"]`)
        .click();
      await card.click();
      await expect(card).toHaveAttribute("aria-pressed", "true");
      await expect(
        page.locator(`[data-team="attackers"][data-slot="${i % 5}"]`),
      ).toHaveAttribute("data-hero", h.heroId);
      checked.push(h.heroId);
    }
    const audit = await new AxeBuilder({ page })
      .include(".wave2")
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
      .analyze();
    expect(
      audit.violations.map((v) => ({
        id: v.id,
        nodes: v.nodes.map((n) => n.target),
      })),
    ).toEqual([]);
  }
  expect(checked.sort()).toEqual([...names.keys()].sort());
  await info.attach("all20-scoped-axe", {
    contentType: "application/json",
    body: JSON.stringify({
      checked,
      viewport: page.viewportSize(),
      violations: [],
    }),
  });
});
