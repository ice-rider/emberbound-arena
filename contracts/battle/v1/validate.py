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


def validate_result(data, battle_input):
    roster = validate_input(battle_input)
    structure(data, RESULT)
    for key in ("battleId", "snapshotId", "rulesVersion", "catalogVersion"):
        if data[key] != battle_input[key]:
            raise ContractError("CONTEXT_MISMATCH", "/" + key, "differs from input")
    previous_tick = 0
    for index, event in enumerate(data["events"]):
        if event["seq"] != index:
            raise ContractError("INVALID_SEQUENCE", f"/events/{index}/seq", "expected contiguous sequence")
        if not previous_tick <= event["tick"] <= data["endTick"]:
            raise ContractError("INVALID_TICK", f"/events/{index}/tick", "must be monotonic and within battle")
        previous_tick = event["tick"]
        for key in ("actor", "target"):
            if key in event and event[key] not in roster:
                raise ContractError("UNKNOWN_FIGHTER", f"/events/{index}/{key}", event[key])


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
