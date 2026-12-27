import copy
import json
import unittest
from jsonschema import ValidationError
from validate import HERE, SCHEMA, Draft202012Validator, validate


class ReplayContract(unittest.TestCase):
    def setUp(self):
        self.example = json.loads((HERE / "examples/result.json").read_text())

    def test_wire_fixture(self):
        Draft202012Validator.check_schema(SCHEMA)
        validate(self.example)

    def test_forbidden_changes(self):
        for label in ("private_seed", "unknown_event", "v1_tag", "bad_seq", "bad_winner", "teleport", "missing_hp", "unknown_effect", "bad_absorption", "wrong_source", "empty_cast", "controlled_cast", "defeated_actor"):
            with self.subTest(label=label):
                r = copy.deepcopy(self.example)
                if label == "private_seed":
                    r["seed"] = "0000000000000001"
                elif label == "unknown_event":
                    r["events"][0]["kind"] = "unversioned"
                elif label == "v1_tag":
                    r["contractVersion"] = "battle.v1"
                elif label == "bad_seq":
                    r["events"][-1]["seq"] += 1
                elif label == "bad_winner":
                    r["outcome"] = "draw"
                elif label == "teleport":
                    next(e for e in r["events"] if e["kind"] == "move")["to"] = {"x":12,"y":6}
                elif label == "empty_cast":
                    next(e for e in r["events"] if e["kind"] == "cast")["targets"] = []
                elif label == "controlled_cast":
                    mark = next(e for e in r["events"] if e["kind"] == "effect_applied" and e["effect"] == "control")
                    i = mark["seq"]+1
                    r["events"].insert(i, {"kind":"cast","seq":i,"tick":mark["tick"],"actor":mark["target"],"skill":"bad-skill","targets":[mark["actor"]],"windupTicks":1,"recoveryTicks":1})
                    for seq,e in enumerate(r["events"]): e["seq"]=seq
                elif label == "defeated_actor":
                    mark = next(e for e in r["events"] if e["kind"] == "defeat")
                    impact = next(e for e in r["events"][mark["seq"]+1:] if e["kind"] == "damage")
                    impact["actor"] = mark["target"]
                elif label == "bad_absorption":
                    next(e for e in r["events"] if e["kind"] == "shield_absorb")["amount"] = 1000000
                elif label == "wrong_source":
                    next(e for e in r["events"] if e["kind"] == "effect_ended")["skill"] = "stranger"
                elif label == "unknown_effect":
                    next(e for e in r["events"] if e["kind"] == "effect_applied")["effect"] = "unversioned"
                else:
                    next(e for e in r["events"] if e["kind"] == "damage")["amount"] += 1000000
                with self.assertRaises((ValueError, ValidationError)):
                    validate(r)

