import { readFileSync } from "node:fs";
import { parseHTML } from "linkedom";
import { afterEach, expect, it, vi } from "vitest";
import { readBattleResult } from "../src/engine/battle/read-result.ts";
import { battleDebrief } from "../src/engine/battle/debrief.ts";
import { showDebrief } from "../src/widgets/battle-result/index.ts";

const golden = JSON.parse(
  readFileSync(
    new URL("../../contracts/battle/v2/examples/result.json", import.meta.url),
    "utf8",
  ),
);

afterEach(() => vi.unstubAllGlobals());

it("connects the first friendly loss to actual damage in that tick and the named cast to its recorded effect", () => {
  const r = readBattleResult(golden);
  const x = battleDebrief(r);
  expect(x.loss).toBeDefined();
  expect(r.events[x.loss.seq]).toBe(x.loss);
  expect(x.fighters.get(x.loss.target).side).toBe("attacker");
  expect(x.sources.length).toBeGreaterThan(0);
  expect(new Set(x.sources)).toEqual(
    new Set(
      r.events
        .filter(
          (e) =>
            e.kind === "damage" &&
            e.target === x.loss.target &&
            e.tick === x.loss.tick,
        )
        .map((e) => e.actor),
    ),
  );
  expect(r.events[x.signature.seq]).toBe(x.signature);
  expect(x.signature.skill).not.toBe("basic");
  expect(x.effects).toContain("shield");
});

// Hand-authored contract cases, not alternative routes, rewards or simulations.
const loss = structuredClone(golden);
loss.outcome = "defender_win";
for (const f of loss.initialFighters)
  f.side = f.side === "attacker" ? "defender" : "attacker";
const draw = {
  ...golden,
  events: [],
  endTick: 1800,
  outcome: "draw",
  reason: "time_limit",
};

it.each([
  ["Победа", golden],
  ["Поражение", loss],
  ["Ничья", draw],
])("announces the server outcome: %s", (title, raw) => {
  const { document, window } = parseHTML(
    "<html><head></head><body><main></main></body></html>",
  );
  vi.stubGlobal("document", document);
  window.HTMLElement.prototype.showModal = function () {
    this.open = true;
  };
  window.HTMLElement.prototype.close = function () {
    this.open = false;
  };
  const host = document.querySelector("main"),
    r = readBattleResult(raw),
    replay = vi.fn(),
    formation = vi.fn();
  const options = {
    replay,
    formation,
    arenaName: "Янтарная переправа",
    heroNames: { orra: "Орра" },
    skillNames: { "kiln-brace": "Опора горна" },
  };
  showDebrief(host, r, options);
  const dialog = host.querySelector('dialog[aria-label="Итог боя"]');
  expect(dialog.querySelector("h2").textContent).toBe(title);
  if (raw === draw)
    expect(dialog.textContent).toContain("Все союзники уцелели");
  else expect(dialog.textContent).toContain("Опора горна");
  [...dialog.querySelectorAll("button")]
    .find((b) => b.textContent === "Повтор")
    .click();
  expect(replay).toHaveBeenCalledOnce();
  expect(host.querySelector("dialog")).toBeNull();
  showDebrief(host, r, options);
  [...host.querySelectorAll("button")]
    .find((b) => b.textContent === "Изменить строй")
    .click();
  expect(formation).toHaveBeenCalledOnce();
});
