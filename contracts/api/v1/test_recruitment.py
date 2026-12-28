"""Check strict wire boundaries without importing the Go service."""
import json
from pathlib import Path
import unittest

from jsonschema import Draft202012Validator

ROOT = Path(__file__).parent
DOC = json.loads((ROOT / "recruitment.schema.json").read_text())


def validator(name):
    schema = {**DOC, "$ref": "#/$defs/" + name}
    Draft202012Validator.check_schema(schema)
    return Draft202012Validator(schema)


class RecruitmentWire(unittest.TestCase):
    def test_only_earned_intents(self):
        v = validator("intent")
        draw = {"poolVersion": "shoal.v1", "mode": "draw"}
        self.assertTrue(v.is_valid(draw))
        self.assertTrue(v.is_valid({**draw, "mode": "choose", "heroId": "veskar"}))
        for bad in [{"heroId": "avren"}, {"owner": "other"}, {"tickets": 2},
                    {"roll": 0}, {"weight": 100}, {"currency": "paid"},
                    {"poolVersion": "shoal.v2"}, {"mode": "choose"}]:
            with self.subTest(bad=bad):
                self.assertFalse(v.is_valid({**draw, **bad}))

    def test_no_entropy_in_receipt(self):
        v = validator("receipt")
        data = {"poolVersion": "shoal.v1", "mode": "draw", "ticketsSpent": 1,
                "tickets": 0, "heroId": "liora", "outcome": "duplicate",
                "grant": {"kind": "hero_copy", "units": 1}, "missesBefore": 0, "missesAfter": 1}
        self.assertTrue(v.is_valid(data))
        for delta in [{"seed": "0"}, {"roll": 4500}, {"missesAfter": 3},
                      {"grant": {"kind": "coins", "units": 15}}, {"tickets": -1}]:
            self.assertFalse(v.is_valid({**data, **delta}))

    def test_trial_remains_closed_but_owned_campaign_extends(self):
        def hero_ids(file):
            doc = json.loads((ROOT / file).read_text())
            return set(doc["properties"]["formation"]["items"]["properties"]["heroId"]["enum"])
        base = hero_ids("simulate-request.schema.json")
        self.assertEqual(len(base), 10)
        self.assertEqual(hero_ids("campaign-battle-request.schema.json") - base,
                         {"avren", "liora", "veskar"})


if __name__ == "__main__":
    unittest.main()
