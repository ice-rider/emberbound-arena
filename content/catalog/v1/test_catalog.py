import unittest

from jsonschema.exceptions import ValidationError

from validate import read_catalog, validate


class RosterBoundaries(unittest.TestCase):
    def test_authored_catalog_and_unordered_formation(self):
        catalog = read_catalog()
        # Positions come from slots, never an item's array index.
        for encounter in catalog["encounters"]:
            encounter["counterFormation"].reverse()
        validate(catalog)

    def test_content_errors_rejected_before_publication(self):
        def replace(path, value):
            data = read_catalog()
            node = data
            for key in path[:-1]:
                node = node[key]
            node[path[-1]] = value
            return data

        for path, value, reason in [
            (["heroes", 1, "heroId"], "orra", "duplicate heroId"),
            (["heroes", 0, "partner"], "missing", "unknown roster reference"),
            (["heroes", 0, "baseStats", "intervalTicks"], 0, "minimum"),
            (["heroes", 0, "signature", "target"], "enemy-front", "illegal target"),
            (["encounters", 0, "defenders", 0, "slot"], 2, "invalid slots"),
            (["encounters", 0, "counterFormation", 0, "heroId"], "drost", "not a same-roster control"),
        ]:
            with self.subTest(path=path):
                with self.assertRaisesRegex((ValueError, ValidationError), reason):
                    validate(replace(path, value,))


if __name__ == "__main__":
    unittest.main()
