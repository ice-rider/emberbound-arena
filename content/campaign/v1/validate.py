"""Structural and cross-catalog gates for the immutable authored campaign."""
from pathlib import Path
import json
from jsonschema import Draft202012Validator

HERE = Path(__file__).resolve().parent


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


def unique(values, label):
    values = list(values)
    if len(set(values)) != len(values):
        raise ValueError(f"{label}: duplicate")
    return set(values)


def validate(campaign, roster):
    schema = read(HERE / "campaign.schema.json")
    Draft202012Validator.check_schema(schema)
    Draft202012Validator(schema).validate(campaign)
    if roster["catalogVersion"] != campaign["rosterVersion"]:
        raise ValueError("roster version mismatch")
    heroes = {hero["heroId"] for hero in roster["heroes"]}
    nodes = campaign["nodes"]
    keys = unique((n["id"] for n in nodes), "node id")
    chapters = unique((c["id"] for c in campaign["chapters"]), "chapter id")
    archetypes = unique((a["id"] for a in campaign["archetypes"]), "archetype id")
    unique((n["seed"] for n in nodes), "seed")
    by_id = {n["id"]: n for n in nodes}
    starting = [n["id"] for n in nodes if not n["requiresAll"]]
    if starting != ["stage-1-1"]:
        raise ValueError("campaign must have a single entry: stage-1-1")
    for chapter_num, chapter in enumerate(campaign["chapters"], 1):
        segment = [n for n in nodes if n["chapterId"] == chapter["id"]]
        expected = {f"stage-{chapter_num}-{j}" for j in range(1, 7)}
        if {n["id"] for n in segment} != expected:
            raise ValueError("chapter coverage")
        unique(((n["map"]["x"], n["map"]["y"]) for n in segment), "chapter map point")
        if {n["archetypeId"] for n in segment} != archetypes:
            raise ValueError("chapter encounter variety")
    for n in nodes:
        if n["chapterId"] not in chapters or n["archetypeId"] not in archetypes:
            raise ValueError("unknown chapter or archetype")
        if unique((p["slot"] for p in n["defenders"]), "formation slots") != set(range(1, 6)):
            raise ValueError("formation coverage")
        if not unique((p["heroId"] for p in n["defenders"]), "formation heroes") <= heroes:
            raise ValueError("unknown hero")
        if not set(n["requiresAll"]) <= keys:
            raise ValueError("unknown prerequisite")
    # Traverse by satisfied prerequisites (not JSON order). A pure graph walk
    # can incorrectly mark an AND join reachable through only one of its legs.
    reached = set()
    while frontier := {n["id"] for n in nodes if set(n["requiresAll"]) <= reached} - reached:
        reached.update(frontier)
    if reached != keys:
        raise ValueError("cyclic or unreachable prerequisites")
    for n in nodes:
        if any(by_id[parent]["coinsPerHour"] > n["coinsPerHour"] for parent in n["requiresAll"]):
            raise ValueError("rate regresses along an edge")


if __name__ == "__main__":
    validate(read(HERE / "campaign.json"), read(HERE.parents[1] / "catalog/v1/roster.json"))
    print("campaign.v1: 12 reachable nodes; formations, seeds, rates and map points validated")
