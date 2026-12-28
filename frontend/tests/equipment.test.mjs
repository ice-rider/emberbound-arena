import { it, expect, vi, afterEach } from "vitest";
import {
  record,
  current,
  settle,
  compare,
  restriction,
} from "../src/features/equipment/index.ts";
afterEach(() => vi.unstubAllGlobals());
it("pending journal refuses a second action and settles only the exact owner, key, route and payload", async () => {
  const entries = new Map();
  vi.stubGlobal("localStorage", {
    getItem: (k) => entries.get(k) ?? null,
    setItem: (k, v) => entries.set(k, v),
    removeItem: (k) => entries.delete(k),
  });
  vi.stubGlobal("navigator", { locks: { request: (_name, fn) => fn() } });
  const command = {
    route: "ascend",
    intent: { heroId: "vey", quote: "offer1" },
  };
  const p = await record("ownerA", command);
  await expect(record("ownerA", command)).rejects.toThrow();
  for (const wrong of [
    { ...p, owner: "ownerB" },
    { ...p, key: "another" },
    { ...p, route: "starter-copy" },
    { ...p, intent: { ...p.intent, quote: "changed" } },
  ])
    await settle(wrong);
  expect(current("ownerA")).toEqual(p);
  await settle(p);
  expect(current("ownerA")).toBeNull();
});
it("comparison removes old slot before adding the candidate and clamps the complete loadout", () => {
  const rules = {
    capsBps: { attack: [-1500, 2000] },
    items: [
      { id: "old", bps: { attack: -1000 } },
      { id: "kept", bps: { attack: 1000 } },
      { id: "new", bps: { attack: 1600 } },
    ],
  };
  const hero = {
    items: [
      { slot: "grip", definitionId: "old" },
      { slot: "seal", definitionId: "kept" },
    ],
  };
  expect(compare(rules, hero, "grip", rules.items[2])).toEqual([
    { stat: "attack", before: 0, after: 2000 },
  ]);
  expect(compare(rules, hero, "grip", undefined)[0].after).toBe(1000);
});
it("foreign worn instances, rank-locked slots, class and version mismatch are not actionable", () => {
  const r = {
    equipmentVersion: "current",
    items: [{ id: "i", minRank: 1, slot: "seal", classes: ["weaver"] }],
    classes: { weaver: ["mender"] },
    heroes: [
      { heroId: "a", role: "mender" },
      { heroId: "b", role: "raider" },
    ],
    ranks: [
      { rank: 0, openedSlots: [] },
      { rank: 1, openedSlots: ["seal"] },
    ],
  };
  const item = { definitionId: "i", definitionVersion: "current" },
    h = { heroId: "a", rank: 1 };
  expect(restriction(r, h, item)).toBe("");
  for (const [hero, i] of [
    [h, { ...item, equippedBy: "b" }],
    [{ ...h, rank: 0 }, item],
    [{ ...h, heroId: "b" }, item],
    [h, { ...item, definitionVersion: "unknown" }],
  ])
    expect(restriction(r, hero, i)).not.toBe("");
});
