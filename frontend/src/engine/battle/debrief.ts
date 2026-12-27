import type { BattleEvent, BattleResult } from "./replay.js";

type Cast = Extract<BattleEvent, { kind: "cast" }>;
type Loss = Extract<BattleEvent, { kind: "defeat" }>;

/** Read the verified journal, never infer an outcome or resolve damage on the client. */
export function battleDebrief(result: BattleResult) {
  const fighters = new Map(result.initialFighters.map((f) => [f.fighterId, f]));
  const remaining = { attacker: 0, defender: 0 };
  for (const fighter of fighters.values()) remaining[fighter.side]++;
  let loss: Loss | undefined;
  let signature: Cast | undefined;
  for (const event of result.events) {
    if (event.kind === "cast" && event.skill !== "basic" && !signature)
      signature = event;
    if (event.kind !== "defeat") continue;
    const side = fighters.get(event.target)!.side;
    remaining[side]--;
    if (!loss && side === "attacker") loss = event;
  }
  // Simultaneous hits need not have a unique killer. Name all recorded sources on the loss tick.
  const sources = new Set<string>();
  if (loss)
    for (const e of result.events) {
      if (e.tick > loss.tick) break;
      if (
        e.tick === loss.tick &&
        e.kind === "damage" &&
        e.target === loss.target &&
        e.amount > 0
      )
        sources.add(e.actor);
    }
  const effects = new Set<"shield" | "control">();
  if (signature)
    for (let i = signature.seq + 1; i < result.events.length; i++) {
      const next = result.events[i]!;
      if (
        next.kind === "cast" &&
        next.actor === signature.actor &&
        next.skill === signature.skill
      )
        break;
      if (
        next.kind === "effect_applied" &&
        next.actor === signature.actor &&
        next.skill === signature.skill &&
        signature.targets.includes(next.target)
      )
        effects.add(next.effect);
    }
  return {
    fighters,
    remaining,
    loss,
    sources: [...sources],
    signature,
    effects: [...effects],
  };
}
