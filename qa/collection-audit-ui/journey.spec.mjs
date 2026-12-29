import { test, expect } from "@playwright/test";
import { execFileSync, spawn } from "node:child_process";
import { once } from "node:events";
import { resolve } from "node:path";
import { randomUUID } from "node:crypto";

const base = "http://127.0.0.1:4197";
const campaign = "/api/v1/campaign/battles";
const equipment = "/api/v1/profile/equipment";
const recruitment = "/api/v1/profile/recruitment";
const wallet = "/api/v1/profile/wallet";
const firstTeam = ["orra", "vey", "iven", "saeli", "kirsa"];
const thirdTeam = ["brannoc", "orra", "tovrin", "neme", "elun"];
const formation = (team) =>
  team.map((heroId, index) => ({ slot: index + 1, heroId }));
const dsn = process.env.COLLECTION_AUDIT_TEST_DSN;
const tables = [
  "guest_heroes",
  "guest_campaign_clears",
  "guest_campaign_battles",
  "guest_idle_cursors",
  "resource_commands",
  "resource_lines",
  "resource_wallets",
  "guest_equipment_instances",
  "guest_equipped_items",
  "guest_ticket_grants",
  "guest_recruitment",
  "guest_hero_copies",
  "guest_starter_copy_choices",
  "guest_practice_state",
  "guest_practice_slots",
  "guest_practice_battles",
];

function sql(q) {
  return execFileSync("psql", ["-XAt", "-v", "ON_ERROR_STOP=1", dsn, "-c", q], {
    encoding: "utf8",
  }).trim();
}
function snapshot(owner) {
  expect(owner).toMatch(/^[a-f0-9-]{36}$/);
  return sql(
    tables
      .map(
        (t) =>
          `SELECT '${t}',md5(COALESCE(string_agg(to_jsonb(r)::text,'|' ORDER BY to_jsonb(r)::text),'')) FROM ${t} r WHERE profile_id='${owner}'`,
      )
      .join(" UNION ALL "),
  );
}
function ledger(owner) {
  return sql(`SELECT command_key,delta,balance_after FROM resource_lines
    JOIN resource_commands USING(profile_id,command_key)
    WHERE profile_id='${owner}' ORDER BY created_at,command_key,line_no`).split(
    "\n",
  );
}
function headers(owner, key) {
  return {
    "content-type": "application/json",
    "x-expected-profile": owner,
    "idempotency-key": key,
  };
}
async function guest(page) {
  const r = await page.request.post("/api/v1/session/guest");
  expect(r.status()).toBe(201);
  return (await r.json()).id;
}
async function get(page, path, owner) {
  const r = await page.request.get(path, {
    headers: { "X-Expected-Profile": owner },
  });
  expect(r.status()).toBe(200);
  return r.json();
}
async function launch() {
  const process = spawn(resolve("out/bin/guest-api"), [], {
    cwd: resolve(".."),
    stdio: "ignore",
    env: {
      ...globalThis.process.env,
      HTTP_ADDR: "127.0.0.1:4197",
      DATABASE_URL: dsn,
      FRONTEND_DIST: resolve("../frontend/dist"),
      BATTLE_CATALOG_PATH: resolve("../content/catalog/v1/roster.json"),
      CAMPAIGN_CATALOG_PATH: resolve("../content/campaign/v1/campaign.json"),
    },
  });
  const stop = async () => {
    if (process.exitCode !== null || process.signalCode !== null) return;
    const exited = once(process, "exit");
    process.kill("SIGTERM");
    await exited;
  };
  try {
    await expect
      .poll(
        async () => {
          if (process.exitCode !== null || process.signalCode !== null)
            throw Error("Real API exited");
          try {
            return (await fetch(base + "/readyz")).status;
          } catch {
            return 0;
          }
        },
        { timeout: 10000 },
      )
      .toBe(200);
    return stop;
  } catch (error) {
    await stop();
    throw error;
  }
}
function record(request, body) {
  const h = Object.fromEntries(
    Object.entries(request.headers()).filter(([k]) =>
      [
        "content-type",
        "x-expected-profile",
        "idempotency-key",
        "x-upgrade-quote",
        "x-recruitment-quote",
      ].includes(k),
    ),
  );
  expect(h["idempotency-key"]).toBeTruthy();
  return {
    path: new URL(request.url()).pathname,
    headers: h,
    data: request.postData(),
    body,
  };
}
async function uiCommand(page, path, action, receipts) {
  const pending = page.waitForResponse(
    (r) => r.url().endsWith(path) && r.request().method() === "POST",
  );
  await action();
  const response = await pending;
  expect(response.status()).toBe(200);
  const body = await response.text();
  receipts.push(record(response.request(), body));
  return JSON.parse(body);
}
async function setupClear(page, owner, n, receipts) {
  const key = randomUUID(),
    data = JSON.stringify({
      nodeId: `stage-1-${n}`,
      formation: formation(firstTeam),
    });
  const h = headers(owner, key);
  const r = await page.request.post(campaign, { headers: h, data });
  expect(r.status()).toBe(200);
  const body = await r.text(),
    parsed = JSON.parse(body);
  expect(parsed.firstClear).toBe(true);
  expect(parsed.battle.outcome).toBe("attacker_win");
  expect(parsed.coinsGranted).toBe(n === 1 ? 40 : 48);
  receipts.push({ path: campaign, headers: h, data, body });
}
async function setTeam(page, team) {
  await page.getByRole("link", { name: "Состав", exact: true }).click();
  for (const [i, id] of team.entries()) {
    const slot = page.locator(`[data-slot="${i}"]`);
    if ((await slot.getAttribute("data-hero")) === id) continue;
    await page.locator(`.muster-pick[data-hero="${id}"]`).click();
    await slot.click();
    await expect(slot).toHaveAttribute("data-hero", id);
  }
  await page.getByRole("link", { name: "Карта", exact: true }).click();
}
async function battleOnMap(page, node, receipts, info, label) {
  await page.locator(`[data-node="${node}"]`).click();
  const r = await uiCommand(
    page,
    campaign,
    () => page.locator(".exp-fight").click(),
    receipts,
  );
  expect(r.battle.initialFighters).toHaveLength(10);
  expect(r.battle.events.length).toBeGreaterThan(0);
  await expect(page.locator(".eb-arena canvas")).toBeVisible();
  await expect(page.locator(".eb-party .eb-portrait")).toHaveCount(5);
  await expect(page.locator(".eb-party progress")).toHaveCount(10);
  const names = await page.locator(".eb-party b").allTextContents();
  expect(names).toHaveLength(5);
  for (const name of names) expect(name).toMatch(/[А-Яа-яЁё]/u);
  if (
    r.battle.initialFighters.some(
      (f) => f.heroId === "avren" && f.side === "attacker",
    )
  )
    expect(names).toContain("Аврен");
  await info.attach(label, {
    body: await page.screenshot(),
    contentType: "image/png",
  });
  await page.locator('[data-do="speed"]').click();
  const result = page.getByRole("dialog", { name: "Итог боя" });
  await expect(result).toBeVisible({
    timeout: Math.ceil((r.battle.endTick * r.battle.tickMs) / 2 + 15000),
  });
  await expect(result).toContainText(
    r.firstClear
      ? "Первая победа: +" + r.coinsGranted
      : "Награда за этот бой: " + r.coinsGranted,
  );
  await result.getByRole("button", { name: "На карту похода" }).click();
  return r;
}

