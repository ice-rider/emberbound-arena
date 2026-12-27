/** Public projection only. Never resolves a skill, target, damage roll or winner. */
export type Position = { x: number; y: number };
export type StatusEffect = "shield" | "control";
export type Side = "attacker" | "defender";
export interface Fighter {
  fighterId: string;
  side: Side;
  slot: number;
  heroId: string;
  maxHp: number;
  hp: number;
  maxEnergy: number;
  energy: number;
  position?: Position;
}
type Sequence = { tick: number; seq: number };
export type BattleEvent = Sequence &
  (
    | {
        kind: "cast";
        actor: string;
        skill: string;
        targets: string[];
        windupTicks?: number;
        recoveryTicks?: number;
      }
    | {
        kind: "damage" | "heal";
        actor: string;
        target: string;
        skill: string;
        amount: number;
      }
    | { kind: "defeat"; target: string }
    | { kind: "energy"; target: string; value: number }
    | { kind: "move"; actor: string; from: Position; to: Position }
    | {
        kind: "effect_applied";
        actor: string;
        target: string;
        skill: string;
        effect: StatusEffect;
        amount: number;
        untilTick: number;
      }
    | {
        kind: "effect_ended";
        actor: string;
        target: string;
        skill: string;
        effect: StatusEffect;
        reason: "expired" | "depleted" | "replaced" | "defeated" | "battle_end";
      }
    | {
        kind: "shield_absorb";
        actor: string;
        target: string;
        skill: string;
        amount: number;
        remaining: number;
      }
  );
export interface BattleResult {
  contractVersion: "battle.v1" | "battle.v2";
  battleId: string;
  rulesVersion: string;
  catalogVersion: string;
  snapshotId: string;
  tickMs: number;
  endTick: number;
  initialFighters: Fighter[];
  events: BattleEvent[];
  outcome: "attacker_win" | "defender_win" | "draw";
  reason: "elimination" | "time_limit";
}
export class Replay {
  readonly units = new Map<string, Fighter>();
  readonly defeated = new Set<string>();
  readonly effects = new Map<string, Partial<Record<StatusEffect, number>>>();
  readonly moves = new Map<string, Extract<BattleEvent, { kind: "move" }>>();
  readonly casts = new Map<string, Extract<BattleEvent, { kind: "cast" }>>();
  readonly duration: number;
  cursor = 0;
  time = 0;
  constructor(readonly result: BattleResult) {
    if (
      result.contractVersion !== "battle.v1" &&
      result.contractVersion !== "battle.v2"
    )
      throw Error("Версия записи боя не поддерживается");
    this.duration = result.tickMs * result.endTick;
    this.reset();
  }
  reset() {
    this.units.clear();
    this.defeated.clear();
    this.effects.clear();
    this.moves.clear();
    this.casts.clear();
    for (const f of this.result.initialFighters)
      this.units.set(f.fighterId, { ...f });
    this.time = 0;
    this.cursor = 0;
    this.seek(0);
  }
  seek(ms: number) {
    const next = Math.min(this.duration, Math.max(0, ms));
    if (next < this.time) this.reset();
    this.time = next;
    while (this.cursor < this.result.events.length) {
      const e = this.result.events[this.cursor]!;
      if (e.tick * this.result.tickMs > next) break;
      if (e.kind === "cast") {
        this.casts.set(e.actor, e);
      } else if (e.kind === "move") {
        const f = this.units.get(e.actor)!;
        f.position = e.to;
        this.moves.set(e.actor, e);
      } else {
        const f = this.units.get(e.target);
        if (!f) throw Error("Запись ссылается на отсутствующего бойца");
        switch (e.kind) {
          case "heal":
            f.hp += e.amount;
            break;
          case "damage":
            f.hp -= e.amount;
            break;
          case "energy":
            f.energy = e.value;
            break;
          case "defeat":
            this.defeated.add(e.target);
            break;
          case "effect_applied": {
            const active = this.effects.get(e.target) ?? {};
            active[e.effect] = e.amount;
            this.effects.set(e.target, active);
            break;
          }
          case "effect_ended": {
            const active = this.effects.get(e.target);
            if (active) delete active[e.effect];
            break;
          }
          case "shield_absorb": {
            const active = this.effects.get(e.target);
            if (active) active.shield = e.remaining;
            break;
          }
        }
      }
      this.cursor++;
    }
  }
  /** A <=4-tick visual tween, never changes the projected position. */
  displayPosition(fighterId: string): Position | undefined {
    const unit = this.units.get(fighterId),
      move = this.moves.get(fighterId);
    if (!move || this.finished || this.defeated.has(fighterId))
      return unit?.position;
    const t = Math.max(
      0,
      Math.min(
        1,
        (this.time - move.tick * this.result.tickMs) / (4 * this.result.tickMs),
      ),
    );
    return {
      x: move.from.x + (move.to.x - move.from.x) * t,
      y: move.from.y + (move.to.y - move.from.y) * t,
    };
  }
  recent(windowMs: number): BattleEvent[] {
    let first = this.cursor;
    while (
      first > 0 &&
      this.time - this.result.events[first - 1]!.tick * this.result.tickMs <=
        windowMs
    )
      first--;
    return this.result.events.slice(first, this.cursor);
  }
  get finished() {
    return this.time >= this.duration;
  }
  get outcome() {
    return this.finished ? this.result.outcome : undefined;
  }
}
