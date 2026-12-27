import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { readBattleResult } from "../src/engine/battle/read-result.ts";
import { Replay } from "../src/engine/battle/replay.ts";

const battle = JSON.parse(
  readFileSync(
    new URL("../../contracts/battle/v1/examples/result.json", import.meta.url),
    "utf8",
  ),
);
const values = (r) =>
  [...r.units.values()].map(({ fighterId, hp, energy }) => ({
    fighterId,
    hp,
    energy,
  }));
describe("public battle projection", () => {
  it("uses the immutable roster and only applies damage, healing and energy at their authoritative ticks", () => {
    const r = new Replay(readBattleResult(battle));
    expect(r.units.size).toBe(10);
    r.seek(999);
    expect(r.units.get("d1").hp).toBe(100);
    r.seek(1000);
    expect(r.units.get("d1").hp).toBe(82);
    expect(r.units.get("a1").energy).toBe(1000);
    r.seek(1700);
    expect(r.units.get("d1").hp).toBe(89);
    expect(r.outcome).toBeUndefined();
    r.seek(r.duration);
    expect(r.outcome).toBe("draw");
    expect(r.units.get("a1").energy).toBe(0);
    r.seek(0);
    expect(r.units.get("d1").hp).toBe(100);
    expect(r.cursor).toBe(0);
    expect(battle.initialFighters.find((f) => f.fighterId === "d1").hp).toBe(
      100,
    );
  });
  it("projects exactly the same state when paused, doubled, skipped or restarted", () => {
    const slow = new Replay(battle),
      fast = new Replay(battle);
    for (let t = 0; t < slow.duration + 16; t += 16) {
      slow.seek(t);
      if (t % 32 === 0) fast.seek(Math.min(fast.duration, t * 2));
    }
    fast.seek(fast.duration);
    expect(values(slow)).toEqual(values(fast));
    expect(slow.outcome).toBe(fast.outcome);
    const paused = values(fast);
    fast.seek(fast.time);
    expect(values(fast)).toEqual(paused);
    fast.reset();
    fast.seek(fast.duration);
    expect(values(fast)).toEqual(paused);
  });
  it("rejects unknown versions rather than presenting imaginary results", () => {
    expect(
      () => new Replay({ ...battle, contractVersion: "battle.future" }),
    ).toThrow(/Версия/);
  });
});

it("checks canonical negative fixtures and does not render malformed or private payloads", () => {
  for (const name of ["invalid-elimination-result", "invalid-private-result"]) {
    const payload = JSON.parse(
      readFileSync(
        new URL(
          "../../contracts/battle/v1/examples/" + name + ".json",
          import.meta.url,
        ),
        "utf8",
      ),
    );
    expect(() => readBattleResult(payload)).toThrow();
  }
  const malformed = structuredClone(battle);
  malformed.events[1].amount = 999;
  expect(() => readBattleResult(malformed)).toThrow();
});

it("POSTs only formation intent and does not replace a failed live battle with a winning fixture", async () => {
  const { simulateBattle } = await import("../src/shared/api/battle.ts");
  const { vi } = await import("vitest");
  const intent = {
    encounterId: "ford",
    formation: [{ slot: 1, heroId: "orra", hp: 99999 }],
  };
  const transport = vi.fn().mockResolvedValue(
    new Response(JSON.stringify({ error: { code: "simulation_busy" } }), {
      status: 503,
    }),
  );
  vi.stubGlobal("fetch", transport);
  try {
    await expect(simulateBattle(intent)).rejects.toThrow(/занят/);
    const [url, options] = transport.mock.calls[0];
    expect(url).toBe("/api/v1/battles/simulate");
    expect(JSON.parse(options.body)).toEqual({
      encounterId: "ford",
      formation: [{ slot: 1, heroId: "orra" }],
    });
    expect(transport).toHaveBeenCalledOnce();
  } finally {
    vi.unstubAllGlobals();
  }
});
