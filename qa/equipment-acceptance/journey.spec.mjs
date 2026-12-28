import AxeBuilder from "@axe-core/playwright";
import { test, expect } from "@playwright/test";
import { randomUUID } from "node:crypto";
const path = "/api/v1/profile/equipment";
const guest = async (p) =>
  (await (await p.request.post("/api/v1/session/guest")).json()).id;
const hdr = (id, key = randomUUID()) => ({
  "Content-Type": "application/json",
  "Idempotency-Key": key,
  "X-Expected-Profile": id,
});
async function stock(p, n) {
  const id = await guest(p);
  const team = ["brannoc", "orra", "tovrin", "neme", "elun"];
  for (let i = 1; i <= n; i++) {
    const res = await play(p, id, "stage-1-" + i, team);
    expect(res.firstClear).toBe(true);
  }
  return id;
}
async function play(
  p,
  id,
  node,
  team = ["orra", "vey", "iven", "saeli", "kirsa"],
) {
  const r = await p.request.post("/api/v1/campaign/battles", {
    headers: hdr(id),
    data: {
      nodeId: node,
      formation: team.map((heroId, i) => ({ slot: i + 1, heroId })),
    },
  });
  expect(r.status()).toBe(200);
  return r.json();
}
const bag = async (p, id) =>
  await (
    await p.request.get(path, { headers: { "X-Expected-Profile": id } })
  ).json();
const who = (s) => s.heroes.find((h) => h.heroId === "vey");
async function open(page) {
  await page.goto("/#formation");
  await page.locator('.muster-pick[data-hero="vey"]').click();
  expect(
    await page.evaluate(() =>
      performance
        .getEntriesByType("resource")
        .some(
          (r) =>
            r.name.includes("equipment-view") ||
            r.name.includes("features/equipment"),
        ),
    ),
  ).toBe(false);
  const link = page.getByRole("link", { name: "Снаряжение" });
  expect(
    await link.evaluate((e) => {
      const luminance = (c) =>
        c
          .match(/\d+/g)
          .slice(0, 3)
          .map(Number)
          .map((x) => x / 255)
          .map((x) => (x <= 0.04045 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4))
          .reduce((s, x, i) => s + x * [0.2126, 0.7152, 0.0722][i], 0);
      const fore = luminance(getComputedStyle(e).color);
      const back = luminance(
        getComputedStyle(e.closest(".muster-detail")).backgroundColor,
      );
      return (
        (Math.max(fore, back) + 0.05) / (Math.min(fore, back) + 0.05) >= 4.5 &&
        e.getBoundingClientRect().height >= 44
      );
    }),
  ).toBe(true);
  await link.click();
  await expect(page.locator("#screen-title")).toBeFocused();
  await expect(page.getByRole("combobox", { name: "Герой" })).toHaveValue(
    "vey",
  );
}
const action = (p, n) => p.getByRole("button", { name: n, exact: true });
async function equip(p, name) {
  await p.getByRole("button", { name: new RegExp(name) }).click();
  await action(p, "Надеть").click();
  await action(p, "Подтвердить").click();
  await expect(
    p
      .getByRole("status")
      .filter({ hasText: "Операция подтверждена сервером." }),
  ).toBeVisible();
}
const firstHit = (b) =>
  b.battle.events.find(
    (e) => e.kind === "damage" && e.actor === "a.vey" && e.skill === "basic",
  );
