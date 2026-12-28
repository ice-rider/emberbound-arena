import { test, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { execFileSync } from "node:child_process";
const path = "/api/v1/profile/recruitment",
  formation = ["orra", "vey", "iven", "saeli", "kirsa"].map((heroId, i) => ({
    slot: i + 1,
    heroId,
  }));
const draw = (p) => p.getByRole("button", { name: /^Случайный набор/ });
async function guest(p) {
  const r = await p.request.post("/api/v1/session/guest");
  expect([200, 201]).toContain(r.status());
  return (await r.json()).id;
}
async function earn(p, id) {
  const r = await p.request.post("/api/v1/campaign/battles", {
    headers: { "X-Expected-Profile": id, "Idempotency-Key": "qa-real-clear" },
    data: { nodeId: "stage-1-1", formation },
  });
  expect(r.status()).toBe(200);
  expect((await r.json()).firstClear).toBe(true);
}
async function open(p) {
  await p.goto("/#collection");
  await expect(p.locator("h1")).toHaveText("Герои");
}
async function offer(p) {
  return (await p.request.get(path)).json();
}
function seed(id, sql) {
  expect(id).toMatch(/^[a-f0-9-]{36}$/);
  execFileSync("psql", [
    "-X",
    "-q",
    "-v",
    "ON_ERROR_STOP=1",
    process.env.COLLECTION_TEST_DSN,
    "-c",
    sql.replaceAll("OWNER", id),
  ]);
}
test("earned first clear → lost response → identical replay → owned fighter in real battle", async ({
  page,
}, info) => {
  const id = await guest(page);
  await page.goto("/");
  await expect(page.locator(".exp-post h2")).toHaveText("Угольный причал");
  const cold = await page.evaluate(() =>
    performance.getEntriesByType("resource").map((r) => ({
      path: new URL(r.name).pathname,
      transferSize: r.transferSize,
      encodedBodySize: r.encodedBodySize,
    })),
  );
  expect(cold.some((r) => r.path.endsWith("/app/native-party.js"))).toBe(true);
  expect(
    cold.some((r) =>
      /collection|shoal-v1|shoal\.(js|json)|hero-detail/.test(r.path),
    ),
  ).toBe(false);
  await info.attach("Холодный нативный маршрут: реальные ресурсы", {
    body: JSON.stringify(cold, null, 2),
    contentType: "application/json",
  });
  await open(page);
  const axe = async () => {
    const violations = (
      await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
        .analyze()
    ).violations.map((v) => v.id);
    expect(violations).toEqual([]);
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth),
    ).toBe(page.viewportSize().width);
  };
  await axe();
  await expect(page.locator("[data-crew-hero]")).toHaveCount(10);
  const factionFrames = await page
    .locator(".crew-tile")
    .evaluateAll((tiles) =>
      Object.fromEntries(
        tiles.map((tile) => [
          tile.dataset.school,
          getComputedStyle(tile).borderTopColor,
        ]),
      ),
    );
  expect(factionFrames).toEqual({
    kiln: "rgb(204, 153, 87)",
    tide: "rgb(142, 211, 197)",
    fold: "rgb(196, 164, 220)",
  });

  await page.getByRole("combobox", { name: "Все школы" }).selectOption("kiln");
  expect(await page.locator("[data-crew-hero]").count()).toBeLessThan(10);
  await expect(page.locator('[data-crew-hero="orra"]')).toHaveCount(1);
  await page.getByRole("combobox", { name: "Все школы" }).selectOption("");
  await expect(page.locator("[data-crew-hero]")).toHaveCount(10);
  const detailRequests = () =>
    page.evaluate(() =>
      performance
        .getEntriesByType("resource")
        .filter((r) => r.name.includes("/hero-detail/"))
        .map((r) => new URL(r.name).pathname),
    );
  expect(await detailRequests()).toEqual([]);
  await page.locator('[data-crew-hero="orra"] button').click();
  await expect(page.locator(".crew-detail")).toBeVisible();
  await expect
    .poll(() =>
      page
        .locator(".crew-character img")
        .evaluate((x) => x.complete && x.naturalWidth >= 200),
    )
    .toBe(true);
  expect(await detailRequests()).toEqual(["/art/hero-detail/orra.webp"]);

  await expect(page.locator(".crew-stats dd")).toHaveCount(3);
  await expect(page.locator(".crew-skill")).toContainText(/.+/);
  await page.getByRole("button", { name: "Повысить уровень" }).click();
  await expect(
    page.getByRole("dialog", { name: "Улучшение героя" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Закрыть" }).click();
  await info.attach("Герой: характеристика и умение", {
    body: await page.screenshot(),
    contentType: "image/png",
  });
  await page.getByRole("button", { name: "Призыв", exact: true }).click();
  await expect(draw(page)).toBeDisabled();
  await expect
    .poll(() =>
      page
        .locator(".crew-arrivals img")
        .evaluateAll((imgs) =>
          imgs.every((x) => x.complete && x.naturalWidth > 0),
        ),
    )
    .toBe(true);
  const earnLink = page.getByRole("link", { name: "В поход за билетом" });
  await earnLink.scrollIntoViewIfNeeded();
  const contrast = await earnLink.evaluate((link) => {
    const style = getComputedStyle(link);
    const luminance = (rgb) =>
      rgb
        .match(/\d+/g)
        .slice(0, 3)
        .map(Number)
        .map((x) => x / 255)
        .map((x) => (x <= 0.04045 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4))
        .reduce((n, x, i) => n + x * [0.2126, 0.7152, 0.0722][i], 0);
    const fg = luminance(style.color);
    const bg = luminance(style.backgroundColor);
    return (Math.max(fg, bg) + 0.05) / (Math.min(fg, bg) + 0.05);
  });
  expect(contrast).toBeGreaterThanOrEqual(4.5);
  expect((await earnLink.boundingBox()).height).toBeGreaterThanOrEqual(44);
  await info.attach("Контраст CTA билета (WCAG)", {
    body: String(contrast),
    contentType: "text/plain",
  });
  await axe();
  await info.attach("Призыв без билетов", {
    body: await page.screenshot(),
    contentType: "image/png",
  });
  await earn(page, id);
  await page.reload();
  await page.getByRole("button", { name: "Призыв", exact: true }).click();
  await expect(draw(page)).toBeEnabled();
  await draw(page).click();
  await page.getByRole("button", { name: "Назад" }).click();
  expect((await offer(page)).tickets).toBe(1);
  const attempts = [],
    receipts = [];
  await page.route("**/profile/recruitment", async (route) => {
    if (route.request().method() !== "POST") return route.continue();
    attempts.push([
      route.request().headers()["idempotency-key"],
      route.request().headers()["x-recruitment-quote"],
      route.request().postData(),
    ]);
    const r = await route.fetch();
    expect(r.status()).toBe(200);
    receipts.push(await r.text());
    if (attempts.length === 1) return route.abort("connectionreset");
    return route.fulfill({ response: r });
  });
  await draw(page).click();
  await page.getByRole("button", { name: /^Подтвердить за/ }).click();
  await expect(
    page.getByRole("button", { name: "Повторить подтверждение" }),
  ).toBeEnabled();
  await page.reload();
  await page.getByRole("button", { name: "Повторить подтверждение" }).click();
  const receipt = page.locator(".crew-receipt");
  await expect(receipt).toContainText("Новый герой");
  expect(attempts).toHaveLength(2);
  expect(attempts[0]).toEqual(attempts[1]);
  expect(receipts[0]).toEqual(receipts[1]);
  const hero = JSON.parse(receipts[0]).heroId;
  await page.reload();
  await expect(page.locator('[data-crew-hero="' + hero + '"]')).toBeVisible();
  await expect(page.locator("[data-crew-hero]")).toHaveCount(11);
  expect(await detailRequests()).toEqual([]);

  await info.attach("Коллекция после настоящего набора", {
    body: await page.screenshot(),
    contentType: "image/png",
  });

  await page.locator('[data-crew-hero="' + hero + '"] button').click();
  await expect
    .poll(() =>
      page
        .locator(".crew-character img")
        .evaluate((x) => x.complete && x.naturalWidth >= 200),
    )
    .toBe(true);
  expect(await detailRequests()).toEqual([
    "/art/hero-detail/" + hero + ".webp",
  ]);
  await info.attach("Новый герой, полнофигурная оригинальная иллюстрация", {
    body: await page.screenshot(),
    contentType: "image/png",
  });
  await page.getByRole("button", { name: "Призыв", exact: true }).click();
  await expect(draw(page)).toBeDisabled();
  await page.getByRole("link", { name: "К боевому строю" }).click();
  await page.locator('.muster-pick[data-hero="' + hero + '"]').click();
  await page.locator('[data-slot="0"]').click();
  await expect(page.locator('[data-slot="0"]')).toHaveAttribute(
    "data-hero",
    hero,
  );
  await page.getByRole("link", { name: "Лагерь", exact: true }).click();
  const next = page.waitForResponse(
    (r) =>
      r.url().endsWith("/campaign/battles") && r.request().method() === "POST",
  );
  await page.locator("#action").click();
  const result = await next;
  expect(result.status()).toBe(200);
  expect(
    (await result.json()).battle.initialFighters.find((f) => f.heroId === hero)
      .side,
  ).toBe("attacker");
  await expect(page.locator(".eb-arena canvas")).toBeVisible();
  const fighter = (await result.json()).battle.initialFighters.find(
    (f) => f.heroId === hero && f.side === "attacker",
  );
  const hud = page.locator(`[data-fighter="${fighter.fighterId}"]`);
  await expect(hud).toBeVisible();
  expect(
    await hud
      .locator(".eb-face")
      .evaluate((el) => getComputedStyle(el).backgroundImage),
  ).toContain("shoal-v1/portraits.webp");
  await expect(hud.locator("progress")).toHaveCount(2);
});
test("pity requires a named missing hero, then all-owned duplicates award one personal copy", async ({
  page,
}) => {
  const id = await guest(page);
  await earn(page, id);
  seed(
    id,
    "INSERT INTO guest_heroes(profile_id,hero_id) VALUES ('OWNER','avren'),('OWNER','liora'); INSERT INTO guest_recruitment VALUES ('OWNER','shoal.v1',0,2);",
  );
  await open(page);
  await page.getByRole("button", { name: "Призыв", exact: true }).click();
  expect((await offer(page)).choiceRequired).toBe(true);
  await expect(page.locator(".crew-odds")).toContainText(
    "гарантия нового героя 100%",
  );
  await expect(draw(page)).toHaveCount(0);
  await page
    .getByRole("button", { name: "Выбрать за 1 билет: Вескар" })
    .click();
  await expect(page.getByRole("dialog")).toContainText("Вескар");
  await page.getByRole("button", { name: /^Подтвердить за/ }).click();
  await expect(page.locator(".crew-receipt")).toContainText(
    "Новый герой: Вескар",
  );
  const r = await page.request.post("/api/v1/campaign/battles", {
    headers: {
      "X-Expected-Profile": id,
      "Idempotency-Key": "qa-earned-second",
    },
    data: { nodeId: "stage-1-2", formation },
  });
  expect(r.status()).toBe(200);
  expect((await r.json()).firstClear).toBe(true);
  await page.reload();
  await page.getByRole("button", { name: "Призыв", exact: true }).click();
  await draw(page).click();
  await page.getByRole("button", { name: /^Подтвердить за/ }).click();
  await expect(page.locator(".crew-receipt")).toContainText("+1 личная копия");
  const o = await offer(page);
  expect(o.newBp).toBe(0);
  expect(o.tickets).toBe(0);
  expect(o.entries.reduce((n, e) => n + e.copies, 0)).toBe(1);
  await page.getByRole("button", { name: "Коллекция", exact: true }).click();
  await expect(page.locator("[data-crew-hero]")).toHaveCount(13);
});
test("a stale A confirmation cannot debit B with the same ticket balance", async ({
  page,
  browser,
}) => {
  const id = await guest(page);
  await earn(page, id);
  await open(page);
  await page.getByRole("button", { name: "Призыв", exact: true }).click();
  await draw(page).click();
  const cookiesA = await page.context().cookies();
  const b = await browser.newContext({ baseURL: new URL(page.url()).origin });
  try {
    const other = await b.newPage(),
      ownerB = await guest(other);
    await earn(other, ownerB);
    await page.context().clearCookies();
    await page.context().addCookies(await b.cookies());
    const next = page.waitForResponse(
      (r) => r.request().method() === "POST" && r.url().endsWith(path),
    );
    await page.getByRole("button", { name: /^Подтвердить за/ }).click();
    const r = await next;
    expect(r.status()).toBe(409);
    expect((await r.json()).error.code).toBe("profile_changed");
    await expect(page.locator("h1")).toHaveText("Профиль сменился");
    const o = await offer(other);
    expect(o.tickets).toBe(1);
    expect(o.entries.every((e) => !e.owned)).toBe(true);
    await page.context().clearCookies();
    await page.context().addCookies(cookiesA);
    await page.reload();
    await page.getByRole("button", { name: "Повторить подтверждение" }).click();
    await expect(page.locator(".crew-receipt")).toContainText("Новый герой");
    expect((await offer(page)).tickets).toBe(0);
    expect((await offer(other)).tickets).toBe(1);
    // Reuse the same JS application: A's admitted fighter must disappear
    // when B navigates to formation, not only after a browser reload.
    const extra = (await offer(page)).entries.find((e) => e.owned).heroId;
    await page.getByRole("link", { name: "К боевому строю" }).click();
    await page.locator('.muster-pick[data-hero="' + extra + '"]').click();
    await page.locator('[data-slot="0"]').click();
    await expect(page.locator('[data-slot="0"]')).toHaveAttribute(
      "data-hero",
      extra,
    );
    await page.context().clearCookies();
    await page.context().addCookies(await b.cookies());
    await page.getByRole("link", { name: "Герои", exact: true }).click();
    await expect(page.locator("[data-crew-hero]")).toHaveCount(10);
    await page.getByRole("link", { name: "К боевому строю" }).click();
    await expect(
      page.locator('.muster-pick[data-hero="' + extra + '"]'),
    ).toHaveCount(0);
    await expect(
      page.locator('[data-slot][data-hero="' + extra + '"]'),
    ).toHaveCount(0);
  } finally {
    await b.close();
  }
});
test("open quote changes after another first clear: no purchase on refresh", async ({
  page,
}) => {
  const id = await guest(page);
  await earn(page, id);
  await open(page);
  await page.getByRole("button", { name: "Призыв", exact: true }).click();
  await draw(page).click();
  const first = await offer(page);
  const r = await page.request.post("/api/v1/campaign/battles", {
    headers: {
      "X-Expected-Profile": id,
      "Idempotency-Key": "qa-other-tab-clear",
    },
    data: { nodeId: "stage-1-2", formation },
  });
  expect(r.status()).toBe(200);
  expect((await r.json()).firstClear).toBe(true);
  const response = page.waitForResponse(
    (r) => r.request().method() === "POST" && r.url().endsWith(path),
  );
  await page.getByRole("button", { name: /^Подтвердить за/ }).click();
  expect((await response).status()).toBe(412);
  await expect(
    page.getByRole("status").filter({ hasText: "Условия изменились" }),
  ).toBeVisible();
  await expect(page.locator(".crew-odds")).toContainText("2 билета");
  const fresh = await offer(page);
  expect(fresh.quote).not.toBe(first.quote);
  expect(fresh.entries.filter((e) => e.owned)).toHaveLength(0);
});
