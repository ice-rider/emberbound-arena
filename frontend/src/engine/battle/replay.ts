/** Public projection only. Never resolves a skill, target, damage roll or winner. */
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
}
type Sequence = { tick: number; seq: number };
export type BattleEvent = Sequence &
  (
    | { kind: "cast"; actor: string; skill: string; targets: string[] }
    | {
        kind: "damage" | "heal";
        actor: string;
        target: string;
        skill: string;
        amount: number;
      }
    | { kind: "defeat"; target: string }
    | { kind: "energy"; target: string; value: number }
  );
export interface BattleResult {
  contractVersion: "battle.v1";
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
  readonly duration: number;
  cursor = 0;
  time = 0;
  constructor(readonly result: BattleResult) {
    if (result.contractVersion !== "battle.v1")
      throw Error("Версия записи боя не поддерживается");
    this.duration = result.tickMs * result.endTick;
    this.reset();
  }
  reset() {
    this.units.clear();
    this.defeated.clear();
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
      if (e.kind !== "cast") {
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
        }
      }
      this.cursor++;
    }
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