test("earned gear, actual swap changes a real server battle, remove returns both items", async ({
  page,
}, info) => {
  const id = await stock(page, 2);
  await open(page);
  await page.getByRole("button", { name: /Петля противовеса/ }).click();
  await expect(action(page, "Надеть")).toBeDisabled();
  await equip(page, "Тростник тактовщика");
  const first = firstHit(await play(page, id, "stage-1-1"));
  await page.getByRole("button", { name: /Шпиндель отлива/ }).click();
  await expect(page.locator(".eq-detail")).toContainText(
    "−10% → +16%".replace("−", "-"),
  );
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(
    page.viewportSize().width,
  );
  await expect
    .poll(() =>
      page.locator(".eq-detail h2").evaluate((h) => {
        const header = h.closest(".eq-workshop").querySelector("header");
        const parent = h.closest(".eq-workshop").getBoundingClientRect();
        const box = h.getBoundingClientRect();
        return (
          box.top >= header.getBoundingClientRect().bottom &&
          box.bottom <= parent.bottom
        );
      }),
    )
    .toBe(true);
  await info.attach("Сравнение двух трофеев", {
    body: await page.screenshot(),
    contentType: "image/png",
  });
  await equip(page, "Шпиндель отлива");
  const second = firstHit(await play(page, id, "stage-1-1"));
  expect([first.target, first.amount, second.target, second.amount]).toEqual([
    "d.drost",
    58,
    "d.drost",
    74,
  ]);
  await action(page, "Снять предмет").click();
  await action(page, "Подтвердить").click();
  await expect(page.locator(".eq-detail")).toContainText("Свободно");
  const s = await bag(page, id);
  expect(who(s).items).toEqual([]);
  expect(s.items.filter((x) => x.equippedBy)).toEqual([]);
});
test("earned starter copy, full personal cost, cancellation, stale quote, lost receipt and swap owner", async ({
  page,
  browser,
}, info) => {
  const id = await stock(page, 6);
  for (let i = 0; i < 2; i++) {
    const url = "/api/v1/profile/heroes/vey/upgrade";
    const u = await (await page.request.get(url)).json();
    const res = await page.request.post(url, {
      headers: { ...hdr(id), "X-Upgrade-Quote": u.next.quote },
    });
    expect(res.status()).toBe(200);
  }
  await open(page);
  await action(page, "Возвышение").click();
  await action(page, "Выбрать личную копию").click();
  await action(page, "Подтвердить").click();
  await expect(action(page, "Повысить ранг")).toBeEnabled();
  await action(page, "Повысить ранг").click();
  await expect(page.locator(".eq-confirm")).toContainText(
    "1 × личная копия: Вей",
  );
  await info.attach("Полная стоимость возвышения", {
    body: await page.screenshot(),
    contentType: "image/png",
  });
  await action(page, "Отмена").click();
  expect(who(await bag(page, id)).copies).toBe(1);
  await action(page, "Повысить ранг").click();
  let s = await bag(page, id);
  const t = s.items.find((x) => x.definitionId === "cadence-reed");
  const external = await page.request.post(path + "/equip", {
    headers: hdr(id),
    data: {
      heroId: "vey",
      slot: "grip",
      instanceId: t.instanceId,
      expectedRevision: who(s).revision,
    },
  });
  expect(external.status()).toBe(200);
  const stale = page.waitForResponse(
    (r) =>
      r.url().endsWith(path + "/ascend") && r.request().method() === "POST",
  );
  await action(page, "Подтвердить").click();
  expect((await stale).status()).toBe(412);
  await expect(
    page.getByText("Предложение изменилось.", { exact: false }),
  ).toBeVisible();
  expect(who(await bag(page, id)).copies).toBe(1);
  let sent, raw;
  await page.route("**/equipment/ascend", async (r) => {
    sent = r.request().headers();
    const res = await r.fetch();
    expect(res.status()).toBe(200);
    raw = await res.text();
    await r.abort("connectionreset");
  });
  await action(page, "Повысить ранг").click();
  await action(page, "Подтвердить").click();
  await expect(action(page, "Проверить и повторить")).toBeVisible();
  const a = await page.context().cookies();
  const b = await browser.newContext({ baseURL: new URL(page.url()).origin });
  try {
    const bPage = await b.newPage();
    const bid = await guest(bPage);
    await page.unroute("**/equipment/ascend");
    await page.context().clearCookies();
    await page.context().addCookies(await b.cookies());
    const posts = [];
    page.on("request", (r) => {
      if (r.method() === "POST" && r.url().includes(path)) posts.push(r);
    });
    await action(page, "Проверить и повторить").click();
    await expect(
      page.getByText("Профиль изменился", { exact: false }),
    ).toBeVisible();
    expect(posts).toHaveLength(0);
    expect(who(await bag(bPage, bid)).revision).toBe(0);
    await page.reload();
    await expect(action(page, "Проверить и повторить")).toHaveCount(0);
    await expect(page.locator(".eq-bag")).toContainText("Здесь пока пусто");
    await page.context().clearCookies();
    await page.context().addCookies(a);
    await page.reload();
    const replay = page.waitForResponse((r) =>
      r.url().endsWith(path + "/ascend"),
    );
    await action(page, "Проверить и повторить").click();
    const receipt = await replay;
    expect(await receipt.text()).toBe(raw);
    expect(receipt.request().headers()["idempotency-key"]).toBe(
      sent["idempotency-key"],
    );
    await expect(page.locator(".eq-hero")).toContainText("Уровень 3 · Ранг 1");
    s = await bag(page, id);
    expect([who(s).level, who(s).rank, who(s).copies]).toEqual([3, 1, 0]);
  } finally {
    await b.close();
  }
});
test("returning a closed page's old server response cannot erase another tab's newer pending command", async ({
  page,
}) => {
  await page.addInitScript(() => {
    const original = navigator.locks.request.bind(navigator.locks);
    window.equipmentLocks = 0;
    navigator.locks.request = async (...args) => {
      const res = await original(...args);
      if (String(args[0]).startsWith("ember:equipment:v1:"))
        window.equipmentLocks++;
      return res;
    };
  });
  const id = await stock(page, 2);
  await open(page);
  let releaseFirst, started;
  const gate = new Promise((r) => (releaseFirst = r)),
    fetched = new Promise((r) => (started = r));
  await page.route("**/equipment/equip", async (r) => {
    const res = await r.fetch();
    expect(res.status()).toBe(200);
    started();
    await gate;
    await r.fulfill({ response: res }).catch(() => {});
  });
  await page.getByRole("button", { name: /Тростник тактовщика/ }).click();
  await action(page, "Надеть").click();
  await action(page, "Подтвердить").click();
  await fetched;
  // Close the first equipment screen, not its tab: the late promise still runs.
  await page.evaluate(() => (location.hash = "formation"));
  await expect(page.locator(".muster")).toBeVisible();
  const tab = await page.context().newPage();
  try {
    await tab.goto(new URL("/#equipment?hero=vey", page.url()).href);
    await action(tab, "Проверить и повторить").click();
    await expect(tab.locator(".eq-detail")).toContainText(
      "Тростник тактовщика",
    );
    let posts = 0;
    await tab.route("**/equipment/equip", async (r) => {
      posts++;
      await r.abort("connectionreset");
    });
    await tab.getByRole("button", { name: /Шпиндель отлива/ }).click();
    await action(tab, "Надеть").click();
    await action(tab, "Подтвердить").click();
    await expect(action(tab, "Проверить и повторить")).toBeEnabled();
    const saved = () =>
      tab.evaluate(
        (owner) => localStorage.getItem("ember:equipment:v1:" + owner),
        id,
      );
    const newer = await saved();
    const oldDone = page.waitForResponse(
      (r) =>
        r.url().endsWith(path + "/equip") && r.request().method() === "POST",
    );
    const before = await page.evaluate(() => window.equipmentLocks);
    releaseFirst();
    await oldDone;
    await expect
      .poll(() => page.evaluate(() => window.equipmentLocks))
      .toBeGreaterThan(before);
    expect(await saved()).toBe(newer);
    expect(posts).toBe(1);
    await tab.unroute("**/equipment/equip");
    await action(tab, "Проверить и повторить").click();
    await expect(tab.locator(".eq-detail")).toContainText("Шпиндель отлива");
    expect(who(await bag(tab, id)).revision).toBe(2);
  } finally {
    releaseFirst();
    await tab.close();
  }
});
test("an absent profile session or failed preflight never confirms a previously submitted command", async ({
  page,
}) => {
  const id = await stock(page, 1);
  await open(page);
  let captured;
  await page.route("**/equipment/equip", async (r) => {
    captured = r.request().headers()["idempotency-key"];
    expect((await r.fetch()).status()).toBe(200);
    await r.abort("connectionreset");
  });
  await page.getByRole("button", { name: /Тростник тактовщика/ }).click();
  await action(page, "Надеть").click();
  await action(page, "Подтвердить").click();
  await expect(action(page, "Проверить и повторить")).toBeEnabled();
  await page.unroute("**/equipment/equip");
  // Inject only transport failures; the original server mutation and eventual replay both use real Go + PG.
  await page.route("**/profile/equipment", (r) =>
    r.fulfill({ status: 404, json: { error: { code: "resource_not_owned" } } }),
  );
  await action(page, "Проверить и повторить").click();
  await expect(action(page, "Проверить и повторить")).toBeEnabled();
  expect(
    await page.evaluate(
      (o) => JSON.parse(localStorage.getItem("ember:equipment:v1:" + o)).key,
      id,
    ),
  ).toBe(captured);
  await page.unroute("**/profile/equipment");
  await page.route("**/profile/equipment", (r) =>
    r.fulfill({ status: 401, json: { error: { code: "unauthenticated" } } }),
  );
  await action(page, "Проверить и повторить").click();
  await expect(action(page, "Проверить активный профиль")).toBeVisible();
  expect(
    await page.evaluate(
      (o) => JSON.parse(localStorage.getItem("ember:equipment:v1:" + o)).key,
      id,
    ),
  ).toBe(captured);
  await page.unroute("**/profile/equipment");
  await action(page, "Проверить активный профиль").click();
  await action(page, "Проверить и повторить").click();
  await expect(page.locator(".eq-detail")).toContainText("Тростник тактовщика");
  expect(who(await bag(page, id)).revision).toBe(1);
});
test("open equipped hero through Classic collection and return to the same hero; level preview is base-only", async ({
  page,
}, info) => {
  const id = await stock(page, 1);
  await page.goto("/#collection");
  const card = page.locator(".crew-tile").filter({ hasText: "Вей" });
  await card.click();
  await expect(page.locator(".crew-detail h2")).toHaveText("Вей");
  await page.getByRole("link", { name: "Снаряжение", exact: true }).click();
  await expect(page.getByRole("combobox", { name: "Герой" })).toHaveValue(
    "vey",
  );
  await expect(page.locator(".eq-character img")).toBeVisible();
  await expect
    .poll(() =>
      page.locator(".eq-character img").evaluate((x) => x.naturalWidth),
    )
    .toBeGreaterThan(0);
  expect(
    await page.evaluate(() =>
      performance
        .getEntriesByType("resource")
        .filter((r) => r.name.includes("/art/hero-detail/"))
        .every((r) => r.name.endsWith("/vey.webp")),
    ),
  ).toBe(true);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(
    page.viewportSize().width,
  );
  await info.attach("Экран героя и четыре слота", {
    body: await page.screenshot(),
    contentType: "image/png",
  });
  await equip(page, "Тростник тактовщика");
  await page.getByRole("link", { name: "‹ Герой" }).click();
  await expect(page.locator(".crew-detail h2")).toHaveText("Вей");
  await page.getByRole("button", { name: "Повысить уровень" }).click();
  await expect(
    page.getByRole("dialog", { name: "Улучшение героя" }),
  ).toContainText("База уровня · без снаряжения");
  expect(who(await bag(page, id)).items).toHaveLength(1);
});

