import { test, expect } from "@playwright/test";
import { execFileSync } from "node:child_process";
const path = (url) => new URL(url).pathname;
const endpoint = "/api/v1/campaign/battles";
function count(owner) {
  return execFileSync(
    "psql",
    [
      "-XqAt",
      "-v",
      "ON_ERROR_STOP=1",
      "-d",
      process.env.GUEST_TEST_DSN,
      "-c",
      "select count(*) from guest_campaign_battles where profile_id='" +
        owner +
        "'",
    ],
    { encoding: "utf8" },
  ).trim();
}
async function owner(page) {
  const r = await page.request.get("/api/v1/profile");
  expect(r.ok()).toBe(true);
  const v = await r.json();
  expect(v.id).toMatch(/^[a-f0-9-]{36}$/);
  return v.id;
}
async function prepare(page) {
  await page.goto("/");
  await expect(page.locator(".exp-wallet")).toHaveText("Кошелёк: 0 мон.");
  await page.getByRole("link", { name: "Состав", exact: true }).click();
  for (const [i, id] of [
    "brannoc",
    "orra",
    "tovrin",
    "neme",
    "elun",
  ].entries()) {
    const slot = page.locator(`[data-slot="${i}"]`);
    if ((await slot.getAttribute("data-hero")) === id) continue;
    await page.locator(`.muster-pick[data-hero="${id}"]`).click();
    await slot.click();
  }
  await page.getByRole("link", { name: "Карта", exact: true }).click();
  await expect(page.locator(".exp-fight")).toBeEnabled();
}
test("committed campaign receipt survives blocked art and retries without another battle", async ({
  page,
}, info) => {
  await prepare(page);
  const id = await owner(page),
    posts = [];
  page.on("request", (r) => {
    if (path(r.url()) === endpoint && r.method() === "POST")
      posts.push(r.postDataJSON());
  });
  let failures = 0;
  await page.route("**/art/battle/index.v1.json", async (route) => {
    if (++failures === 1)
      return route.fulfill({ status: 503, body: "test art outage" });
    return route.continue();
  });
  const got = page.waitForResponse(
    (r) => path(r.url()) === endpoint && r.status() === 200,
  );
  await page.locator(".exp-fight").click();
  const receipt = await (await got).json();
  expect(receipt.firstClear).toBe(true);
  expect(receipt.coinsGranted).toBe(40);
  await expect(
    page.getByRole("heading", { name: "Запись боя сохранена" }),
  ).toBeVisible();
  await expect(page.locator(".eb-arena canvas")).toHaveCount(0);
  expect(count(id)).toBe("1");
  expect(
    (
      await (
        await page.request.get("/api/v1/profile/wallet", {
          headers: { "X-Expected-Profile": id },
        })
      ).json()
    ).coins,
  ).toBe("40");
  await page.getByRole("button", { name: "Повторить загрузку записи" }).click();
  await expect(page.locator(".eb-arena canvas")).toBeVisible();
  expect(posts).toHaveLength(1);
  expect(count(id)).toBe("1");
  await page.locator('[data-do="speed"]').click();
  const result = page.getByRole("dialog", { name: "Итог боя" });
  await expect(result).toBeVisible({
    timeout: Math.ceil(
      (receipt.battle.endTick * receipt.battle.tickMs) / 2 + 12000,
    ),
  });
  await expect(result).toContainText("Первая победа: +40 мон.");
  await info.attach("Recovered committed receipt", {
    contentType: "image/png",
    body: await page.screenshot(),
  });
  await result.getByRole("button", { name: "На карту похода" }).click();
  await expect(page.locator(".exp-wallet")).toHaveText("Кошелёк: 40 мон.");
  await expect(page.locator('[data-node="stage-1-1"]')).toHaveClass(/cleared/);
  await page.getByRole("button", { name: "Журнал", exact: true }).click();
  await expect(
    page.getByRole("dialog", { name: "Квитанции этой вкладки" }),
  ).toContainText("+40 мон.");
  expect(posts).toHaveLength(1);
  await info.attach("Exactly one committed battle", {
    contentType: "application/json",
    body: JSON.stringify({
      battleId: receipt.battle.battleId,
      coins: 40,
      posts: posts.length,
      failures,
      storedBattles: count(id),
    }),
  });
});
test("owner replacement before retry must not render prior private receipt", async ({
  page,
  browser,
}) => {
  await prepare(page);
  const a = await owner(page),
    posts = [];
  page.on("request", (r) => {
    if (path(r.url()) === endpoint && r.method() === "POST")
      posts.push(r.postDataJSON());
  });
  await page.route("**/art/battle/index.v1.json", (route) =>
    route.fulfill({ status: 503, body: "test outage" }),
  );
  const got = page.waitForResponse(
    (r) => path(r.url()) === endpoint && r.status() === 200,
  );
  await page.locator(".exp-fight").click();
  expect((await (await got).json()).firstClear).toBe(true);
  await expect(
    page.getByRole("button", { name: "Повторить загрузку записи" }),
  ).toBeVisible();
  const other = await browser.newContext({ baseURL: "http://127.0.0.1:4171" });
  try {
    const b = (await (await other.request.post("/api/v1/session/guest")).json())
      .id;
    expect(b).not.toBe(a);
    await page.context().addCookies(await other.cookies());
    await page
      .getByRole("button", { name: "Повторить загрузку записи" })
      .click();
    await expect(
      page.getByRole("heading", { name: "Профиль сменился" }),
    ).toBeVisible();
    await expect(page.locator(".eb-arena canvas")).toHaveCount(0);
    await expect(
      page.getByRole("button", { name: "Повторить загрузку записи" }),
    ).toHaveCount(0);
    expect(posts).toHaveLength(1);
    expect(count(a)).toBe("1");
    expect(count(b)).toBe("0");
    await page.getByRole("button", { name: "Обновить профиль" }).click();
    await expect(page.locator(".exp-wallet")).toHaveText("Кошелёк: 0 мон.");
  } finally {
    await other.close();
  }
});
test("owner replacement during artwork decode does not expose a replay", async ({
  page,
  browser,
}) => {
  await prepare(page);
  const a = await owner(page);
  const other = await browser.newContext({ baseURL: "http://127.0.0.1:4171" });
  try {
    const b = (await (await other.request.post("/api/v1/session/guest")).json())
      .id;
    let reached, release;
    const waiting = new Promise((r) => (reached = r)),
      gate = new Promise((r) => (release = r));
    // This image is not used by the campaign map. The server has already
    // committed the battle before the pending arena image is requested.
    await page.route("**/art/battle/v1/arena.webp", async (route) => {
      reached();
      await gate;
      await route.continue().catch(() => {});
    });
    const got = page.waitForResponse(
      (r) => path(r.url()) === endpoint && r.status() === 200,
    );
    await page.locator(".exp-fight").click();
    expect((await (await got).json()).firstClear).toBe(true);
    await waiting;
    await page.context().addCookies(await other.cookies());
    release();
    await expect(
      page.getByRole("heading", { name: "Профиль сменился" }),
    ).toBeVisible();
    await expect(page.locator(".eb-arena canvas")).toHaveCount(0);
    expect(count(a)).toBe("1");
    expect(count(b)).toBe("0");
    await page.getByRole("button", { name: "Обновить профиль" }).click();
    await expect(page.locator(".exp-wallet")).toHaveText("Кошелёк: 0 мон.");
  } finally {
    await other.close();
  }
});
