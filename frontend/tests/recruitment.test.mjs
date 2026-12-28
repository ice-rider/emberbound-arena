import { expect, it, vi, afterEach } from "vitest";
import {
  journal,
  preview,
  redeem,
  validOffer,
} from "../src/features/recruitment/index.ts";
const ids = ["avren", "liora", "veskar"],
  quote = "a".repeat(64),
  draw = { poolVersion: "shoal.v1", mode: "draw" };
const offer = {
  ...draw,
  quote,
  tickets: 1,
  misses: 0,
  choiceRequired: false,
  newBp: 10000,
  entries: ids.map((heroId, i) => ({
    heroId,
    bp: [4000, 3500, 2500][i],
    owned: false,
    copies: 0,
  })),
  drawCost: 1,
  choiceCost: 3,
  selectable: ids,
};
const storage = () => {
  const m = new Map();
  return {
    getItem: (k) => m.get(k) ?? null,
    setItem: (k, v) => m.set(k, v),
    removeItem: (k) => m.delete(k),
  };
};
afterEach(() => vi.unstubAllGlobals());
it("refuses an inconsistent guaranteed-choice offer, not just malformed JSON", () => {
  const guaranteed = {
    ...offer,
    misses: 2,
    choiceRequired: true,
    choiceCost: 1,
    newBp: 6000,
    entries: offer.entries.map((e, i) => ({
      ...e,
      owned: i === 0,
      copies: i === 0 ? 2 : 0,
    })),
    selectable: ids.slice(1),
  };
  expect(validOffer(guaranteed)).toBe(true);
  expect(validOffer({ ...guaranteed, newBp: 10000 })).toBe(false);
  expect(validOffer({ ...guaranteed, selectable: ids })).toBe(false);
  expect(validOffer({ ...guaranteed, choiceRequired: false })).toBe(false);
});
it("a late receipt cannot erase a later confirmation or another owner's retry", () => {
  const s = storage(),
    a = journal("ownerA", s),
    old = a.begin(quote, draw),
    tab = journal("ownerA", s),
    b = journal("ownerB", s);
  expect(tab.read()).toEqual(old);
  expect(b.read()).toBeNull();
  expect(a.clear(old)).toBe(true);
  const current = tab.begin("b".repeat(64), {
    ...draw,
    mode: "choose",
    heroId: "liora",
  });
  expect(a.clear(old)).toBe(false);
  expect(a.clear({ ...current, quote })).toBe(false);
  expect(b.clear(current)).toBe(false);
  expect(a.read()).toEqual(current);
});
it("retry reuses the quoted intent and owner; receipt must match the chosen hero", async () => {
  const p = journal("owner", storage()).begin(quote, {
    poolVersion: "shoal.v1",
    mode: "choose",
    heroId: "liora",
  });
  const ok = {
    ...p.intent,
    ticketsSpent: 3,
    tickets: 0,
    outcome: "new",
    grant: { kind: "hero_level_1", units: 1 },
    missesBefore: 0,
    missesAfter: 0,
  };
  const fetch = vi
    .fn()
    .mockResolvedValueOnce(Response.json(offer))
    .mockRejectedValueOnce(Error("offline"))
    .mockResolvedValueOnce(Response.json(ok))
    .mockResolvedValueOnce(Response.json({ ...ok, heroId: "avren" }));
  vi.stubGlobal("fetch", fetch);
  expect(await preview("owner")).toEqual(offer);
  await expect(redeem(p)).rejects.toThrow("offline");
  expect(await redeem(p)).toEqual(ok);
  expect(fetch.mock.calls[1]).toEqual(fetch.mock.calls[2]);
  expect(fetch.mock.calls[2][1].headers).toMatchObject({
    "X-Expected-Profile": "owner",
    "X-Recruitment-Quote": quote,
    "Idempotency-Key": p.key,
  });
  await expect(redeem(p)).rejects.toThrow("квитанция");
});
