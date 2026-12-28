#!/usr/bin/env python3
"""Audit design-only Stage04 roster. Existing live content is read, never generated."""
from collections import Counter, defaultdict
from copy import deepcopy
from hashlib import sha1
import json
from pathlib import Path
import sys

from jsonschema import Draft202012Validator

ROOT = Path(__file__).resolve().parents[2]
MANIFEST = ROOT / "docs/design/roster-matrix.json"
SOURCES = ("content/catalog/v1/roster.json", "content/acquisition/v1/pool.json")
SCHOOLS = {"kiln": "Горн", "tide": "Прилив", "fold": "Складка", "vault": "Свод"}
NEW_PAIRS = {
    ("guard", "own-front-row"),
    ("guard", "wounded-ally"),
    ("heal", "single-ally-rear"),
    ("physical", "enemy-front"),
    ("physical", "enemy-front-row"),
    ("arcane", "opposite-rear"),
    ("drain", "enemy-front"),
}
LEGACY_DUPLICATES = {frozenset(p) for p in (("orra", "avren"), ("saeli", "liora"), ("tovrin", "veskar"))}
RESOURCES = {
    "id": "classic-skills-v2", "cap": 100, "periodicTicks": 20,
    "periodicGain": 7, "basicResolvedHitGain": 10, "cooldownTicks": 80, "tickMs": 50,
    "startingEnergy": 0, "signatureCost": 100, "effectiveHPLossSurvivorGain": 4,
}
COUNTS = {"starter": 10, "shoal": 3, "new": 7, "total": 20}


def require(condition, label):
    if not condition:
        raise ValueError(label)


def read_json(p):
    return json.loads((ROOT / p).read_text(encoding="utf-8"))


def git_blob(p):
    raw = (ROOT / p).read_bytes()
    return sha1(b"blob " + str(len(raw)).encode() + b"\x00" + raw).hexdigest()


def pairs(h):
    s = h["signature"]
    return s["effect"], s["target"]


def mechanical_key(h):
    # Exclude names, IDs, school, artwork and marketing labels. Different
    # damage formula, selector, resolved stats and timing are actual differences.
    s = h["signature"]
    return json.dumps([h["baseStats"], s["effect"], s["target"],
                       s.get("attackBps"), s.get("energyPoints"),
                       s["windupTicks"], s["recoveryTicks"]], sort_keys=True)


