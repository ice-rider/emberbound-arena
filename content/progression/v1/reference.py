"""Pure design oracle, not the live server and not a source of player balances."""

from dataclasses import dataclass


def require_integer(value, minimum, maximum, name):
    if type(value) is not int or not minimum <= value <= maximum:
        raise ValueError(f"{name} must be an integer in [{minimum}, {maximum}]")


def check_level(rules, level):
    require_integer(level, rules["startingLevel"], rules["maxLevel"], "level")


def stats_at(rules, base, level):
    """Project from L1 once, preserving action cadence and range."""
    check_level(rules, level)
    steps = level - rules["startingLevel"]
    stats = dict(base)
    for name, gain in rules["statGrowthBps"].items():
        stats[name] = (base[name] * (10000 + steps * gain) + 5000) // 10000
    return stats


@dataclass(frozen=True)
class Quote:
    price: int | None
    status: str


def quote(rules, level, balance):
    """Read-only one-step quotation; no skill/gacha/XP or spend side effects."""
    check_level(rules, level)
    require_integer(balance, 0, 2**63 - 1, "balance")
    if level == rules["maxLevel"]:
        return Quote(None, "max_level")
    cost = rules["stepCost"]
    price = cost["first"] + (level - rules["startingLevel"]) * cost["increment"]
    return Quote(price, "ready" if balance >= price else "insufficient_coins")
