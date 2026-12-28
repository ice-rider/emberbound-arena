import { test, expect } from "@playwright/test";
import { readFileSync } from "node:fs";
import { inspectSpritePaint, measureLiveFrames } from "./observe.mjs";

const catalog = JSON.parse(
  readFileSync(
    new URL("../../content/catalog/v1/roster.json", import.meta.url),
  ),
);
const getEncounter = (id) =>
  catalog.encounters.find((e) => e.encounterId === id);
const attach = (info, name, data) =>
  info.attach(name, {
    contentType: "application/json",
    body: JSON.stringify(data, null, 2),
  });
const screenshot = async (page, info, name) =>
  info.attach(name, {
    contentType: "image/png",
    body: await page.screenshot(),
  });
const pathOf = (url) => new URL(url).pathname;
const endpoint = "/api/v1/battles/simulate";
function observeRequests(page) {
  const posts = [],
    errors = [];
  page.on("request", (req) => {
    if (req.method() === "POST" && pathOf(req.url()) === endpoint)
      posts.push(req.postDataJSON());
  });
  page.on("pageerror", (error) => errors.push(String(error)));
  return { posts, errors };
}
async function press(locator, mobile) {
  if (mobile) await locator.tap();
  else await locator.click();
}
async function openFormation(page, id) {
  await page.goto("/?mode=training#formation");
  await page.getByLabel("Столкновение", { exact: true }).selectOption(id);
  await expect(page.locator(".muster-slots [data-slot]")).toHaveCount(5);
}
async function submit(page, info, id, formation, tag, mobile) {
  const expectResponse = page.waitForResponse(
    (r) => r.request().method() === "POST" && pathOf(r.url()) === endpoint,
  );
  await press(page.getByRole("button", { name: /В бой/ }), mobile);
  const response = await expectResponse;
  expect(response.status()).toBe(200);
  expect(response.request().postDataJSON()).toEqual({
    encounterId: id,
    formation,
  });
  const result = await response.json();
  expect(result.contractVersion).toBe("battle.v2");
  expect(result.initialFighters).toHaveLength(10);
  expect(new Set(result.initialFighters.map((f) => f.fighterId)).size).toBe(10);
  const screen = page.locator(".eb-arena");
  await expect(screen.locator("canvas")).toBeVisible();
  await expect(screen.locator(".eb-kicker")).not.toContainText(/ТЕСТОВАЯ/);
  const manifest = await (
    await page.request.get("/art/battle/v1/manifest.json")
  ).json();
  const draws = await inspectSpritePaint(page);
  expect(draws).toHaveLength(10);
  expect(draws.every((d) => d.visible && d.width >= 20 && d.height >= 20)).toBe(
    true,
  );
  expect(draws.map((d) => d.row).sort((a, b) => a - b)).toEqual(
    result.initialFighters
      .map((f) => manifest.heroes[f.heroId].row)
      .sort((a, b) => a - b),
  );
  expect(new Set(draws.map((d) => d.x + ":" + d.y)).size).toBe(10);
  await attach(info, tag + "-receipt", {
    battleId: result.battleId,
    encounterId: id,
    formation,
    events: result.events.length,
    endTick: result.endTick,
    outcome: result.outcome,
    draws,
  });
  await expect(screen.locator(".eb-transport output")).toContainText(
    /0:0[1-8]/,
  );
  await screenshot(page, info, tag + "-field");
  return result;
}
const outcomeCopy = {
  attacker_win: /Победа/i,
  defender_win: /Поражение|Отряд отступил/i,
  draw: /Ничья/i,
};
async function finish(page, result, mobile) {
  const speed = page.locator("[data-do=speed]");
  if ((await speed.textContent()) !== "2×") await press(speed, mobile);
  await expect(
    page
      .getByRole("dialog", { name: "Итог боя" })
      .getByRole("heading", { name: outcomeCopy[result.outcome] }),
  ).toBeVisible({ timeout: (result.endTick * result.tickMs) / 2 + 12_000 });
}
async function reorder(page, lineup, mobile) {
  for (const { slot, heroId } of lineup) {
    const target = page.locator(`.muster-slots [data-slot="${slot - 1}"]`);
    if ((await target.getAttribute("data-hero")) === heroId) continue;
    await press(page.locator(`.muster-pick[data-hero="${heroId}"]`), mobile);
    await press(target, mobile);
    await expect(target).toHaveAttribute("data-hero", heroId);
  }
}

