"""Public replay invariants for the original classic-skills-v2 rules (no private input)."""

from pathlib import Path
import json
from jsonschema import Draft202012Validator

HERE = Path(__file__).resolve().parent
SCHEMA = json.loads((HERE / "battle-result.schema.json").read_text())
VALIDATOR = Draft202012Validator(SCHEMA)


def check(test, why):
    if not test:
        raise ValueError(why)


def validate(result):
    VALIDATOR.validate(result)
    actors, slots, positions, effects, defeated = {}, set(), {}, {}, set()
    for f in result["initialFighters"]:
        fid, slot = f["fighterId"], (f["side"], f["slot"])
        p = tuple(f["position"][k] for k in ("x", "y"))
        check(fid not in actors and slot not in slots and p not in positions.values(), "duplicate fighter or cell")
        check(f["hp"] <= f["maxHp"] and f["energy"] <= f["maxEnergy"], "invalid initial resource")
        actors[fid] = dict(f)
        slots.add(slot)
        positions[fid] = p
    last_tick = 0
    previous = {}
    for i, e in enumerate(result["events"]):
        kind, tick = e["kind"], e["tick"]
        check(e["seq"] == i and last_tick <= tick <= result["endTick"], "invalid clock")
        last_tick = tick
        actor, target = e.get("actor"), e.get("target")
        for fid in [actor, target, *e.get("targets", [])]:
            check(fid is None or fid in actors, "unknown fighter")
        if previous.get("kind") == "shield_absorb":
            check(kind == "effect_ended" and e["effect"] == "shield" and e["reason"] == "depleted"
                  and target == previous["target"] and tick == previous["tick"], "missing guard consumption")
        if previous.get("kind") == "effect_ended" and previous["reason"] == "replaced":
            check(kind == "effect_applied" and e["effect"] == previous["effect"] and target == previous["target"]
                  and tick == previous["tick"], "missing replacement")
        if kind == "move":
            a, b = [tuple(e[key][k] for k in ("x", "y")) for key in ("from", "to")]
            check(actors[actor]["hp"] > 0 and positions[actor] == a and max(abs(x-y) for x, y in zip(a,b)) == 1, "invalid move")
            check(all(p != b for f, p in positions.items() if f != actor and actors[f]["hp"] > 0), "occupied cell")
            positions[actor] = b
        if kind == "cast":
            check(bool(e["targets"]), "empty cast targets")
            check(e["skill"] == "basic" or (actor,"control") not in effects, "signature during control")
            check(actors[actor]["hp"] > 0 and all(actors[f]["hp"] > 0 for f in e["targets"]), "dead on declare")
        if kind in ("damage", "heal"):
            check(actor not in defeated, "impact from previously defeated actor")
            f = actors[target]
            check(f["hp"] > 0, "damage/heal on dead")
            f["hp"] += e["amount"] * (1 if kind == "heal" else -1)
            check(0 <= f["hp"] <= f["maxHp"], "impossible effective HP delta")
        if kind == "defeat":
            check(actors[target]["hp"] == 0 and target not in defeated, "invalid defeat")
            defeated.add(target)
        if kind == "energy":
            check(actors[target]["hp"] > 0 and e["value"] <= actors[target]["maxEnergy"], "invalid energy")
            actors[target]["energy"] = e["value"]
        if kind in ("effect_applied", "effect_ended"):
            key = (target, e["effect"])
            if kind == "effect_applied":
                check(key not in effects and e["untilTick"] > tick and actors[target]["hp"] > 0, "bad application")
                if e["effect"] == "control":
                    check(e["amount"] == 1 and e["untilTick"] == tick + 20, "bad control window")
                else:
                    check(e["untilTick"] == tick + 100, "bad guard window")
                effects[key] = e
            else:
                start = effects.pop(key, None)
                check(start and start["actor"] == actor and start["skill"] == e["skill"], "unmatched effect end")
                if e["reason"] == "depleted":
                    check(e["effect"] == "shield" and previous.get("kind") == "shield_absorb"
                          and previous["target"] == target and previous["tick"] == tick, "guard not consumed")
                if e["reason"] == "defeated":
                    check(actors[target]["hp"] == 0, "effect marked defeated on living target")
                if e["reason"] == "expired":
                    check(tick == start["untilTick"], "incorrect expiry")
                if e["reason"] == "battle_end":
                    check(tick == result["endTick"], "premature battle end")
        if kind == "shield_absorb":
            guard = effects.get((target,"shield"))
            check(guard and 0 < e["amount"] <= guard["amount"] and e["remaining"] == 0, "invalid one-hit shield")
        previous = e
    check(not effects, "unterminated effect")
    check(defeated == {fid for fid, f in actors.items() if f["hp"] == 0}, "missing defeat")
    living = {f["side"] for f in actors.values() if f["hp"]}
    if result["reason"] == "elimination":
        check(len(living) <= 1, "two sides survived elimination")
        winner = next(iter(living)) + "_win" if living else "draw"
        check(result["outcome"] == winner, "incorrect elimination winner")
    else:
        check(result["endTick"] == 1800 and len(living) == 2 and result["outcome"] == "draw", "invalid timeout")


if __name__ == "__main__":
    import sys
    for path in sys.argv[1:] or [HERE / "examples/result.json"]:
        validate(json.loads(Path(path).read_text()))

