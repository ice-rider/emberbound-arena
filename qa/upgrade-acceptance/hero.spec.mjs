import { test, expect } from "@playwright/test";
import { execFileSync } from "node:child_process";
const path = "/api/v1/profile/heroes/vey/upgrade";
async function fund(page, coins) {
  // Test-only seed into a disposable DB, with no public credit endpoint.
  const provision = await page.request.post("/api/v1/session/guest");
  expect(provision.status()).toBe(201);
  const { id } = await provision.json();
  expect(id).toMatch(/^[a-zA-Z0-9-]+$/);
  execFileSync("psql", [
    "-X",
    "-q",
    "-v",
    "ON_ERROR_STOP=1",
    process.env.UPGRADE_TEST_DSN,
    "-c",
    "INSERT INTO resource_wallets(profile_id,currency,balance) VALUES ('" +
      id +
      "','coins'," +
      coins +
      ")",
  ]);
  return id;
}
async function setup(page, coins) {
  const id = await fund(page, coins);
  return open(page, id);
}
async function open(page, id) {
  await page.goto("/#formation");
  await page.locator(".muster-bench button").first().waitFor();
  // Component-level acceptance independent of the pending #71 formation hook.
  await page.evaluate(async (id) => {
    const [{ openHeroUpgrade }, { loadFrames }, { fetchRoster }] =
      await Promise.all([
        import("/features/hero-upgrade/index.js"),
        import("/entities/hero-art/index.js"),
        import("/entities/party/index.js"),
      ]);
    const [frames, roster] = await Promise.all([loadFrames(), fetchRoster()]);
    const hero = roster.heroes.find((h) => h.heroId === "vey");
    openHeroUpgrade({
      hero,
      profileId: id,
      portraitStyle: frames.portrait(hero.heroId),
      onChanged: () => {},
      onEarnCoins: () => {
        location.hash = "campaign";
      },
    });
  }, id);
  return page.getByRole("dialog", { name: "Улучшение героя" });
}
test("one coin short: real deficit, read-only stats, route back to income", async ({
  page,
}, info) => {
  const d = await setup(page, 44);
  await expect(
    d.getByRole("button", { name: "Не хватает 1 мон." }),
  ).toBeDisabled();
  await expect(d.locator("dd").first()).toHaveText("890 → 970");
  expect(await d.evaluate((x) => x.scrollWidth <= x.clientWidth)).toBe(true);
  await info.attach("44-из-45 — мобильная кузница", {
    body: await page.screenshot(),
    contentType: "image/png",
  });
  await d.getByRole("button", { name: "За монетами" }).click();
  await expect(d).not.toBeVisible();
  expect((await (await page.request.get(path)).json()).level).toBe(1);
});
test("exact price, dropped committed response, safe replay, no optimistic change", async ({
  page,
}) => {
  const d = await setup(page, 45);
  const keys = [];
  await page.route("**/heroes/vey/upgrade", async (r) => {
    if (r.request().method() !== "POST") return r.continue();
    keys.push(r.request().headers()["idempotency-key"]);
    if (keys.length === 1) {
      const res = await r.fetch();
      expect(res.status()).toBe(200);
      return r.abort("connectionreset");
    }
    return r.continue();
  });
  await d.getByRole("button", { name: "Улучшить · 45 мон." }).click();
  await expect(d.locator(".forge-level")).toHaveText("Уровень 1 → 2");
  await d.getByRole("button", { name: "Повторить" }).click();
  await expect(d.locator(".forge-note")).toHaveText("Готово. Уровень 2.");
  await expect(d.locator(".forge-wallet")).toContainText("Кошелёк: 0 мон.");
  expect(keys).toHaveLength(2);
  expect(keys[1]).toBe(keys[0]);
  const final = await (await page.request.get(path)).json();
  expect([final.level, final.coins]).toEqual([2, "0"]);
});
test("a real concurrent upgrade invalidates the shown offer; refresh never purchases", async ({
  page,
}) => {
  const d = await setup(page, 105);
  await expect(
    d.getByRole("button", { name: "Улучшить · 45 мон." }),
  ).toBeEnabled();
  const old = await (await page.request.get(path)).json();
  const other = await page.request.post(path, {
    headers: {
      "X-Upgrade-Quote": old.next.quote,
      "Idempotency-Key": "other-tab",
      "X-Expected-Profile": (
        await (await page.request.post("/api/v1/session/guest")).json()
      ).id,
    },
  });
  expect(other.status()).toBe(200);
  await d.getByRole("button", { name: "Улучшить · 45 мон." }).click();
  await expect(d.locator(".forge-note")).toHaveText("Предложение изменилось.");
  await expect(
    d.getByRole("button", { name: "Улучшить · 60 мон." }),
  ).toBeEnabled();
  const latest = await (await page.request.get(path)).json();
  expect([latest.level, latest.coins]).toEqual([2, "60"]);
});

