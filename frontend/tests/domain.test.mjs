import { describe, expect, it } from "vitest";
import { readRoute } from "../src/shared/routes.ts";
import { rotateVanguard } from "../src/engine/squad.ts";
import { startingParty } from "../src/entities/party/index.ts";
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

describe("vanguard", () => {
  it("moves exactly one scout to the rear without changing its input", () => {
    const source = Object.freeze(["a", "b", "c"]);
    expect(rotateVanguard(source)).toEqual(["b", "c", "a"]);
    expect(source).toEqual(["a", "b", "c"]);
  });
  it.each([[], ["Эйра"]].map((line) => [line]))(
    "preserves empty and single-member lines as new arrays",
    (line) => {
      const rotated = rotateVanguard(line);
      expect(rotated).toEqual(line);
      expect(rotated).not.toBe(line);
    },
  );
  it("wraps in order without sharing session state or leaking mutable roster arrays", () => {
    const active = createFormation();
    const untouched = createFormation();
    active.members().pop();
    expect(active.members()).toEqual(startingParty);
    const leaders = [];
    for (let i = 0; i < startingParty.length; i++) {
      active.advance();
      leaders.push(active.members()[0].name);
    }
    expect(leaders).toEqual(["Ольв", "Мирра", "Эйра"]);
    expect(untouched.members()).toEqual(startingParty);
    expect(active.members()).toEqual(startingParty);
  });
});