test("Earned ticket → elective recruit → equipped new fighter → actual 5×5 → exact restart", async ({
  page,
  browser,
}, info) => {
  let stop = await launch();
  const other = await browser.newContext({ baseURL: base });
  try {
    const peer = await other.newPage();
    const A = await guest(page),
      B = await guest(peer);
    const untouchedB = snapshot(B),
      receipts = [];
    let item, last;
    await test.step("Two actual preliminary first clears, then play the third encounter through native map and replay", async () => {
      await setupClear(page, A, 1, receipts);
      await setupClear(page, A, 2, receipts);
      await page.goto("/");
      await setTeam(page, thirdTeam);
      const r = await battleOnMap(
        page,
        "stage-1-3",
        receipts,
        info,
        "Native gameplay earning the third ticket",
      );
      expect(r.firstClear).toBe(true);
      expect(r.coinsGranted).toBe(48);
      expect((await get(page, recruitment, A)).tickets).toBe(3);
      expect((await get(page, wallet, A)).coins).toBe("136");
    });
    await test.step("Choose Avren using earned tickets; recover actual committed receipt without a repeated draw", async () => {
      await page.getByRole("link", { name: "Герои", exact: true }).click();
      await page.getByRole("button", { name: "Призыв", exact: true }).click();
      const choose = page.getByRole("button", { name: /Выбрать за .*Аврен/ });
      await expect(choose).toBeEnabled();
      await choose.click();
      const attempts = [];
      await page.route("**/profile/recruitment", async (route) => {
        if (route.request().method() !== "POST") return route.continue();
        const r = await route.fetch();
        expect(r.status()).toBe(200);
        attempts.push(record(route.request(), await r.text()));
        if (attempts.length === 1) return route.abort("connectionreset");
        await route.fulfill({ response: r });
      });
      await page.getByRole("button", { name: /^Подтвердить за/ }).click();
      await expect(
        page.getByRole("button", { name: "Повторить подтверждение" }),
      ).toBeVisible();
      await page.reload();
      await page
        .getByRole("button", { name: "Повторить подтверждение" })
        .click();
      await expect(page.locator(".crew-receipt")).toContainText("Новый герой");
      expect(attempts).toHaveLength(2);
      expect(attempts[1]).toEqual(attempts[0]);
      receipts.push(attempts[0]);
      await page.unroute("**/profile/recruitment");
      expect(JSON.parse(attempts[0].body)).toMatchObject({
        heroId: "avren",
        outcome: "new",
        ticketsSpent: 3,
        tickets: 0,
      });
      await page.reload();
      await page.locator('[data-crew-hero="avren"] button').click();
      await expect(page.locator(".crew-detail")).toBeVisible();
      await info.attach("Recruit owned in native collection", {
        body: await page.screenshot(),
        contentType: "image/png",
      });
    });
    await test.step("Equip an honestly earned item through the new hero panel and upgrade a teammate with earned coins", async () => {
      const inventory = await get(page, equipment, A);
      item = inventory.items.find((x) => x.definitionId === "braced-loop");
      expect(item).toBeTruthy();
      await page.getByRole("link", { name: "Снаряжение" }).click();
      await expect(page.getByRole("combobox", { name: "Герой" })).toHaveValue(
        "avren",
      );
      await page.getByRole("button", { name: /Петля переплётчика/ }).click();
      await page.getByRole("button", { name: "Надеть", exact: true }).click();
      await uiCommand(
        page,
        equipment + "/equip",
        () =>
          page
            .getByRole("button", { name: "Подтвердить", exact: true })
            .click(),
        receipts,
      );
      await expect(
        page
          .getByRole("status")
          .filter({ hasText: "Операция подтверждена сервером." }),
      ).toBeVisible();
      expect(
        (await get(page, equipment, A)).heroes.find((h) => h.heroId === "avren")
          .items[0].instanceId,
      ).toBe(item.instanceId);
      await info.attach("Avren with the earned item", {
        body: await page.screenshot(),
        contentType: "image/png",
      });
      await page.getByRole("link", { name: "Состав", exact: true }).click();
      await page.locator('.muster-pick[data-hero="vey"]').click();
      await page.getByRole("button", { name: "Развитие" }).click();
      const dialog = page.getByRole("dialog", { name: "Улучшение героя" });
      await uiCommand(
        page,
        "/api/v1/profile/heroes/vey/upgrade",
        () =>
          dialog.getByRole("button", { name: "Улучшить · 45 мон." }).click(),
        receipts,
      );
      await expect(dialog.locator(".forge-note")).toHaveText(
        "Готово. Уровень 2.",
      );
      await dialog.getByRole("button", { name: "Закрыть" }).click();
    });
    await test.step("Deploy the new equipped hero in formation and observe real full battle replay", async () => {
      // A fresh tab with the real earned Avren must not pull the Shoal sheets
      // unless the reserve is shown in formation or deployed in an encounter.
      const cold = await browser.newContext({
        baseURL: base,
        storageState: { cookies: await page.context().cookies(), origins: [] },
      });
      try {
        const tab = await cold.newPage(),
          requests = [];
        tab.on("request", (r) => requests.push(new URL(r.url()).pathname));
        await tab.goto("/");
        await expect(tab.locator(".exp-patrol-unit")).toHaveCount(5);
        expect(requests.some((p) => p.includes("/shoal-v1/"))).toBe(false);
        expect(await tab.locator(".exp-count").innerText()).toBe("11");
        const mapRequests = [...requests];
        await tab.getByRole("link", { name: "Состав", exact: true }).click();
        await expect(
          tab.locator('.muster-pick[data-hero="avren"]'),
        ).toBeVisible();
        const formationExtras = requests
          .slice(mapRequests.length)
          .filter((p) => p.includes("/shoal-v1/"));
        expect([...new Set(formationExtras)].sort()).toEqual(
          ["heroes.webp", "manifest.json", "portraits.webp"]
            .map((p) => "/art/battle/shoal-v1/" + p)
            .sort(),
        );
        expect(requests.some((p) => p.includes("/hero-detail/"))).toBe(false);
        await info.attach(
          "Cold native map: owned Avren, starter-only deployment",
          {
            body: JSON.stringify({ mapRequests, formationExtras }),
            contentType: "application/json",
          },
        );
      } finally {
        await cold.close();
      }
      // The formation editor remains actual UI; no local-storage or state injection.
      await page.getByRole("link", { name: "Карта", exact: true }).click();
      await setTeam(page, ["avren", "vey", "iven", "saeli", "kirsa"]);
      last = await battleOnMap(
        page,
        "stage-1-1",
        receipts,
        info,
        "Native 5×5 with recruited hero and earned loadout",
      );
      expect(last.firstClear).toBe(false);
      expect(last.coinsGranted).toBe(0);
      expect(
        last.battle.initialFighters.find(
          (x) => x.heroId === "avren" && x.side === "attacker",
        ),
      ).toBeTruthy();
      const bid = last.battle.battleId;
      expect(bid).toMatch(/^b-[0-9a-f]{32}$/);
      const privateInput = JSON.parse(
        sql(
          `SELECT convert_from(snapshot,'UTF8') FROM guest_campaign_battles WHERE profile_id='${A}' AND battle_id='${bid}'`,
        ),
      );
      expect(privateInput.attackers.avren.loadout.items[0].instanceId).toBe(
        item.instanceId,
      );
      expect(privateInput.attackers.vey.level).toBe(2);
      expect(
        privateInput.fighters
          .filter((f) => f.ID.startsWith("a."))
          .map((f) => [f.ID, f.Slot])
          .sort(),
      ).toEqual(
        [
          ["a.avren", 1],
          ["a.vey", 2],
          ["a.iven", 3],
          ["a.saeli", 4],
          ["a.kirsa", 5],
        ].sort(),
      );
    });
    await test.step("Reconcile two independent players, exact debit/credits, rejection isolation and every receipt after actual restart", async () => {
      const expected = [
        [0, 40, 40],
        [1, 48, 88],
        [2, 48, 136],
        [5, -45, 91],
      ].map(([i, delta, balance]) =>
        [receipts[i].headers["idempotency-key"], delta, balance].join("|"),
      );
      expect(ledger(A)).toEqual(expected);
      expect((await get(page, wallet, A)).coins).toBe("91");
      expect(
        sql(`SELECT balance FROM resource_wallets WHERE profile_id='${A}'`),
      ).toBe("91");
      expect(
        sql(`SELECT count(*) FROM guest_ticket_grants WHERE profile_id='${A}'`),
      ).toBe("3");
      expect(
        sql(`SELECT spent FROM guest_recruitment WHERE profile_id='${A}'`),
      ).toBe("3");
      expect((await get(page, recruitment, A)).tickets).toBe(0);
      expect(snapshot(B)).toBe(untouchedB);
      const savedA = snapshot(A);
      for (const entry of receipts) {
        const denied = await peer.request.post(entry.path, {
          headers: entry.headers,
          data: entry.data ?? undefined,
        });
        expect(denied.status()).toBe(409);
        expect((await denied.json()).error.code).toBe("profile_changed");
      }
      expect(snapshot(B)).toBe(untouchedB);
      // The same key is legal for the actual other profile; it cannot reveal A's receipt.
      const source = receipts[0];
      const bHeaders = {
        ...source.headers,
        "x-expected-profile": B,
      };
      const peerWin = await peer.request.post(source.path, {
        headers: bHeaders,
        data: source.data,
      });
      expect(peerWin.status()).toBe(200);
      const peerBody = await peerWin.text();
      expect(JSON.parse(peerBody).battle.battleId).not.toBe(
        JSON.parse(source.body).battle.battleId,
      );
      expect(ledger(B)).toEqual([source.headers["idempotency-key"] + "|40|40"]);
      expect((await get(peer, wallet, B)).coins).toBe("40");
      expect((await get(peer, recruitment, B)).tickets).toBe(1);
      expect(snapshot(A)).toBe(savedA);
      const savedB = snapshot(B);
      await stop();
      stop = await launch();
      for (const entry of receipts) {
        const repeated = await page.request.post(entry.path, {
          headers: entry.headers,
          data: entry.data ?? undefined,
        });
        expect(repeated.status()).toBe(200);
        expect(await repeated.text()).toBe(entry.body);
      }
      const repeatedB = await peer.request.post(source.path, {
        headers: bHeaders,
        data: source.data,
      });
      expect(await repeatedB.text()).toBe(peerBody);
      expect(snapshot(A)).toBe(savedA);
      expect(snapshot(B)).toBe(savedB);
      await info.attach("Reconciled immutable ledger (A and B)", {
        contentType: "application/json",
        body: JSON.stringify(
          {
            A: {
              wallet: 91,
              lines: expected,
              ticketsEarned: 3,
              ticketsSpent: 3,
            },
            B: { wallet: 40, tickets: 1 },
            accepted: receipts.length + 1,
            staleOwnerRejections: receipts.length,
            bytesReplayed: receipts.reduce(
              (n, r) => n + Buffer.byteLength(r.body),
              Buffer.byteLength(peerBody),
            ),
            finalBattleEvents: last.battle.events.length,
            phase:
              "two real prelude battles plus two native animations, recruitment, equipment, upgrade and formation",
          },
          null,
          2,
        ),
      });
    });
  } finally {
    await other.close();
    await stop();
  }
});