test(
  "Перестановка той же пятёрки меняет исход боя",
  { tag: "@portrait-flow" },
  async ({ page }, info) => {
    const { posts, errors } = observeRequests(page),
      encounter = getEncounter("sluice-echo");
    await openFormation(page, encounter.encounterId);
    await screenshot(page, info, "formation");
    const first = await submit(
      page,
      info,
      encounter.encounterId,
      encounter.baseline,
      "baseline",
      true,
    );
    await finish(page, first, true);
    await screenshot(page, info, "baseline-result");
    await press(
      page.getByRole("button", { name: /Изменить строй|К построению/i }),
      true,
    );
    await reorder(page, encounter.counterFormation, true);
    const second = await submit(
      page,
      info,
      encounter.encounterId,
      encounter.counterFormation,
      "counter",
      true,
    );
    await finish(page, second, true);
    await screenshot(page, info, "counter-result");
    expect(first.outcome).toBe("attacker_win");
    expect(second.outcome).toBe("defender_win");
    expect(first.battleId).not.toBe(second.battleId);
    expect(second.initialFighters.map((f) => f.fighterId).sort()).toEqual(
      first.initialFighters.map((f) => f.fighterId).sort(),
    );
    expect(posts).toHaveLength(2);
    expect(errors).toEqual([]);
  },
);

test(
  "Реальный бой на ПК: пауза, скорость, повтор без нового запроса",
  { tag: "@desktop-flow" },
  async ({ page, browser }, info) => {
    const { posts, errors } = observeRequests(page),
      encounter = getEncounter("kite-crossing");
    await openFormation(page, encounter.encounterId);
    const r = await submit(
      page,
      info,
      encounter.encounterId,
      encounter.baseline,
      "desktop",
      false,
    );
    const metrics = await measureLiveFrames(page, browser);
    expect(metrics.frames).toBeGreaterThan(1);
    await attach(info, "cloud-render-profile", metrics);
    const pause = page.locator("[data-do=pause]"),
      time = page.locator(".eb-transport output");
    await pause.click();
    const frozen = await time.textContent();
    await page.locator(".eb-arena canvas").press("ArrowRight");
    const hp = await page.locator(".eb-inspect").textContent();
    expect(hp).toContain("HP");
    await page.setViewportSize({ width: 1152, height: 720 });
    // Real wall time; do not fast-forward or replace the game's animation clock.
    await new Promise((resolve) => setTimeout(resolve, 1150));
    expect(await time.textContent()).toBe(frozen);
    expect(await page.locator(".eb-inspect").textContent()).toBe(hp);
    await page.setViewportSize({ width: 1366, height: 768 });
    await pause.click();
    await finish(page, r, false);
    await page
      .getByRole("dialog", { name: "Итог боя" })
      .getByRole("button", { name: "Повтор", exact: true })
      .click();
    await expect(page.getByRole("dialog", { name: "Итог боя" })).toHaveCount(0);
    await expect(page.locator(".eb-arena canvas")).toBeVisible();
    await finish(page, r, false);
    expect(posts).toHaveLength(1);
    expect(errors).toEqual([]);
  },
);

test(
  "Мобильный WebKit проводит Янтарную плотину до результата",
  { tag: "@webkit-smoke" },
  async ({ page }, info) => {
    const { posts, errors } = observeRequests(page),
      encounter = getEncounter("amber-weir");
    await openFormation(page, encounter.encounterId);
    const r = await submit(
      page,
      info,
      encounter.encounterId,
      encounter.baseline,
      "webkit",
      true,
    );
    await finish(page, r, true);
    await screenshot(page, info, "webkit-result");
    expect(posts).toHaveLength(1);
    expect(errors).toEqual([]);
  },
);
