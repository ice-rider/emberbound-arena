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
  let cookie, expectedProfile;
  return async (
    method,
    path,
    { key, quote, body, profile = expectedProfile, status = 200 } = {},
  ) => {
    const headers = {};
    if (cookie) headers.Cookie = cookie;
    if (key) headers["Idempotency-Key"] = key;
    if (profile && (key || method === "GET"))
      headers["X-Expected-Profile"] = profile;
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
    const value = JSON.parse(raw);
    if (path === guest && method === "POST" && r.ok) expectedProfile = value.id;
    return { raw, value };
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
    await test.step("A stale tab for A cannot mutate B after its browser switches to B's cookie", async () => {
      // The old tab retains the intent, owner UUID and keys while the browser now
      // sends B's real cookie. Never infer ownership from the cookie alone here.
      // Test both stale replays and fresh keys; B has a capped but unclaimed chest.
      for (const [path, opts] of [
        [battle, { key: "cycle-clear", body: squad }],
        [chest + "/claim", { key: "cycle-claim" }],
        [hero, { key: "cycle-upgrade", quote }],
      ]) {
        for (const suffix of ["", "-new"]) {
          const stale = await b("POST", path, {
            ...opts,
            key: opts.key + suffix,
            profile: profileA.id,
            status: 409,
          });
          expect(stale.value).toMatchObject({
            error: { code: "profile_changed" },
          });
        }
      }
      expect((await b("GET", wallet)).value.coins).toBe("0");
      expect((await b("GET", chest)).value).toMatchObject({
        coins: "1200",
        coinsPerHour: 120,
      });
      expect((await b("GET", hero)).value).toMatchObject({ level: 1 });
      expect(state((await b("GET", "campaign")).value, "stage-1-1")).toBe(
        "available",
      );
      expect(state((await b("GET", "campaign")).value, "stage-1-2")).toBe(
        "locked",
      );
      // Optional guard on reads prevents a stale tab rendering B's private data.
      for (const path of [
        "profile",
        "profile/inventory",
        wallet,
        "campaign",
        chest,
        hero,
      ]) {
        const stale = await b("GET", path, {
          profile: profileA.id,
          status: 409,
        });
        expect(stale.value).toMatchObject({
          error: { code: "profile_changed" },
        });
      }
      Object.assign(evidence, { staleReadsBlocked: 6 });
      // A can replay all its receipts; B can perform the same intent and keys for
      // itself afterwards. This proves rejected requests left no B receipts.
      const bBattle = await b("POST", battle, {
        key: "cycle-clear",
        body: squad,
      });
      expect(bBattle.value).toMatchObject({
        firstClear: true,
        coinsGranted: 40,
      });
      const bClaim = await b("POST", chest + "/claim", { key: "cycle-claim" });
      expect(bClaim.value.claimedCoins).toBe("1200");
      const bPreview = (await b("GET", hero)).value;
      const bUpgrade = await b("POST", hero, {
        key: "cycle-upgrade",
        quote: bPreview.next.quote,
      });
      expect(bUpgrade.value).toMatchObject({ level: 2, coins: "1195" });
      Object.assign(evidence, {
        staleRequestsBlocked: 6,
        walletBBeforeOwnCommands: "0",
        walletBAfterOwnCommands: "1195",
      });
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
      expect((await b("GET", wallet)).value.coins).toBe("1195");
      Object.assign(evidence, {
        before: { hp: 890, firstDamage: firstHit(first.value) },
        after: { hp: 970, firstDamage: firstHit(next) },
        walletA: "1303",
        walletB: (await b("GET", wallet)).value.coins,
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
