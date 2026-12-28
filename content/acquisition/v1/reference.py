"""Deterministic design oracle. Not a server, wallet or random-number generator."""

from dataclasses import dataclass


@dataclass(frozen=True)
class Basket:
    tickets: int
    misses: int
    owned: frozenset


def quote(pool, basket):
    """Integer basis points in immutable table order, not rounded percentages."""
    weights = [(row["heroId"], row["bp"]) for row in pool["weights"]]
    missing = [hero for hero, _ in weights if hero not in basket.owned]
    due = bool(missing) and basket.misses == pool["pityAfterDuplicates"]
    return missing, due, pool["pityChoiceCost"] if due else pool["choiceCost"]


def resolve(pool, basket, mode, *, roll=None, hero=None):
    """Pure: error or (basket, selected ID, copy grant). Server supplies roll."""
    missing, due, choice_cost = quote(pool, basket)
    if mode == "draw":
        if due:
            raise ValueError("choice_required")
        cost = pool["drawCost"]
        if hero is not None or type(roll) is not int or not 0 <= roll < 10000:
            raise ValueError("invalid_draw")
        edge = 0
        for row in pool["weights"]:
            edge += row["bp"]
            if roll < edge:
                hero = row["heroId"]
                break
    elif mode == "choose":
        if roll is not None or hero not in missing:
            raise ValueError("not_selectable")
        cost = choice_cost
    else:
        raise ValueError("invalid_mode")
    if basket.tickets < cost:
        raise ValueError("insufficient_earned")
    duplicate = hero in basket.owned
    misses = basket.misses + 1 if duplicate and missing else 0
    return (Basket(basket.tickets - cost, misses, basket.owned | {hero}),
            hero, pool["duplicateGrant"]["units"] if duplicate else 0)
