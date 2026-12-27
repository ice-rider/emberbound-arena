import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

// Independent consumer smoke: same published JSON as Go golden, no server imports.
type Position = { x: number; y: number };
type Fighter = { fighterId: string; side: string; hp: number; energy: number; position: Position };
type Event =
  | { kind: "move"; actor: string; from: Position; to: Position }
  | { kind: "cast"; actor: string; skill: string; targets: string[]; windupTicks: number; recoveryTicks: number }
  | { kind: "damage" | "heal"; target: string; amount: number }
  | { kind: "energy"; target: string; value: number }
  | { kind: "defeat"; target: string }
  | { kind: "effect_applied" | "effect_ended"; target: string; effect: "control" | "shield" }
  | { kind: "shield_absorb"; target: string; remaining: number };
type Replay = { contractVersion: string; initialFighters: Fighter[]; events: (Event & { seq: number; tick: number })[]; outcome: string };

test("server's actual serialized replay reconstructs the terminal field", () => {
  const match: Replay = JSON.parse(readFileSync(new URL("./examples/result.json", import.meta.url), "utf8"));
  assert.equal(match.contractVersion, "battle.v2");
  const field = new Map(match.initialFighters.map(f => [f.fighterId, structuredClone(f)]));
  const active = new Set<string>();
  for (const [seq, e] of match.events.entries()) {
    assert.equal(e.seq, seq);
    switch (e.kind) {
      case "move": {
        const f = field.get(e.actor)!; assert.deepEqual(f.position, e.from); f.position = e.to; break;
      }
      case "cast": assert.ok(e.targets.length && e.windupTicks > 0 && e.recoveryTicks > 0); break;
      case "damage": field.get(e.target)!.hp -= e.amount; break;
      case "heal": field.get(e.target)!.hp += e.amount; break;
      case "energy": field.get(e.target)!.energy = e.value; break;
      case "defeat": assert.equal(field.get(e.target)!.hp, 0); break;
      case "effect_applied": active.add(e.target + ":" + e.effect); break;
      case "effect_ended": assert.ok(active.delete(e.target + ":" + e.effect)); break;
      case "shield_absorb": assert.equal(e.remaining, 0); break;
      default: assert.fail("unknown wire event");
    }
  }
  assert.equal(active.size, 0);
  assert.equal(match.outcome, "attacker_win");
  assert.ok([...field.values()].every(f => f.side !== "defender" || f.hp === 0));
});

