import json
import unittest
from pathlib import Path

from jsonschema import Draft202012Validator

from reference import Quote, quote, stats_at

HERE = Path(__file__).resolve().parent


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


RULES = read(HERE / "progression.json")
ROSTER = read(HERE.parents[1] / "catalog/v1/roster.json")
CAMPAIGN = read(HERE.parents[1] / "campaign/v1/campaign.json")
HEROES = {hero["heroId"]: hero for hero in ROSTER["heroes"]}


class ProgressionTest(unittest.TestCase):
    def test_contract_and_content_versions(self):
        schema = read(HERE / "progression.schema.json")
        Draft202012Validator.check_schema(schema)
        Draft202012Validator(schema).validate(RULES)
        self.assertEqual(RULES["rosterVersion"], ROSTER["catalogVersion"])
        for key in ["rosterVersion", "campaignVersion", "rulesVersion"]:
            self.assertEqual(RULES[key], CAMPAIGN[key])

    def test_prices_current_to_next_and_wallet_edges(self):
        self.assertEqual((RULES["startingLevel"], RULES["maxLevel"]), (1, 10))
        for level, price in enumerate([45, 60, 75, 90, 105, 120, 135, 150, 165], 1):
            with self.subTest(level=level):
                self.assertEqual(quote(RULES, level, price - 1), Quote(price, "insufficient_coins"))
                for funds in [price, price + 1]:
                    self.assertEqual(quote(RULES, level, funds), Quote(price, "ready"))
        for balance in [0, 1004, 2**63 - 1]:
            self.assertEqual(quote(RULES, 10, balance), Quote(None, "max_level"))
        for level, balance in [(0, 45), (11, 45), (1.5, 45), (True, 45),
                               (1, -1), (10, -1), (1, 2**63)]:
            with self.subTest(level=level, balance=balance), self.assertRaises(ValueError):
                quote(RULES, level, balance)

    def test_roster_projection_is_monotone_and_in_engine_bounds(self):
        for hero_id, hero in HEROES.items():
            base = hero["baseStats"]
            previous = stats_at(RULES, base, 1)
            self.assertEqual(previous, base)
            for level in range(2, 11):
                with self.subTest(hero=hero_id, level=level):
                    current = stats_at(RULES, base, level)
                    for key in ["hp", "attack", "defense", "resistance"]:
                        self.assertGreater(current[key], previous[key])
                        self.assertLessEqual(current[key], 1_000_000)
                    for key in ["rangeBands", "intervalTicks"]:
                        self.assertEqual(current[key], base[key])
                    previous = current

    def test_manual_example_and_preview_reset(self):
        # A half-way tie must not use bankers rounding (Vey: 106.5 -> 107).
        base = HEROES["vey"]["baseStats"]
        self.assertEqual(stats_at(RULES, base, 2), dict(
            hp=970, attack=107, defense=40, resistance=40, intervalTicks=22, rangeBands=3))
        self.assertEqual(stats_at(RULES, base, 10), dict(
            hp=1611, attack=159, defense=59, resistance=59, intervalTicks=22, rangeBands=3))
        preview = stats_at(RULES, base, 2)
        preview["attack"] = 0
        self.assertEqual(base["attack"], 100)
        self.assertEqual(stats_at(RULES, base, 1), base)

    def test_campaign_pacing_two_distinct_spending_choices(self):
        payouts = [n["firstClearCoins"] for n in CAMPAIGN["nodes"]]
        budget = sum(payouts)
        self.assertEqual(budget, 1004)
        prices = [quote(RULES, level, budget).price for level in range(1, 10)]
        self.assertEqual(sum(prices[:3]), 180)
        self.assertEqual(budget - sum(prices), 59)          # one L10
        self.assertEqual(budget - 5 * sum(prices[:3]), 104)  # five L4
        self.assertEqual(payouts[0], 40)
        # From zero: first clear + exactly 137s at 132/h affords 45, 136s do not.
        rate = CAMPAIGN["nodes"][0]["coinsPerHour"]
        self.assertLess(payouts[0] + rate * 136 // 3600, prices[0])
        self.assertEqual(payouts[0] + rate * 137 // 3600, prices[0])


if __name__ == "__main__":
    unittest.main()