def inspect_manifest(m, starter, shoal, original_schema, equipment):
    require(m["status"] == "proposal-not-runtime" and m["schemaVersion"] == "roster-matrix.design.v1",
            "expected design-only manifest")
    require(m["schoolLabels"] == SCHOOLS, "unexpected school labels")
    require(m["resourceModel"] == RESOURCES, "resource model differs from accepted engine")
    require(m["expectedCounts"] == COUNTS, "incorrect counts")
    require(len(starter) == 10 and len(shoal) == 3 and len(m["proposedHeroes"]) == 7, "wave counts")
    require(m["existingSources"] == list(SOURCES), "immutable source list differs")
    for p in SOURCES:
        require(m["existingSourceGitBlobs"][p] == git_blob(p), f"reviewed live source changed: {p}")
    roles = {r for rs in equipment["classes"].values() for r in rs}
    schema = {"$schema": original_schema["$schema"], "$ref": "#/$defs/hero", "$defs": deepcopy(original_schema["$defs"])}
    Draft202012Validator.check_schema(schema)
    legacy_validator = Draft202012Validator(schema)
    for h in starter + shoal:
        legacy_validator.validate(h)
    schema["$defs"]["hero"]["properties"]["school"]["enum"] = list(SCHOOLS)
    Draft202012Validator.check_schema(schema)
    proposal_validator = Draft202012Validator(schema)
    for h in m["proposedHeroes"]:
        proposal_validator.validate(h)
    heroes = starter + shoal + m["proposedHeroes"]
    ids = {h["heroId"] for h in heroes}
    require(len(ids) == len(heroes) == 20, "hero IDs must be unique")
    require(len({h["signature"]["id"] for h in heroes}) == 20, "signature IDs must be unique")
    require(len({mechanical_key(h) for h in heroes}) == 20, "duplicate full functional specification")
    require(Counter(h["school"] for h in heroes) == Counter({s: 5 for s in SCHOOLS}), "school distribution 5x4")
    require(len(m["roster"]) == 20, "functional roster entry count")
    rindex = {r["heroId"]: r for r in m["roster"]}
    require(len(rindex) == 20 and set(rindex) == ids, "functional roster coverage")
    expected_text = {"heroId", "wave", "source", "role", "school", "resource", "silhouette", "decision", "partner", "counter", "access"}
    expected_num = {"rangeBands", "intervalTicks", "windupTicks", "recoveryTicks"}
    for i, h in enumerate(heroes):
        hid, r = h["heroId"], rindex[h["heroId"]]
        require(set(r) == expected_text | expected_num, f"{hid}: functional fields differ")
        require(all(isinstance(r[k], str) and r[k].strip() for k in expected_text), f"{hid}: empty functional field")
        require(all(type(r[k]) is int for k in expected_num), f"{hid}: numeric types")
        require(
            all(r[k] == h[k] for k in ("heroId", "role", "school", "silhouette", "partner", "counter"))
            and all(r[k] == h["baseStats"][k] for k in ("rangeBands", "intervalTicks"))
            and all(r[k] == h["signature"][k] for k in ("windupTicks", "recoveryTicks")),
            f"{hid}: design matrix diverges from source/candidate",
        )
        require(r["resource"] == RESOURCES["id"] and h["role"] in roles, f"{hid}: unknown resource/role")
        require({h["partner"], h["counter"]} <= ids and len({hid, h["partner"], h["counter"]}) == 3,
                f"{hid}: invalid partner/counter")
        wave, source, access = (("starter", "roster.v1", "starter-native") if i < 10 else
                                ("shoal", "shoal.v1", "earned-shoal-native") if i < 13 else
                                ("new", "wave2.v1-proposal", "training-proposed"))
        require((r["wave"], r["source"], r["access"]) == (wave, source, access), f"{hid}: access/source/wave mismatch")
    groups = defaultdict(list)
    for h in heroes:
        groups[pairs(h)].append(h["heroId"])
    actual_duplicates = {frozenset(g) for g in groups.values() if len(g) > 1}
    require(actual_duplicates == LEGACY_DUPLICATES == {frozenset(p) for p in m["legacyEffectTargetAlternates"]},
            "legacy effect+target alternates are absent or misreported")
    require({pairs(h) for h in heroes[13:]} == NEW_PAIRS, "new whitelist combinations differ")
    require(len(m["newEffectTargetPairs"]) == 7 and
            {(r["heroId"], r["effect"], r["target"]) for r in m["newEffectTargetPairs"]} ==
            {(h["heroId"], *pairs(h)) for h in heroes[13:]}, "new pairing coverage mismatch")

    reviewed = set()
    for p in m["manualPairReview"]:
        pair = frozenset((p["heroA"], p["heroB"]))
        require(len(pair) == 2 and pair <= ids and pair not in reviewed, "invalid/repeated review pair")
        require(all(isinstance(p[k], str) and p[k].strip() for k in ("difference", "counterEvidence")), "missing comparative rationale")
        reviewed.add(pair)
    require(len(reviewed) == 10 and LEGACY_DUPLICATES <= reviewed, "10 pairs and inherited variants required")
    return {"heroes": len(heroes), "legacy_schema_valid": 13, "candidate_schema_valid": 7,
            "functional_records_complete": len(rindex), "functional_fields_per_hero": len(expected_text | expected_num),
            "unique_ids": len(ids), "unique_mechanical_specs": len({mechanical_key(h) for h in heroes}),
            "schools": dict(sorted(Counter(h["school"] for h in heroes).items())),
            "new_effect_selector_pairs": len(NEW_PAIRS), "legacy_alternate_pairs": len(actual_duplicates),
            "manual_pair_records": len(reviewed), "runtime_simulations": 0}


def main():
    m = read_json(MANIFEST)
    starter = read_json(SOURCES[0])["heroes"]
    shoal = read_json(SOURCES[1])["recruits"]
    schema = read_json("content/catalog/v1/roster.schema.json")
    equipment = read_json("content/equipment/v1/equipment.json")
    out = inspect_manifest(m, starter, shoal, schema, equipment)
    # Negative checks ensure failures are executable, not just narrated.
    checks = [
        ("empty decision", lambda x: x["roster"][0].update(decision="")),
        ("wrong wave/access", lambda x: x["roster"][-1].update(access="starter-native")),
        ("unknown counter", lambda x: x["roster"][0].update(counter="nonexistent")),
        ("duplicate hero ID", lambda x: x["proposedHeroes"][0].update(heroId="orra")),
        ("out-of-range stat", lambda x: x["proposedHeroes"][0]["baseStats"].update(hp=0)),
        ("unknown school", lambda x: x["proposedHeroes"][0].update(school="copy")),
        ("missing manual pair", lambda x: x["manualPairReview"].pop()),
        ("incorrect claimed inherited alternate", lambda x: x["legacyEffectTargetAlternates"].pop()),
    ]
    from jsonschema.exceptions import ValidationError
    for label, mutate in checks:
        bad = deepcopy(m)
        mutate(bad)
        try:
            inspect_manifest(bad, starter, shoal, schema, equipment)
        except (ValueError, ValidationError):
            continue
        raise RuntimeError(f"negative check unexpectedly passed: {label}")
    out["negative_cases_rejected"] = len(checks)
    print(json.dumps(out, ensure_ascii=False, sort_keys=True))


if __name__ == "__main__":
    try:
        main()
    except Exception as exc:
        print(f"roster design audit failed: {exc}", file=sys.stderr)
        raise
