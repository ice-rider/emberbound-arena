import copy
import unittest
from jsonschema import ValidationError
from validate import HERE, read, validate

CAMPAIGN = read(HERE / "campaign.json")
ROSTER = read(HERE.parents[1] / "catalog/v1/roster.json")


class CampaignTest(unittest.TestCase):
    def test_authored_campaign_and_order_independence(self):
        data = copy.deepcopy(CAMPAIGN)
        data["nodes"].reverse()
        validate(data, ROSTER)

    def test_rejects_bad_content(self):
        # Each mutation has a different failure mode. Duplicated slots are
        # deliberately paired with different heroes so uniqueItems is not enough.
        bad = [
            ("seed", "ABCDEF0123456789"), ("firstClearCoins", -1),
            ("coinsPerHour", 601), ("map", {"x": 101, "y": 45}),
            ("archetypeId", "unknown"), ("requiresAll", ["stage-2-2"]),
            ("requiresAll", []), ("requiresAll", ["stage-1-1", "stage-1-1"]),
            ("coinsPerHour", 120), ("id", "stage-1-1"),
            ("chapterId", "hollow-aqueduct"), ("seed", CAMPAIGN["nodes"][0]["seed"]),
        ]
        for key, value in bad:
            with self.subTest(key=key, value=value):
                data = copy.deepcopy(CAMPAIGN)
                data["nodes"][1][key] = value
                with self.assertRaises((ValueError, ValidationError)):
                    validate(data, ROSTER)

    def test_rejects_bad_defenders(self):
        for key, value in [("heroId", "not-in-roster"), ("heroId", "orra"), ("slot", 1)]:
            with self.subTest(key=key, value=value):
                data = copy.deepcopy(CAMPAIGN)
                data["nodes"][0]["defenders"][1][key] = value
                with self.assertRaises(ValueError):
                    validate(data, ROSTER)

    def test_reward_schedule_snapshot(self):
        pairs = [(n["firstClearCoins"], n["coinsPerHour"]) for n in CAMPAIGN["nodes"]]
        self.assertEqual(pairs, [(40,132),(48,144),(48,144),(64,156),(72,168),(100,180),
                                 (80,192),(88,204),(88,204),(104,216),(112,228),(160,252)])
        self.assertEqual(sum(coins for coins, _ in pairs), 1004)
        self.assertEqual(CAMPAIGN["economy"], {"baseCoinsPerHour": 120, "capSeconds": 36000})
