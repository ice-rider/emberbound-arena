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


if __name__ == "__main__":
    unittest.main()