for (const committed of [false, true])
  test(
    (committed ? "A receipt lost after commit" : "A order deferred") +
      " cannot debit B with same hero, level and funds",
    async ({ page, browser }) => {
      const d = await setup(page, 45);
      const a = (await page.context().cookies())[0];
      const bContext = await browser.newContext({
        baseURL: process.env.UPGRADE_TEST_URL,
      });
      try {
        const bPage = await bContext.newPage();
        const owner = await fund(bPage, 45);
        let intent, receipt;
        await page.route("**/heroes/vey/upgrade", async (r) => {
          if (r.request().method() !== "POST") return r.continue();
          intent = r.request().headers();
          if (committed) {
            const response = await r.fetch();
            expect(response.status()).toBe(200);
            receipt = await response.text();
          }
          await r.abort("connectionreset");
        });
        await d.getByRole("button", { name: "Улучшить · 45 мон." }).click();
        await expect(
          d.getByRole("button", { name: "Повторить" }),
        ).toBeEnabled();
        await page.unroute("**/heroes/vey/upgrade");
        expect(intent["x-expected-profile"]).not.toBe(owner);
        await page.context().clearCookies();
        await page.context().addCookies(await bContext.cookies());
        const rejected = page.waitForResponse(
          (r) => r.url().endsWith(path) && r.request().method() === "POST",
        );
        await d.getByRole("button", { name: "Повторить" }).click();
        const response = await rejected;
        expect(response.status()).toBe(409);
        expect((await response.json()).error.code).toBe("profile_changed");
        await expect(d.locator(".forge-note")).toContainText(
          "Профиль сменился",
        );
        await expect(d.locator(".forge-wallet")).toHaveText("");
        await expect(
          d.getByRole("button", { name: "Повторить" }),
        ).not.toBeVisible();
        const unchanged = await (await bPage.request.get(path)).json();
        expect([unchanged.level, unchanged.coins]).toEqual([1, "45"]);
        expect(
          execFileSync(
            "psql",
            [
              "-X",
              "-Atq",
              process.env.UPGRADE_TEST_DSN,
              "-c",
              "SELECT count(*) FROM resource_commands WHERE profile_id='" +
                owner +
                "' AND kind='hero.upgrade'",
            ],
            { encoding: "utf8" },
          ).trim(),
        ).toBe("0");
        expect(
          await page.evaluate(
            () =>
              Object.keys(sessionStorage).filter((k) =>
                k.startsWith("ember:upgrade:v1:"),
              ).length,
          ),
        ).toBe(1);
        // Restoring A proves the pending command stays on A rather than B.
        await page.context().clearCookies();
        await page.context().addCookies([a]);
        const original = await (await page.request.get(path)).json();
        expect([original.level, original.coins]).toEqual(
          committed ? [2, "0"] : [1, "45"],
        );
        // Reopen after restoring A. The durable per-owner journal must use the exact old key.
        await page.reload();
        const restored = await open(page, intent["x-expected-profile"]);
        await expect(restored.locator(".forge-note")).toContainText(
          "Предыдущий заказ не подтверждён",
        );
        const delivered = page.waitForResponse(
          (r) => r.url().endsWith(path) && r.request().method() === "POST",
        );
        await restored.getByRole("button", { name: "Повторить" }).click();
        const confirmed = await delivered;
        expect(confirmed.status()).toBe(200);
        expect(confirmed.request().headers()["idempotency-key"]).toBe(
          intent["idempotency-key"],
        );
        if (committed) expect(await confirmed.text()).toBe(receipt);
        await expect(restored.locator(".forge-wallet")).toContainText(
          "Кошелёк: 0 мон.",
        );
        const final = await (await page.request.get(path)).json();
        expect([final.level, final.coins]).toEqual([2, "0"]);
        expect(
          await page.evaluate(
            () =>
              Object.keys(sessionStorage).filter((k) =>
                k.startsWith("ember:upgrade:v1:"),
              ).length,
          ),
        ).toBe(0);
      } finally {
        await bContext.close();
      }
    },
  );
