"""Validate immutable wave2.v1 and its separate deterministic matrix fixtures."""
from collections import Counter
import hashlib
import json
from pathlib import Path

from jsonschema import Draft202012Validator

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
SHA256 = "0cf121117ac8b12a23b60e1f604fa750cf64bae10543721089599d88ba4c0f90"
VERSION = "roster.v1-shoal.v1-wave2.v1"
NEW_PAIRS = {
    ("guard", "own-front-row"),
    ("guard", "wounded-ally"),
    ("heal", "single-ally-rear"),
    ("physical", "enemy-front"),
    ("physical", "enemy-front-row"),
    ("arcane", "opposite-rear"),
    ("drain", "enemy-front"),
}


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


def require(condition, message):
    if not condition:
        raise ValueError(message)


def accepted():
    starter = read(ROOT / "content/catalog/v1/roster.json")["heroes"]
    shoal = read(ROOT / "content/acquisition/v1/pool.json")["recruits"]
    return starter + shoal


def validate(extension, candidate=None):
    """Check proposed content without changing the existing v1 schema."""
    schema = read(HERE / "extension.schema.json")
    Draft202012Validator.check_schema(schema)
    Draft202012Validator(schema).validate(extension)
    legacy = accepted()
    heroes = extension["heroes"]
    ids = {h["heroId"] for h in legacy + heroes}
    require(len(legacy) == 13 and len(ids) == 20, "new IDs shadow or duplicate a hero")
    require(len({h["signature"]["id"] for h in legacy + heroes}) == 20, "duplicate signature id")
    require({(h["signature"]["effect"], h["signature"]["target"]) for h in heroes} == NEW_PAIRS,
            "exact new effect-selector allowlist required")
    require(Counter(h["school"] for h in legacy + heroes) ==
            Counter({"kiln": 5, "tide": 5, "fold": 5, "vault": 5}), "school distribution changed")
    for h in heroes:
        require({h["partner"], h["counter"]} <= ids and len({h["heroId"], h["partner"], h["counter"]}) == 3,
                "unknown or ambiguous matchup reference")
    if candidate is None:
        candidate = read(ROOT / "docs/design/roster-matrix.json")["proposedHeroes"]
    require(heroes == candidate, "wave2 differs from approved design")
    return ids


def validate_matrix(matrix, ids):
    require(matrix["catalogVersion"] == VERSION and matrix["expectedRunsIncludingSwap"] == 200,
            "matrix version/count")
    cases = matrix["cases"]
    require(len(cases) == 100, "expected 100 cases")
    require(len({c["id"] for c in cases}) == 100 and len({c["seed"] for c in cases}) == 100, "duplicate case id/seed")
    require(sum(c["mirrorExact"] is True for c in cases) == 10, "mirror composition count")
    observed = Counter()
    formations = set()
    for c in cases:
        require(type(c["seed"]) is int and 0 <= c["seed"] < 2**64, "invalid seed")
        require(c["level"] == 1 and c["rank"] == 0 and c["gear"] == [] and c["swapSides"] is True,
                "non-equal budget")
        for form in (c["attacker"], c["defender"]):
            require(len(form) == 5 and {p["slot"] for p in form} == set(range(1, 6)), "illegal slots")
            require(len({p["heroId"] for p in form}) == 5 and {p["heroId"] for p in form} <= ids, "illegal heroes")
        attack = tuple(p["heroId"] for p in sorted(c["attacker"], key=lambda p: p["slot"]))
        defense = tuple(p["heroId"] for p in sorted(c["defender"], key=lambda p: p["slot"]))
        require((attack == defense) == c["mirrorExact"], "unmarked or invalid exact mirror")
        require(attack not in formations, "duplicate ordered formation")
        formations.add(attack)
        observed.update(attack)
    require(set(observed) == ids and min(observed.values()) >= 10, "incomplete hero coverage")
    return dict(sorted(observed.items()))


def main():
    path = HERE / "extension.json"
    require(hashlib.sha256(path.read_bytes()).hexdigest() == SHA256, "immutable extension digest mismatch")
    ids = validate(read(path))
    coverage = validate_matrix(read(HERE / "matrix.json"), ids)
    print(json.dumps({"extensionVersion": "wave2.v1", "heroCount": len(ids), "newPairs": len(NEW_PAIRS),
                      "cases": 100, "plannedSideSwappedMatches": 200, "attackingCoverage": coverage},
                     sort_keys=True))


if __name__ == "__main__":
    main()
