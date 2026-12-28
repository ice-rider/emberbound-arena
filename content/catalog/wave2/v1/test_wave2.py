import copy
import unittest

from jsonschema.exceptions import ValidationError

from validate import HERE, read, validate, validate_matrix


class Wave2Tests(unittest.TestCase):
    def setUp(self):
        self.extension = read(HERE / "extension.json")

    def test_exact_proposal_and_matrix(self):
        ids = validate(self.extension)
        self.assertEqual(len(ids), 20)
        counts = validate_matrix(read(HERE / "matrix.json"), ids)
        self.assertEqual(len(counts), 20)

    def test_reject_extension_mutations(self):
        changes = (
            lambda x: x.update(catalogVersion="roster.v1"),
            lambda x: x["heroes"][0].update(heroId="orra"),
            lambda x: x["heroes"][0].update(partner="missing"),
            lambda x: x["heroes"][0]["signature"].update(target="enemy-front-row"),
            lambda x: x["heroes"][1]["signature"].update(effect="physical"),
            lambda x: x["heroes"][0]["baseStats"].update(hp=0),
            lambda x: x["heroes"][0]["baseStats"].update(attack=66),
            lambda x: x["heroes"].pop(),
        )
        for index, mutate in enumerate(changes):
            with self.subTest(index=index):
                bad = copy.deepcopy(self.extension)
                mutate(bad)
                with self.assertRaises((ValueError, ValidationError)):
                    validate(bad)

    def test_reject_fixture_mutations(self):
        ids = validate(self.extension)
        changes = (
            lambda x: x["cases"].pop(),
            lambda x: x["cases"][0].update(level=2),
            lambda x: x["cases"][0]["attacker"][0].update(heroId="missing"),
            lambda x: x["cases"][0]["defender"][1].update(slot=1),
            lambda x: x["cases"][0].update(mirrorExact=False),
            lambda x: x["cases"][1].update(attacker=x["cases"][0]["attacker"]),
        )
        for index, mutate in enumerate(changes):
            with self.subTest(index=index):
                bad = read(HERE / "matrix.json")
                mutate(bad)
                with self.assertRaises(ValueError):
                    validate_matrix(bad, ids)


if __name__ == "__main__":
    unittest.main()
