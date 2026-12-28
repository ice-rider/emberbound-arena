import { test, expect } from "@playwright/test";
import { provision } from "./fixture.mjs";

const route = "/api/v1/";
const battle = "campaign/battles",
  chest = "profile/idle",
  wallet = "profile/wallet";
const hero = "profile/heroes/vey/upgrade",
  guest = "session/guest";
const squad = {
  nodeId: "stage-1-1",
  formation: ["orra", "vey", "iven", "saeli", "kirsa"].map((heroId, i) => ({
    slot: i + 1,
    heroId,
  })),
};

function guestClient(origin) {
  let cookie;
  return async (method, path, { key, quote, body, status = 200 } = {}) => {
    const headers = {};
    if (cookie) headers.Cookie = cookie;
    if (key) headers["Idempotency-Key"] = key;
    if (quote) headers["X-Upgrade-Quote"] = quote;
    if (body) headers["Content-Type"] = "application/json";
    const r = await fetch(origin + route + path, {
      method,
      headers,
      body: body && JSON.stringify(body),
    });
    const raw = await r.text();
    expect(r.status, method + " " + path).toBe(status);
    if (r.headers.has("Set-Cookie"))
      cookie = r.headers.get("Set-Cookie").split(";")[0];
    return { raw, value: JSON.parse(raw) };
  };
}
const state = (map, id) => map.nodes.find((n) => n.id === id)?.status;
const vey = (result) =>
  result.battle.initialFighters.find((f) => f.fighterId === "a.vey");
const firstHit = (result) =>
  result.battle.events.find(
    (e) => e.kind === "damage" && e.actor === "a.vey" && e.skill === "basic",
  )?.amount;

test("Two guests: earned growth survives a capped idle window, cache loss and a cold restart", async ({}, info) => {
  const box = await provision();
  const a = guestClient(box.origin),
    b = guestClient(box.origin);
  let profileA, profileB, first, claimed, upgrade, quote;
  const evidence = {};
  try {
    await test.step("Start two isolated guest sessions with empty wallets", async () => {
      profileA = (await a("POST", guest, { status: 201 })).value;
      profileB = (await b("POST", guest, { status: 201 })).value;
      expect(profileA.id).not.toBe(profileB.id);
      for (const player of [a, b]) {
        expect((await player("GET", wallet)).value.coins).toBe("0");
        expect((await player("GET", chest)).value).toMatchObject({
          coins: "0",
          coinsPerHour: 120,
          capSeconds: 36000,
        });
      }
    });
    await test.step("Win a five-on-five fight after one base-rate hour; only A unlocks the next stage", async () => {
      box.advance(3600);
      first = await a("POST", battle, { key: "cycle-clear", body: squad });
      expect(first.value).toMatchObject({
        firstClear: true,
        coinsGranted: 40,
        battle: { outcome: "attacker_win" },
      });
      expect(first.value.battle.initialFighters).toHaveLength(10);
      expect(vey(first.value).maxHp).toBe(890);
      const mapA = (await a("GET", "campaign")).value,
        mapB = (await b("GET", "campaign")).value;
      expect(state(mapA, "stage-1-2")).toBe("available");
      expect(state(mapB, "stage-1-2")).toBe("locked");
      expect((await a("GET", chest)).value).toMatchObject({
        coins: "120",
        coinsPerHour: 132,
      });
      expect((await b("GET", chest)).value.coinsPerHour).toBe(120);
    });
    await test.step("At 13h only the first 10h count: 120 + 9 × 132, then claim and upgrade", async () => {
      box.advance(12 * 3600);
      const preview = (await a("GET", chest)).value;
      expect(preview).toMatchObject({
        coins: "1308",
        coinsPerHour: 132,
        elapsedSeconds: 36000,
        capSeconds: 36000,
      });
      expect((await b("GET", chest)).value.coins).toBe("1200");
      claimed = await a("POST", chest + "/claim", { key: "cycle-claim" });
      expect(claimed.value.claimedCoins).toBe("1308");
      const before = (await a("GET", hero)).value;
      expect(before).toMatchObject({
        level: 1,
        coins: "1348",
        next: { level: 2, cost: "45" },
      });
      quote = before.next.quote;
      upgrade = await a("POST", hero, { key: "cycle-upgrade", quote });
      expect(upgrade.value).toMatchObject({
        level: 2,
        coins: "1303",
        stats: before.next.stats,
      });
      Object.assign(evidence, {
        capHours: 10,
        simulatedHours: 13,
        claim: 1308,
        firstClear: 40,
        upgradeCost: 45,
      });
    });
    await test.step("Flush and stop the private Redis, restart PostgreSQL and API, resume both guests", async () => {
      await box.flushAndStopCache();
      await box.restart();
      expect((await a("POST", guest)).value).toEqual(profileA);
      expect((await b("POST", guest)).value).toEqual(profileB);
      for (const [player, coins, level, node] of [
        [a, "1303", 2, "cleared"],
        [b, "0", 1, "available"],
      ]) {
        expect((await player("GET", wallet)).value.coins).toBe(coins);
        expect((await player("GET", hero)).value.level).toBe(level);
        expect(
          state((await player("GET", "campaign")).value, "stage-1-1"),
        ).toBe(node);
      }
    });
    await test.step("Replay the original receipts, then fight again with the paid upgrade and no new reward", async () => {
      for (const [path, opts, previous] of [
        [battle, { key: "cycle-clear", body: squad }, first],
        [chest + "/claim", { key: "cycle-claim" }, claimed],
        [hero, { key: "cycle-upgrade", quote }, upgrade],
      ])
        expect(
          (await a("POST", path, opts)).raw === previous.raw,
          path + " exact receipt",
        ).toBe(true);
      const next = (
        await a("POST", battle, { key: "cycle-revisit", body: squad })
      ).value;
      expect(next).toMatchObject({
        firstClear: false,
        coinsGranted: 0,
        battle: { outcome: "attacker_win" },
      });
      expect(vey(next).maxHp).toBe(970);
      expect(firstHit(next)).toBeGreaterThan(firstHit(first.value));
      box.advance(3600);
      expect((await a("GET", chest)).value).toMatchObject({
        coins: "132",
        coinsPerHour: 132,
      });
      expect((await a("GET", wallet)).value.coins).toBe("1303");
      Object.assign(evidence, {
        before: { hp: 890, firstDamage: firstHit(first.value) },
        after: { hp: 970, firstDamage: firstHit(next) },
        walletA: "1303",
        walletB: "0",
        receiptsReplayed: 3,
        redis: "flushed and offline",
        postgres: "restarted",
      });
      await info.attach(
        "Verified daily-cycle facts (no credentials or player data)",
        {
          body: JSON.stringify(evidence, null, 2),
          contentType: "application/json",
        },
      );
    });
  } finally {
    await box.close();
  }
});
