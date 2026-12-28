import { describe, expect, it } from "vitest";
import { readRoute } from "../src/shared/routes.ts";
import { readFileSync } from "node:fs";
const catalog = JSON.parse(
  readFileSync(
    new URL("../../content/catalog/v1/roster.json", import.meta.url),
  ),
);
import { createFormation } from "../src/features/formation/index.ts";
import { camp } from "../src/pages/camp/index.ts";
import { battle } from "../src/pages/battle/index.ts";
import { formation } from "../src/pages/formation/index.ts";

describe("field atlas routes", () => {
  it.each([camp, battle, formation])(
    "resolves the deep link to $scene",
    (entry) => {
      expect(readRoute("#" + entry.scene)).toBe(entry.scene);
      expect(entry.title.trim()).not.toBe("");
    },
  );
  it.each(["", "#", "#typo", "battle", "#../battle", "#Battle"])(
    "sends an invalid hash %s to camp",
    (hash) => {
      expect(readRoute(hash)).toBe("camp");
    },
  );
});

describe("formation rules", () => {
  it("swaps occupied positions atomically; moving a reservist keeps five unique heroes", () => {
    const team = createFormation(catalog),
      start = team.payload(),
      [a, b] = team.members();
    expect(team.deploy(b.heroId, 0)).toBe(true);
    expect(team.members().slice(0, 2)).toEqual([b, a]);
    expect(team.deploy(b.heroId, 0)).toBe(false);
    expect(team.deploy("unknown", 1)).toBe(false);
    expect(team.deploy(a.heroId, 5)).toBe(false);
    const reserve = catalog.heroes.find(
      (h) => !team.members().some((m) => m.heroId === h.heroId),
    );
    expect(team.deploy(reserve.heroId, 0)).toBe(true);
    expect(new Set(team.payload().map((p) => p.heroId)).size).toBe(5);
    expect(createFormation(catalog).payload()).toEqual(start);
    const edited = team.payload();
    team.selectEncounter(catalog.encounters[1].encounterId);
    expect(team.payload()).toEqual(edited);
    expect(team.encounter()).toBe(catalog.encounters[1]);
    for (const encounter of catalog.encounters) {
      team.reset(encounter.encounterId);
      expect(team.encounter().encounterId).toBe(encounter.encounterId);
      expect(team.payload()).toEqual(encounter.baseline);
    }
    expect(() =>
      createFormation({
        ...catalog,
        encounters: [{ baseline: [start[0], ...start.slice(0, 4)] }],
      }),
    ).toThrow();
  });
});
