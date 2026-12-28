import { afterEach, expect, it, vi } from "vitest";
import { fetchUpgrade } from "../src/features/hero-upgrade/quote.ts";
const stats = {
  hp: 1,
  attack: 1,
  defense: 1,
  resistance: 1,
  rangeBands: 1,
  intervalTicks: 1,
};
const base = {
  heroId: "vey",
  progressionVersion: "progression.v1",
  level: 1,
  maxLevel: 10,
  stats,
  coins: "9007199254740992",
  canAfford: false,
  next: { level: 2, cost: "9007199254740993", quote: "a".repeat(64), stats },
};
afterEach(() => vi.unstubAllGlobals());
it("keeps precise currency and never authorizes malformed, inconsistent or free offers", async () => {
  for (const [data, ok] of [
    [base, true],
    [{ ...base, canAfford: true }, false],
    [{ ...base, next: { ...base.next, cost: "0" } }, false],
    [{ ...base, heroId: "someone-else" }, false],
    [{ ...base, level: 10, next: null }, true],
  ]) {
    vi.stubGlobal("fetch", async () => Response.json(data));
    if (ok)
      await expect(
        fetchUpgrade("vey", "00000000-0000-4000-8000-000000000001"),
      ).resolves.toEqual(data);
    else
      await expect(
        fetchUpgrade("vey", "00000000-0000-4000-8000-000000000001"),
      ).rejects.toThrow("Некорректный");
  }
});