async function verifyControls(page, selectors, info, name) {
  const values = await page.evaluate((selectors) => {
    const rgb = (s) =>
      s
        .match(/rgb\(\d+,\s*\d+,\s*\d+\)/g)
        ?.map((c) => c.match(/\d+/g).map(Number)) ?? [];
    const luminance = (c) =>
      c
        .map((x) => x / 255)
        .map((x) => (x <= 0.04045 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4))
        .reduce((sum, x, i) => sum + x * [0.2126, 0.7152, 0.0722][i], 0);
    const contrast = (a, b) => {
      const [x, y] = [luminance(a), luminance(b)].sort((a, b) => a - b);
      return (y + 0.05) / (x + 0.05);
    };
    return selectors.map((selector) => {
      const e = document.querySelector(selector);
      if (!e) throw Error(selector);
      const css = getComputedStyle(e),
        fore = rgb(css.color)[0];
      const backgrounds = rgb(css.backgroundImage).concat(
        rgb(css.backgroundColor),
      );
      if (!fore || !backgrounds.length)
        throw Error("Missing actual colors " + selector);
      const box = e.getBoundingClientRect();
      return {
        selector,
        height: box.height,
        width: box.width,
        minimumContrast: Math.min(...backgrounds.map((b) => contrast(fore, b))),
      };
    });
  }, selectors);
  expect(
    values.every(
      (x) => x.minimumContrast >= 4.5 && x.height >= 44 && x.width >= 44,
    ),
    JSON.stringify(values),
  ).toBe(true);
  const audit = await new AxeBuilder({ page })
    .include(".eq-workshop")
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
    .analyze();
  await info.attach(name + " · contrast", {
    body: JSON.stringify(values),
    contentType: "application/json",
  });
  await info.attach(name + " · axe", {
    body: JSON.stringify(audit.violations),
    contentType: "application/json",
  });
  expect(
    audit.violations.map((v) => ({
      id: v.id,
      nodes: v.nodes.map((n) => n.target),
    })),
  ).toEqual([]);
  await info.attach(name, {
    body: await page.screenshot(),
    contentType: "image/png",
  });
}
test("empty inventory, selected controls and confirmations meet WCAG and touch geometry", async ({
  page,
}, info) => {
  await guest(page);
  await open(page);
  await expect(page.locator(".eq-bag a")).toBeVisible();
  await verifyControls(
    page,
    [
      ".eq-bag a",
      ".eq-slots button[aria-pressed=true]",
      ".eq-tabs button[aria-pressed=true]",
    ],
    info,
    "Пустая сумка",
  );
  const id = await guest(page);
  expect((await play(page, id, "stage-1-1")).firstClear).toBe(true);
  await page.reload();
  await page.getByRole("button", { name: /Тростник тактовщика/ }).click();
  await verifyControls(
    page,
    [".eq-bag button[aria-pressed=true]", ".eq-detail>button:first-of-type"],
    info,
    "Выбор предмета",
  );
  await action(page, "Надеть").click();
  await verifyControls(
    page,
    [".eq-confirm button:first-of-type", ".eq-confirm button:last-of-type"],
    info,
    "Подтверждение предмета",
  );
  await action(page, "Отмена").click();
  expect(who(await bag(page, id)).items).toHaveLength(0);
});
