"""Pure designer oracle. The owner, validated instance inventory and campaign receipts are server inputs."""
from collections import Counter
import json
from pathlib import Path

HERE = Path(__file__).parent
CONTENT = HERE.parents[1]


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


RULES = read(HERE / "equipment.json")
LEVELS = read(CONTENT / "progression/v1/progression.json")
HEROES = {h["heroId"]: h for h in read(CONTENT / "catalog/v1/roster.json")["heroes"]}
ITEMS = {item["id"]: item for item in RULES["items"]}
SLOTS = RULES["slots"]


def require_integer(value, lo, hi, code):
    if type(value) is not int or not lo <= value <= hi:
        raise ValueError(code)


def allow(role, rank, slot, item):
    if slot not in SLOTS or item["slot"] != slot:
        raise ValueError("wrong_slot")
    if slot not in RULES["ranks"][rank]["openedSlots"] or rank < item["minRank"]:
        raise ValueError("rank_locked")
    if not any(role in RULES["classes"][c] for c in item["classes"]):
        raise ValueError("class_mismatch")


def project(hero, level, rank, loadout):
    """Pairs (slot, definition ID). Persistence must first resolve exclusive owned instances."""
    require_integer(level, LEVELS["startingLevel"], LEVELS["maxLevel"], "invalid_level")
    require_integer(rank, 0, len(RULES["ranks"]) - 1, "invalid_rank")
    if level < RULES["ranks"][rank]["minLevel"]:
        raise ValueError("rank_level_mismatch")
    if not any(hero["role"] in roles for roles in RULES["classes"].values()):
        raise ValueError("unknown_role")
    if any(n > 1 for n in Counter(slot for slot, _ in loadout).values()):
        raise ValueError("duplicate_slot")
    stats = dict(hero["baseStats"])
    deltas = Counter()
    for slot, item_id in sorted(loadout):
        item = ITEMS.get(item_id)
        if item is None:
            raise ValueError("unknown_item")
        allow(hero["role"], rank, slot, item)
        deltas.update(item["bps"])
    for stat, growth in LEVELS["statGrowthBps"].items():
        stats[stat] = (stats[stat] * (10000 + (level - 1) * growth) + 5000) // 10000
    for stat, (low, high) in RULES["capsBps"].items():
        summed = max(low, min(deltas[stat], high))
        stats[stat] = (stats[stat] * (10000 + summed) + 5000) // 10000
    # Match the battle content guard without silently changing range or skills.
    for stat in ("hp", "attack", "defense", "resistance"):
        require_integer(stats[stat], int(stat in ("hp", "attack")), 1000000, "engine_bounds")
    require_integer(stats["intervalTicks"], 4, 1800, "engine_bounds")
    require_integer(stats["rangeBands"], 1, 3, "engine_bounds")
    return stats


def quote_rank(level, rank, copies):
    """A read-only quote for the target hero's own hero_copy balance; never a spend."""
    require_integer(level, 1, LEVELS["maxLevel"], "invalid_level")
    require_integer(rank, 0, len(RULES["ranks"]) - 1, "invalid_rank")
    require_integer(copies, 0, 2**63 - 1, "invalid_copies")
    if level < RULES["ranks"][rank]["minLevel"]:
        raise ValueError("rank_level_mismatch")
    if rank == len(RULES["ranks"]) - 1:
        return ("max_rank", 0)
    recipe = RULES["ranks"][rank + 1]
    if level < recipe["minLevel"]:
        return ("level_locked", recipe["copies"])
    if copies < recipe["copies"]:
        return ("insufficient_copies", recipe["copies"])
    return ("ready", recipe["copies"])
