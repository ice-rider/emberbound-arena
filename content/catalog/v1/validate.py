"""Schema and cross-record integrity for this immutable authored catalog."""
import json
from pathlib import Path

from jsonschema import Draft202012Validator

HERE = Path(__file__).resolve().parent
SCHEMA = json.loads((HERE / "roster.schema.json").read_text(encoding="utf-8"))
Draft202012Validator.check_schema(SCHEMA)
VALIDATOR = Draft202012Validator(SCHEMA)

TARGETS = {
    "physical": {"opposite-rear", "enemy-front", "weak-enemy"},
    "arcane": {"enemy-front-row", "enemy-front"},
    "guard": {"front-ally", "single-ally-rear"},
    "heal": {"wounded-ally", "own-front-row"},
    "drain": {"opposite-rear"},
    "energize": {"ready-ally"},
}


def read_catalog():
    return json.loads((HERE / "roster.json").read_text(encoding="utf-8"))


def require(condition, message):
    if not condition:
        raise ValueError(message)


def distinct(values, label):
    values = list(values)
    require(len(set(values)) == len(values), f"duplicate {label}")
    return set(values)


def validate(catalog):
    VALIDATOR.validate(catalog)
    heroes = catalog["heroes"]
    ids = distinct((h["heroId"] for h in heroes), "heroId")
    distinct((h["signature"]["id"] for h in heroes), "signature id")
    for hero in heroes:
        own = hero["heroId"]
        partner, counter = hero["partner"], hero["counter"]
        require({partner, counter} <= ids, f"{own}: unknown roster reference")
        require(len({own, partner, counter}) == 3, f"{own}: ambiguous matchup")
        skill = hero["signature"]
        require(skill["target"] in TARGETS[skill["effect"]], f"{own}: illegal target for effect")

    distinct((e["encounterId"] for e in catalog["encounters"]), "encounterId")
    for e in catalog["encounters"]:
        name = e["encounterId"]
        formations = {}
        for role in ("baseline", "counterFormation", "defenders"):
            team = e[role]
            require({s["slot"] for s in team} == set(range(1, 6)), f"{name}/{role}: invalid slots")
            players = distinct((s["heroId"] for s in team), f"{name}/{role} hero")
            require(players <= ids, f"{name}/{role}: unknown hero")
            formations[role] = {s["slot"]: s["heroId"] for s in team}
        before, after = formations["baseline"], formations["counterFormation"]
        require(set(before.values()) == set(after.values()), f"{name}: not a same-roster control")
        require(before != after, f"{name}: no actual placement change")


if __name__ == "__main__":
    data = read_catalog()
    validate(data)
    print(f'{data["catalogVersion"]}: {len(data["heroes"])} heroes; {len(data["encounters"])} paired formations valid')
