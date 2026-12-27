import unittest
from copy import deepcopy

from validate import ContractError, read, validate_input, validate_result


class BattleContract(unittest.TestCase):
    def setUp(self):
        self.input = read("examples/input.json")
        self.result = read("examples/result.json")

    def rejects(self, code, fn, *args):
        with self.assertRaises(ContractError) as raised:
            fn(*args)
        self.assertEqual(code, raised.exception.code)

    def test_reference_pair(self):
        self.assertEqual(len(validate_input(self.input)), 10)
        validate_result(self.result, self.input)

    def test_unknown_version(self):
        self.rejects("VERSION_UNSUPPORTED", validate_input, read("examples/invalid-version.json"))

    def test_repeated_fighter_across_sides(self):
        self.rejects("DUPLICATE_FIGHTER", validate_input, read("examples/invalid-duplicate.json"))

    def test_repeated_slot(self):
        self.input["attacker"][1]["slot"] = 1
        self.rejects("DUPLICATE_SLOT", validate_input, self.input)

    def test_seed_cannot_be_a_lossy_js_number(self):
        self.input["seed"] = 9007199254740993
        self.rejects("INVALID_SHAPE", validate_input, self.input)

    def test_cannot_inject_actor_stats(self):
        self.input["attacker"][0]["attack"] = 8888
        self.rejects("INVALID_SHAPE", validate_input, self.input)

    def test_context_mismatch(self):
        self.result["snapshotId"] = "other"
        self.rejects("CONTEXT_MISMATCH", validate_result, self.result, self.input)

    def test_event_order(self):
        for key, value, code in (("seq", 9, "INVALID_SEQUENCE"), ("tick", 19, "INVALID_TICK"), ("tick", 41, "INVALID_TICK"), ("actor", "not-in-roster", "UNKNOWN_FIGHTER")):
            with self.subTest(key=key, value=value):
                changed = deepcopy(self.result)
                changed["events"][1][key] = value
                self.rejects(code, validate_result, changed, self.input)

    def test_unrecognized_event(self):
        self.result["events"][0]["kind"] = "unrecognized"
        self.rejects("INVALID_SHAPE", validate_result, self.result, self.input)

    def test_public_replay_without_seed_or_private_input(self):
        validate_result(self.result)
        self.assertNotIn("seed", self.result)
        self.assertNotIn("loadoutId", self.result["initialFighters"][0])

    def test_private_loadout_leak_rejected(self):
        self.rejects("INVALID_SHAPE", validate_result, read("examples/invalid-private-result.json"))

    def test_missing_or_malformed_initial_snapshot(self):
        for changed in (
            lambda result: result.pop("initialFighters"),
            lambda result: result["initialFighters"].pop(),
            lambda result: result["initialFighters"][0].pop("heroId"),
            lambda result: result["initialFighters"][0].update(side="neutral"),
            lambda result: result["initialFighters"][0].update(maxHp=0),
            lambda result: result["initialFighters"][0].update(hp=0),
            lambda result: result["initialFighters"][0].update(energy=-1),
            lambda result: result["initialFighters"][0].update(slot=6),
        ):
            with self.subTest(change=changed):
                result = deepcopy(self.result)
                changed(result)
                self.rejects("INVALID_SHAPE", validate_result, result, self.input)

    def test_initial_state_unknown_duplicate_and_context_mismatch(self):
        for key, value, code in (
            ("fighterId", "unknown", "UNKNOWN_FIGHTER"),
            ("fighterId", "d1", "ROSTER_MISMATCH"),
            ("slot", 2, "ROSTER_MISMATCH"),
            ("heroId", "another-hero", "ROSTER_MISMATCH"),
            ("side", "defender", "ROSTER_MISMATCH"),
        ):
            with self.subTest(key=key, value=value):
                changed = deepcopy(self.result)
                changed["initialFighters"][0][key] = value
                self.rejects(code, validate_result, changed, self.input)

    def test_initial_duplicate_ids_and_slots_without_server_input(self):
        for key, value, code in (("fighterId", "a2", "DUPLICATE_FIGHTER"), ("slot", 2, "DUPLICATE_SLOT")):
            with self.subTest(key=key):
                changed = deepcopy(self.result)
                changed["initialFighters"][0][key] = value
                self.rejects(code, validate_result, changed)

    def test_resource_ranges_and_server_snapshot_binding(self):
        trusted = deepcopy(self.result["initialFighters"])
        validate_result(self.result, self.input, resolved_initial=trusted)
        for key, value in (("hp", 101), ("energy", 1001)):
            with self.subTest(key=key):
                result = deepcopy(self.result)
                result["initialFighters"][0][key] = value
                self.rejects("INVALID_RANGE", validate_result, result)
        self.result["initialFighters"][0]["maxHp"] = 101
        self.rejects("SNAPSHOT_MISMATCH", lambda: validate_result(self.result, self.input, resolved_initial=trusted))

    def test_cast_targets_and_energy(self):
        for key, value, code in (("targets", ["nonexistent"], "UNKNOWN_FIGHTER"), ("targets", ["d1", "d1"], "INVALID_SHAPE")):
            with self.subTest(key=key):
                result = deepcopy(self.result)
                result["events"][0][key] = value
                self.rejects(code, validate_result, result)
        result = deepcopy(self.result)
        result["events"][2]["value"] = 1001
        self.rejects("INVALID_RANGE", validate_result, result)
        result = deepcopy(self.result)
        result["events"][2]["target"] = "nonexistent"
        self.rejects("UNKNOWN_FIGHTER", validate_result, result)

    def test_hp_replay_is_bounded_and_defeat_cannot_be_forged(self):
        result = deepcopy(self.result)
        result["events"][1]["amount"] = 101
        self.rejects("INVALID_HP", validate_result, result)
        result = deepcopy(self.result)
        result["events"][3]["amount"] = 19
        self.rejects("INVALID_HP", validate_result, result)
        result = deepcopy(self.result)
        result["events"] = result["events"][:2]
        result["events"][1]["amount"] = 100
        self.rejects("MISSING_DEFEAT", validate_result, result)
        result["events"].append({"kind": "defeat", "seq": 2, "tick": 20, "target": "d1"})
        validate_result(result)
        result["events"][-1]["target"] = "d2"
        self.rejects("INVALID_DEFEAT", validate_result, result)

    def test_elimination_requires_exhausted_side(self):
        fixture = read("examples/invalid-elimination-result.json")
        self.rejects("INVALID_ELIMINATION", validate_result, fixture, self.input)

    def test_elimination_winner_is_consistent_with_public_hp(self):
        for exhausted, outcome in (
            ({"attacker"}, "defender_win"),
            ({"defender"}, "attacker_win"),
            ({"attacker", "defender"}, "draw"),
        ):
            with self.subTest(exhausted=exhausted):
                result = deepcopy(self.result)
                result["events"] = []
                for fighter in result["initialFighters"]:
                    if fighter["side"] not in exhausted:
                        continue
                    target = fighter["fighterId"]
                    actor = "d1" if fighter["side"] == "attacker" else "a1"
                    result["events"].append({
                        "kind": "damage", "seq": len(result["events"]), "tick": 20,
                        "target": target, "actor": actor, "skill": "fixture",
                        "amount": fighter["hp"],
                    })
                    result["events"].append({
                        "kind": "defeat", "seq": len(result["events"]), "tick": 20,
                        "target": target,
                    })
                result["reason"] = "elimination"
                result["outcome"] = outcome
                validate_result(result, self.input)
                for incorrect in {"attacker_win", "defender_win", "draw"} - {outcome}:
                    result["outcome"] = incorrect
                    self.rejects("OUTCOME_MISMATCH", validate_result, result, self.input)

    def test_time_limit_outcome_is_governed_by_rules_version(self):
        for outcome in ("attacker_win", "defender_win", "draw"):
            with self.subTest(outcome=outcome):
                self.result["outcome"] = outcome
                validate_result(self.result, self.input)



if __name__ == "__main__":
    unittest.main()
