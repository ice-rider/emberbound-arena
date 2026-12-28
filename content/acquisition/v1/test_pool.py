import json
from pathlib import Path
import sys
import unittest

from jsonschema import Draft202012Validator
from referencing import Registry, Resource

from reference import Basket, quote, resolve

HERE = Path(__file__).resolve().parent
CONTENT = HERE.parents[1]


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


POOL = read(HERE / "pool.json")
CAT = read(CONTENT / "catalog/v1/roster.json")
START = frozenset(h["heroId"] for h in CAT["heroes"])
IDS = {h["heroId"] for h in POOL["recruits"]}
CAMPAIGN = read(CONTENT / "campaign/v1/campaign.json")


class Contract(unittest.TestCase):
    def test_validate_data_and_engine_compatible_signatures(self):
        old = read(CONTENT / "catalog/v1/roster.schema.json")
        schema = read(HERE / "pool.schema.json")
        Draft202012Validator.check_schema(schema)
        registry = Registry().with_resource("urn:emberbound:catalog:v1", Resource.from_contents(old))
        Draft202012Validator(schema, registry=registry).validate(POOL)
        self.assertEqual(len(START), 10)
        self.assertEqual(len(IDS), 3)
        self.assertFalse(START & IDS)
        self.assertEqual({w["heroId"] for w in POOL["weights"]}, IDS)
        self.assertEqual(sum(w["bp"] for w in POOL["weights"]), 10000)
        self.assertEqual(POOL["campaignVersion"], CAMPAIGN["campaignVersion"])
        self.assertEqual(POOL["starterCatalog"], CAT["catalogVersion"])
        old_sigs = {h["signature"]["id"] for h in CAT["heroes"]}
        compatible = {(h["signature"]["effect"], h["signature"]["target"]) for h in CAT["heroes"]}
        for h in POOL["recruits"]:
            self.assertTrue(h["partner"] in START and h["counter"] in START)
            self.assertIn((h["signature"]["effect"], h["signature"]["target"]), compatible)
            self.assertNotIn(h["signature"]["id"], old_sigs)
        self.assertEqual(len({h["signature"]["id"] for h in POOL["recruits"]}), len(IDS))
        growth = read(CONTENT / "progression/v1/progression.json")
        self.assertEqual(growth["progressionVersion"], POOL["progressionVersion"])
        # Import the real Stage02 design oracle without shadowing our own reference module.
        import importlib.util
        spec = importlib.util.spec_from_file_location("progression_v1_reference", CONTENT / "progression/v1/reference.py")
        module = importlib.util.module_from_spec(spec)
        sys.modules[spec.name] = module
        spec.loader.exec_module(module)
        for h, hp2, atk2 in zip(POOL["recruits"], [1461, 954, 1085], [79, 93, 109], strict=True):
            stats = module.stats_at(growth, h["baseStats"], 2)
            self.assertEqual((stats["hp"], stats["attack"]), (hp2, atk2))
            self.assertEqual(stats["rangeBands"], h["baseStats"]["rangeBands"])

    def test_probability_exhaustive(self):
        from collections import Counter
        basket = Basket(1, 0, START)
        counts = Counter(resolve(POOL, basket, "draw", roll=r)[1] for r in range(10000))
        self.assertEqual(counts, {"avren": 4000, "liora": 3500, "veskar": 2500})
        for r, hero in [(0,"avren"),(3999,"avren"),(4000,"liora"),(7499,"liora"),(7500,"veskar"),(9999,"veskar")]:
            self.assertEqual(resolve(POOL,basket,"draw",roll=r)[1], hero)

    def test_a_existing_veteran_backfill_and_first_new_hero(self):
        # Design oracle: persisted unique clear IDs, not requests or historical coin amounts.
        clears = [(POOL["campaignVersion"], n["id"]) for n in CAMPAIGN["nodes"]]
        self.assertEqual(len(clears), 12)
        credited = set()
        earned = []
        for batch in (clears + clears, clears):
            source_ids = set(batch)
            earned.append(len(source_ids - credited) * POOL["ticketsPerFirstClear"])
            credited |= source_ids
        self.assertEqual(earned, [12, 0])
        b, hero, copies = resolve(POOL, Basket(sum(earned), 0, START), "draw", roll=3999)
        self.assertEqual((b, hero, copies), (Basket(11, 0, START | {"avren"}), "avren", 0))

    def test_b_pity_on_exact_boundary_survives_reload(self):
        b = Basket(3, 0, START | {"avren"})
        for roll, misses in [(0,1),(3999,2)]:
            b, hero, copies = resolve(POOL,b,"draw",roll=roll)
            self.assertEqual((hero,copies,b.misses), ("avren",1,misses))
        wire = json.dumps([b.tickets,b.misses,sorted(b.owned)])
        t,m,ids = json.loads(wire)
        b = Basket(t,m,frozenset(ids))
        self.assertEqual(quote(POOL,b), (["liora","veskar"], True, 1))
        with self.assertRaisesRegex(ValueError,"choice_required"):
            resolve(POOL,b,"draw",roll=4000)
        with self.assertRaisesRegex(ValueError,"not_selectable"):
            resolve(POOL,b,"choose",hero="avren")
        self.assertEqual(resolve(POOL,b,"choose",hero="liora"),
                         (Basket(0,0,START | {"avren","liora"}),"liora",0))

    def test_c_direct_choice_and_no_paid_fallback(self):
        b, hero, copies = resolve(POOL,Basket(3,0,START),"choose",hero="veskar")
        self.assertEqual((b,hero,copies),(Basket(0,0,START | {"veskar"}),"veskar",0))
        with self.assertRaisesRegex(ValueError,"insufficient_earned"):
            resolve(POOL,b,"draw",roll=42)
        with self.assertRaisesRegex(ValueError,"invalid_mode"):
            resolve(POOL,b,"paid")
        for target in ("avren","liora"):
            with self.assertRaisesRegex(ValueError,"insufficient_earned"):
                resolve(POOL,b,"choose",hero=target)

    def test_d_full_pool_compensates_without_phantom_guarantee(self):
        b = Basket(1,0,START | IDS)
        self.assertEqual(quote(POOL,b),([],False,3))
        with self.assertRaisesRegex(ValueError,"not_selectable"):
            resolve(POOL,b,"choose",hero="veskar")
        b,hero,copies = resolve(POOL,b,"draw",roll=7500)
        self.assertEqual((b,hero,copies),(Basket(0,0,START | IDS),"veskar",1))
        with self.assertRaisesRegex(ValueError,"insufficient_earned"):
            resolve(POOL,b,"draw",roll=1)
