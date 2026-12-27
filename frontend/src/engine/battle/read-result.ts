import type {
  BattleResult,
  BattleEvent,
  Fighter,
  Position,
  StatusEffect,
} from "./replay.js";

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
function position(raw: unknown): Position {
  const p = object(raw);
  fields(p, "x y");
  return { x: number(p.x, 0, 12), y: number(p.y, 0, 6) };
}
function samePos(a: Position | undefined, b: Position) {
  return !!a && a.x === b.x && a.y === b.y;
}
const limit = 2147483647;
export function readBattleResult(raw: unknown): BattleResult {
  const b = object(raw);
  if (b.contractVersion !== "battle.v1" && b.contractVersion !== "battle.v2")
    throw Error("Версия записи боя не поддерживается");
  const v2 = b.contractVersion === "battle.v2";
  fields(
    b,
    "contractVersion battleId rulesVersion catalogVersion snapshotId tickMs endTick initialFighters events outcome reason",
  );
  if (v2 && b.rulesVersion !== "classic-skills-v2")
    throw Error("Версия правил боя не поддерживается");
  const endTick = number(b.endTick, 0, v2 ? 1800 : limit),
    units = new Map<string, Fighter>(),
    slots = new Set<string>(),
    cells = new Set<string>();
  const initialFighters = array(b.initialFighters, 10, 10).map((item) => {
    const f = object(item),
      maxHp = number(f.maxHp, 1, limit),
      maxEnergy = number(f.maxEnergy, v2 ? 100 : 1, v2 ? 100 : limit);
    fields(
      f,
      "fighterId side slot heroId maxHp hp maxEnergy energy" +
        (v2 ? " position" : ""),
    );
    const fighter: Fighter = {
      fighterId: id(f.fighterId),
      heroId: id(f.heroId),
      side: exact(f.side, ["attacker", "defender"]),
      slot: number(f.slot, 1, 5),
      hp: number(f.hp, 1, maxHp),
      maxHp,
      energy: number(f.energy, 0, v2 ? 0 : maxEnergy),
      maxEnergy,
      ...(v2 ? { position: position(f.position) } : {}),
    };
    const slot = fighter.side + fighter.slot;
    if (slots.has(slot) || units.has(fighter.fighterId))
      throw Error("Повтор бойца или позиции");
    if (fighter.position) {
      const cell = fighter.position.x + ":" + fighter.position.y;
      if (cells.has(cell)) throw Error("Повтор клетки");
      cells.add(cell);
    }
    slots.add(slot);
    units.set(fighter.fighterId, { ...fighter });
    return fighter;
  });
  const actor = (value: unknown) => {
    const unit = units.get(id(value));
    if (!unit) throw Error("Неизвестный боец в записи");
    return unit;
  };
  type Active = {
    actor: string;
    skill: string;
    amount: number;
    untilTick: number;
  };
  const effects = new Map<string, Partial<Record<StatusEffect, Active>>>();
  let lastTick = 0;
  const defeated = new Set<string>();
  const rows = array(b.events, 0, 100000);
  const events = rows.map((item, seq): BattleEvent => {
    const e = object(item),
      tick = number(e.tick, lastTick, endTick);
    lastTick = tick;
    number(e.seq, seq, seq);
    const previous = seq > 0 ? object(rows[seq - 1]) : undefined;
    if (
      v2 &&
      previous?.kind === "shield_absorb" &&
      (e.kind !== "effect_ended" ||
        e.effect !== "shield" ||
        e.reason !== "depleted" ||
        e.tick !== previous.tick ||
        e.target !== previous.target)
    )
      throw Error("Отсутствует завершение щита");
    if (
      v2 &&
      previous?.kind === "effect_ended" &&
      previous.reason === "replaced" &&
      (e.kind !== "effect_applied" ||
        e.effect !== previous.effect ||
        e.tick !== previous.tick ||
        e.target !== previous.target)
    )
      throw Error("Отсутствует замена эффекта");
    switch (e.kind) {
      case "cast": {
        fields(
          e,
          "kind seq tick actor skill targets" +
            (v2 ? " windupTicks recoveryTicks" : ""),
        );
        const targets = array(e.targets, v2 ? 1 : 0, 10).map(
          (t) => actor(t).fighterId,
        );
        if (v2 && (!actor(e.actor).hp || targets.some((t) => !actor(t).hp)))
          throw Error("Объявление действия выбывшего героя");
        if (
          v2 &&
          e.skill !== "basic" &&
          effects.get(actor(e.actor).fighterId)?.control
        )
          throw Error("Особый приём под контролем");
        if (new Set(targets).size !== targets.length)
          throw Error("Повтор цели");
        return {
          kind: e.kind,
          seq,
          tick,
          actor: actor(e.actor).fighterId,
          skill: id(e.skill),
          targets,
          ...(v2
            ? {
                windupTicks: number(e.windupTicks, 1, limit),
                recoveryTicks: number(e.recoveryTicks, 1, limit),
              }
            : {}),
        };
      }
      case "move": {
        if (!v2) throw Error("Неподдерживаемое событие боя");
        fields(e, "kind seq tick actor from to");
        const f = actor(e.actor),
          from = position(e.from),
          to = position(e.to);
        if (
          !f.hp ||
          !samePos(f.position, from) ||
          Math.max(Math.abs(from.x - to.x), Math.abs(from.y - to.y)) !== 1 ||
          [...units.values()].some(
            (other) =>
              other !== f && other.hp > 0 && samePos(other.position, to),
          )
        )
          throw Error("Некорректное перемещение");
        f.position = to;
        return { kind: e.kind, seq, tick, actor: f.fighterId, from, to };
      }
      case "effect_applied": {
        if (!v2) throw Error("Неподдерживаемое событие боя");
        fields(e, "kind seq tick actor target skill effect amount untilTick");
        const f = actor(e.target),
          effect = exact(e.effect, ["shield", "control"] as const),
          amount = number(e.amount, 1, effect === "control" ? 1 : limit);
        const active = effects.get(f.fighterId) ?? {};
        if (!f.hp || active[effect] !== undefined)
          throw Error("Некорректное наложение эффекта");
        const source = actor(e.actor).fighterId,
          skill = id(e.skill),
          untilTick = number(
            e.untilTick,
            tick + (effect === "control" ? 20 : 100),
            tick + (effect === "control" ? 20 : 100),
          );
        active[effect] = { actor: source, skill, amount, untilTick };
        effects.set(f.fighterId, active);
        return {
          kind: e.kind,
          seq,
          tick,
          actor: actor(e.actor).fighterId,
          target: f.fighterId,
          skill: id(e.skill),
          effect,
          amount,
          untilTick,
        };
      }
      case "effect_ended": {
        if (!v2) throw Error("Неподдерживаемое событие боя");
        fields(e, "kind seq tick actor target skill effect reason");
        const f = actor(e.target),
          effect = exact(e.effect, ["shield", "control"] as const),
          active = effects.get(f.fighterId);
        if (!active || active[effect] === undefined)
          throw Error("Окончание несуществующего эффекта");
        const start = active[effect],
          source = actor(e.actor).fighterId,
          skill = id(e.skill);
        if (start.actor !== source || start.skill !== skill)
          throw Error("Источник завершения не совпадает");
        if (
          (e.reason === "expired" && tick !== start.untilTick) ||
          (e.reason === "defeated" && f.hp !== 0) ||
          (e.reason === "battle_end" && tick !== endTick) ||
          (e.reason === "depleted" &&
            (effect !== "shield" ||
              previous?.kind !== "shield_absorb" ||
              previous.target !== f.fighterId ||
              previous.tick !== tick))
        )
          throw Error("Некорректное завершение эффекта");
        delete active[effect];
        return {
          kind: e.kind,
          seq,
          tick,
          actor: actor(e.actor).fighterId,
          target: f.fighterId,
          skill: id(e.skill),
          effect,
          reason: exact(e.reason, [
            "expired",
            "depleted",
            "replaced",
            "defeated",
            "battle_end",
          ] as const),
        };
      }
      case "shield_absorb": {
        if (!v2) throw Error("Неподдерживаемое событие боя");
        fields(e, "kind seq tick actor target skill amount remaining");
        const f = actor(e.target),
          active = effects.get(f.fighterId);
        if (!active?.shield) throw Error("Поглощение без активного щита");
        const amount = number(e.amount, 1, active.shield.amount),
          remaining = number(e.remaining, 0, 0);
        return {
          kind: e.kind,
          seq,
          tick,
          actor: actor(e.actor).fighterId,
          target: f.fighterId,
          skill: id(e.skill),
          amount,
          remaining,
        };
      }
      case "damage":
      case "heal": {
        fields(e, "kind seq tick actor target amount skill");
        const f = actor(e.target);
        if (v2 && defeated.has(actor(e.actor).fighterId))
          throw Error("Действие ранее выбывшего героя");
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
        if (v2 && !f.hp) throw Error("Ресурс выбывшего героя");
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
  if ([...effects.values()].some((e) => Object.keys(e).length > 0))
    throw Error("Активный эффект остался после боя");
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
  if (
    v2 &&
    reason === "time_limit" &&
    (outcome !== "draw" ||
      endTick !== 1800 ||
      new Set([...units.values()].filter((f) => f.hp > 0).map((f) => f.side))
        .size !== 2)
  )
    throw Error("Некорректный таймаут боя");
  const last = events.at(-1);
  if (v2 && last?.kind === "effect_ended" && last.reason === "replaced")
    throw Error("Отсутствует замена эффекта");
  return {
    contractVersion: b.contractVersion,
    battleId: id(b.battleId),
    rulesVersion: id(b.rulesVersion),
    catalogVersion: id(b.catalogVersion),
    snapshotId: id(b.snapshotId),
    tickMs: number(b.tickMs, v2 ? 50 : 1, v2 ? 50 : 1000),
    endTick,
    initialFighters,
    events,
    outcome,
    reason,
  };
}
