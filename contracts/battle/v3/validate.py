"""Offline authoring gate for effects.v1. The game simulation does not import Python."""
import json
import sys
from pathlib import Path

from jsonschema import Draft202012Validator

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
SCHEMA = json.loads((HERE / "effect-catalog.schema.json").read_text())
STRUCTURE = Draft202012Validator(SCHEMA)
REACTIVE = {"damage-resolved", "hp-loss", "hp-cross-down", "knockout"}
ENEMIES = {"locked-enemy", "all-enemies", "enemy-front", "enemy-rear"}
DAMAGE_OPS = {"damage", "dot"}
MAX_DEPTH = 4
BATTLE_START_OPS = {"modify", "shield", "control"}


def require(ok, why):
    if not ok:
        raise ValueError(why)


def unique(records, label):
    result = {entry["id"]: entry for entry in records}
    require(len(result) == len(records), f"duplicate {label} id")
    return result


def roster_ids():
    locations = [
        ("content/catalog/v1/roster.json", "heroes", "catalogVersion", "roster.v1"),
        ("content/acquisition/v1/pool.json", "recruits", "poolVersion", "shoal.v1"),
        ("content/catalog/wave2/v1/extension.json", "heroes", "catalogVersion", "roster.v1-shoal.v1-wave2.v1"),
    ]
    heroes = set()
    for path, key, version_key, version in locations:
        doc = json.loads((ROOT / path).read_text())
        require(doc[version_key] == version, f"unexpected pinned roster: {path}")
        for hero in doc[key]:
            require(hero["heroId"] not in heroes, "ambiguous source hero")
            heroes.add(hero["heroId"])
    return heroes


def longest_path(edges):
    """Longest path in a DAG, measured in reaction edges, not node count."""
    memo, visiting = {}, set()

    def visit(node):
        require(node not in visiting, f"reaction cycle: {node}")
        if node in memo:
            return memo[node]
        visiting.add(node)
        depth = max((1 + visit(child) for child in edges[node]), default=0)
        visiting.remove(node)
        memo[node] = depth
        return depth

    return max(visit(node) for node in edges)


def validate(catalog):
    STRUCTURE.validate(catalog)
    groups = unique(catalog["groups"], "group")
    effects = unique(catalog["effects"], "effect")
    unique(catalog["bindings"], "binding")
    require("basic" not in effects, "reserved built-in origin: basic")
    heroes = roster_ids()
    for g in groups.values():
        require(g["policy"] != "replace" or g["maxStacks"] == 1, "replace requires exactly one slot")
    for e in effects.values():
        op, enemy = e["op"], e["selector"]["which"] in ENEMIES
        if op == "modify":
            require(e["group"] in groups, "unknown stacking group")
        elif op == "dot":
            require(e["period"] < e["ticks"], "DoT must tick at least once")
        if op in {"damage", "dot", "control"}:
            require(enemy, "offensive action must target enemies")
        if op in {"heal", "shield"}:
            require(not enemy, "restorative action must target allies")
        if op == "energy":
            require((e["points"] < 0) == enemy, "energy sign does not match target side")
    edges = {effect: set() for effect in [*effects, "basic"]}
    distinct_bindings = set()
    for binding in catalog["bindings"]:
        source, target = binding.get("listenTo"), binding["effect"]
        require(binding["owner"] in heroes, "unknown hero")
        require(target in effects, "unknown bound effect")
        semantic_key = (binding["owner"], binding["when"], source, target, binding.get("thresholdBps"))
        require(semantic_key not in distinct_bindings, "duplicate semantic binding")
        distinct_bindings.add(semantic_key)
        if binding["when"] in REACTIVE:
            require(source in edges, "unknown event origin")
            require(("thresholdBps" in binding) == (binding["when"] == "hp-cross-down"), "threshold/trigger mismatch")
            edges[source].add(target)
    require(longest_path(edges) <= MAX_DEPTH, "reaction chain too deep")
    for b in catalog["bindings"]:
        if b["when"] in REACTIVE:
            source = b["listenTo"]
            require(source == "basic" or effects[source]["op"] in DAMAGE_OPS, "reaction origin cannot deal damage")
        if b["when"] == "battle-start":
            require(effects[b["effect"]]["op"] in BATTLE_START_OPS, "battle-start must be a status")
            require(effects[b["effect"]]["selector"]["which"] != "locked-enemy", "no locked enemy at battle start")
    require(set(effects) == {b["effect"] for b in catalog["bindings"]}, "unbound effect")


def reject_duplicates(pairs):
    out = {}
    for key, value in pairs:
        require(key not in out, f"duplicate JSON key: {key}")
        out[key] = value
    return out


def reject_non_integer(token):
    raise ValueError(f"decimal/exponent or non-finite number forbidden: {token}")


def load(path):
    return json.loads(path.read_text(encoding="utf-8"), object_pairs_hook=reject_duplicates,
                      parse_float=reject_non_integer, parse_constant=reject_non_integer)


if __name__ == "__main__":
    validate(load(Path(sys.argv[1]) if len(sys.argv) > 1 else HERE / "examples/catalog.json"))
