import type { BattleResult, BattleEvent, Fighter } from "./replay.js";

type Obj = Record<string, unknown>;
function object(v: unknown): Obj {
  if (v === null || typeof v !== "object" || Array.isArray(v))
    throw Error("Битая запись боя: объект");
  return v as Obj;
}
function fields(o: Obj, required: string) {
  const keys = required.split(" ");
  if (
    Object.keys(o).length !== keys.length ||
    keys.some((k) => !Object.hasOwn(o, k))
  )
    throw Error("Поля записи не соответствуют версии");
}
function number(v: unknown, min: number, max: number): number {
  if (typeof v !== "number" || !Number.isInteger(v) || v < min || v > max)
    throw Error("Некорректное число в записи боя");
  return v;
}
function id(v: unknown): string {
  if (typeof v !== "string" || !/^[a-z][a-z0-9._-]{0,63}$/.test(v))
    throw Error("Некорректный ID в записи боя");
  return v;
}
function exact<T extends string>(v: unknown, values: readonly T[]): T {
  const match = values.find((x) => x === v);
  if (!match) throw Error("Неизвестное значение в записи боя");
  return match;
}
function array(v: unknown, min: number, max: number): unknown[] {
  if (!Array.isArray(v) || v.length < min || v.length > max)
    throw Error("Некорректный список в записи боя");
  return v;
}
const limit = 2147483647;
export function readBattleResult(raw: unknown): BattleResult {
  const b = object(raw);
  if (b.contractVersion !== "battle.v1")
    throw Error("Версия записи боя не поддерживается");
  fields(
    b,
    "contractVersion battleId rulesVersion catalogVersion snapshotId tickMs endTick initialFighters events outcome reason",
  );
  const endTick = number(b.endTick, 0, limit),
    units = new Map<string, Fighter>(),
    slots = new Set<string>();
  const initialFighters = array(b.initialFighters, 10, 10).map((item) => {
    const f = object(item),
      maxHp = number(f.maxHp, 1, limit),
      maxEnergy = number(f.maxEnergy, 1, limit);
    fields(f, "fighterId side slot heroId maxHp hp maxEnergy energy");
    const fighter: Fighter = {
      fighterId: id(f.fighterId),
      heroId: id(f.heroId),
      side: exact(f.side, ["attacker", "defender"]),
      slot: number(f.slot, 1, 5),
      hp: number(f.hp, 1, maxHp),
      maxHp,
      energy: number(f.energy, 0, maxEnergy),
      maxEnergy,
    };
    const slot = fighter.side + fighter.slot;
    if (slots.has(slot) || units.has(fighter.fighterId))
      throw Error("Повтор бойца или позиции");
    slots.add(slot);
    units.set(fighter.fighterId, { ...fighter });
    return fighter;
  });
  const actor = (value: unknown) => {
    const unit = units.get(id(value));
    if (!unit) throw Error("Неизвестный боец в записи");
    return unit;
  };
  let lastTick = 0;
  const defeated = new Set<string>();
  const events = array(b.events, 0, 100000).map((item, seq): BattleEvent => {
    const e = object(item),
      tick = number(e.tick, lastTick, endTick);
    lastTick = tick;
    number(e.seq, seq, seq);
    switch (e.kind) {
      case "cast": {
        fields(e, "kind seq tick actor skill targets");
        const targets = array(e.targets, 0, 10).map((t) => actor(t).fighterId);
        if (new Set(targets).size !== targets.length)
          throw Error("Повтор цели");
        return {
          kind: e.kind,
          seq,
          tick,
          actor: actor(e.actor).fighterId,
          skill: id(e.skill),
          targets,
        };
      }
      case "damage":
      case "heal": {
        fields(e, "kind seq tick actor target amount skill");
        const f = actor(e.target);
        if (f.hp === 0) throw Error("Изменение HP выбывшего героя");
        const amount = number(
          e.amount,
          1,
          e.kind === "damage" ? f.hp : f.maxHp - f.hp,
        );
        f.hp += e.kind === "damage" ? -amount : amount;
        return {
          kind: e.kind,
          seq,
          tick,
          target: f.fighterId,
          actor: actor(e.actor).fighterId,
          amount,
          skill: id(e.skill),
        };
      }
      case "energy": {
        fields(e, "kind seq tick target value");
        const f = actor(e.target);
        return {
          kind: e.kind,
          seq,
          tick,
          target: f.fighterId,
          value: number(e.value, 0, f.maxEnergy),
        };
      }
      case "defeat": {
        fields(e, "kind seq tick target");
        const f = actor(e.target);
        if (f.hp !== 0 || defeated.has(f.fighterId))
          throw Error("Некорректное поражение бойца");
        defeated.add(f.fighterId);
        return { kind: e.kind, seq, tick, target: f.fighterId };
      }
      default:
        throw Error("Неподдерживаемое событие боя");
    }
  });
  for (const f of units.values())
    if (f.hp === 0 && !defeated.has(f.fighterId))
      throw Error("Отсутствует событие поражения");
  const outcome = exact(b.outcome, [
      "attacker_win",
      "defender_win",
      "draw",
    ] as const),
    reason = exact(b.reason, ["elimination", "time_limit"] as const);
  if (reason === "elimination") {
    const surviving = new Set(
      [...units.values()].filter((f) => f.hp > 0).map((f) => f.side),
    );
    if (
      surviving.size > 1 ||
      outcome !==
        (surviving.size === 0
          ? "draw"
          : surviving.has("attacker")
            ? "attacker_win"
            : "defender_win")
    )
      throw Error("Исход не соответствует выбыванию бойцов");
  }
  return {
    contractVersion: "battle.v1",
    battleId: id(b.battleId),
    rulesVersion: id(b.rulesVersion),
    catalogVersion: id(b.catalogVersion),
    snapshotId: id(b.snapshotId),
    tickMs: number(b.tickMs, 1, 1000),
    endTick,
    initialFighters,
    events,
    outcome,
    reason,
  };
}
