"""Reference validation at the battle.v1 serialization boundary (not the battle engine)."""
import json
from pathlib import Path

from jsonschema import Draft202012Validator

BASE = Path(__file__).resolve().parent


def read(name):
    return json.loads((BASE / name).read_text(encoding="utf-8"))


def schema(name):
    spec = read(name)
    Draft202012Validator.check_schema(spec)
    return Draft202012Validator(spec)


INPUT = schema("battle-input.schema.json")
RESULT = schema("battle-result.schema.json")


class ContractError(ValueError):
    def __init__(self, code, location, detail):
        super().__init__(f"{code} {location or '/'}: {detail}")
        self.code = code
        self.location = location


def structure(data, validator):
    if isinstance(data, dict) and "contractVersion" in data and data["contractVersion"] != "battle.v1":
        raise ContractError("VERSION_UNSUPPORTED", "/contractVersion", "expected battle.v1")
    error = next(validator.iter_errors(data), None)
    if error is not None:
        path = "/" + "/".join(map(str, error.absolute_path))
        raise ContractError("INVALID_SHAPE", path, error.message)


def validate_input(data):
    structure(data, INPUT)
    fighters = set()
    for side in ("attacker", "defender"):
        slots = set()
        for index, fighter in enumerate(data[side]):
            key, slot = fighter["fighterId"], fighter["slot"]
            if key in fighters:
                raise ContractError("DUPLICATE_FIGHTER", f"/{side}/{index}/fighterId", key)
            if slot in slots:
                raise ContractError("DUPLICATE_SLOT", f"/{side}/{index}/slot", str(slot))
            fighters.add(key)
            slots.add(slot)
    return fighters


def validate_initial(data, battle_input=None):
    """Check public initial roster and, when available, its private input identity."""
    expected = None
    if battle_input is not None:
        expected = {
            f["fighterId"]: (side, f["slot"], f["heroId"])
            for side in ("attacker", "defender") for f in battle_input[side]
        }
    fighters = {}
    slots = set()
    for index, fighter in enumerate(data):
        path = f"/initialFighters/{index}"
        key = fighter["fighterId"]
        slot = (fighter["side"], fighter["slot"])
        if key in fighters:
            raise ContractError("DUPLICATE_FIGHTER", path + "/fighterId", key)
        if slot in slots:
            raise ContractError("DUPLICATE_SLOT", path + "/slot", str(slot))
        if expected is not None:
            if key not in expected:
                raise ContractError("UNKNOWN_FIGHTER", path + "/fighterId", key)
            if expected[key] != (fighter["side"], fighter["slot"], fighter["heroId"]):
                raise ContractError("ROSTER_MISMATCH", path, key)
        for value, maximum in (("hp", "maxHp"), ("energy", "maxEnergy")):
            if fighter[value] > fighter[maximum]:
                raise ContractError("INVALID_RANGE", path + "/" + value, f"must be <= {maximum}")
        fighters[key] = fighter
        slots.add(slot)
    # Shape requires 10 entries, two sides and slots 1..5, so uniqueness implies a full 5v5.
    return fighters


def validate_result(data, battle_input=None, *, resolved_initial=None):
    """Validate public result alone or additionally bind it to a trusted server input.

    resolved_initial, if supplied by the server, is the authoritative roster projection
    produced from the immutable snapshot; its mutable-resource values are compared exactly.
    """
    structure(data, RESULT)
    if battle_input is not None:
        validate_input(battle_input)
        for key in ("battleId", "snapshotId", "rulesVersion", "catalogVersion"):
            if data[key] != battle_input[key]:
                raise ContractError("CONTEXT_MISMATCH", "/" + key, "differs from input")
    roster = validate_initial(data["initialFighters"], battle_input)
    if resolved_initial is not None:
        expected = {f["fighterId"]: f for f in resolved_initial}
        if roster != expected or len(resolved_initial) != len(expected):
            raise ContractError("SNAPSHOT_MISMATCH", "/initialFighters", "differs from resolved server projection")
    hp = {key: fighter["hp"] for key, fighter in roster.items()}
    defeated = set()
    previous_tick = 0
    for index, event in enumerate(data["events"]):
        path = f"/events/{index}"
        if event["seq"] != index:
            raise ContractError("INVALID_SEQUENCE", path + "/seq", "expected contiguous sequence")
        if not previous_tick <= event["tick"] <= data["endTick"]:
            raise ContractError("INVALID_TICK", path + "/tick", "must be monotonic and within battle")
        previous_tick = event["tick"]
        for key in ("actor", "target"):
            if key in event and event[key] not in roster:
                raise ContractError("UNKNOWN_FIGHTER", path + "/" + key, event[key])
        for number, target in enumerate(event.get("targets", [])):
            if target not in roster:
                raise ContractError("UNKNOWN_FIGHTER", f"{path}/targets/{number}", target)

        kind = event["kind"]
        if kind == "energy":
            if event["value"] > roster[event["target"]]["maxEnergy"]:
                raise ContractError("INVALID_RANGE", path + "/value", "must be <= maxEnergy of target")
        elif kind in ("damage", "heal"):
            target = event["target"]
            amount = event["amount"]
            if hp[target] == 0:
                raise ContractError("INVALID_HP", path + "/target", "v1 cannot damage or revive zero HP")
            hp[target] += amount if kind == "heal" else -amount
            if not 0 <= hp[target] <= roster[target]["maxHp"]:
                raise ContractError("INVALID_HP", path + "/amount", "applied amount exceeds HP bounds")
        elif kind == "defeat":
            target = event["target"]
            if hp[target] != 0 or target in defeated:
                raise ContractError("INVALID_DEFEAT", path + "/target", "expected first defeat at zero HP")
            defeated.add(target)
    if defeated != {key for key, value in hp.items() if value == 0}:
        raise ContractError("MISSING_DEFEAT", "/events", "zero HP requires a defeat event")

    # Elimination is a verifiable public invariant; other win conditions at a time
    # limit belong to the versioned authoritative rules, not this wire validator.
    if data["reason"] == "elimination":
        surviving_sides = {
            fighter["side"] for key, fighter in roster.items() if hp[key] > 0
        }
        if len(surviving_sides) == 2:
            raise ContractError("INVALID_ELIMINATION", "/reason", "neither side is exhausted")
        expected = ("draw" if not surviving_sides else next(iter(surviving_sides)) + "_win")
        if data["outcome"] != expected:
            raise ContractError("OUTCOME_MISMATCH", "/outcome", f"expected {expected} for elimination")



if __name__ == "__main__":
    import argparse
    parser = argparse.ArgumentParser(description="Check a battle.v1 input and optionally its result.")
    parser.add_argument("input", type=Path)
    parser.add_argument("result", type=Path, nargs="?")
    args = parser.parse_args()
    try:
        submitted = json.loads(args.input.read_text(encoding="utf-8"))
        validate_input(submitted)
        if args.result:
            validate_result(json.loads(args.result.read_text(encoding="utf-8")), submitted)
    except (ContractError, OSError, json.JSONDecodeError) as err:
        parser.exit(1, str(err) + "\n")
    print("battle.v1: valid")
