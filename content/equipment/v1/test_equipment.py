import copy
import itertools
import unittest

from jsonschema import Draft202012Validator

from oracle import CONTENT, HERE, HEROES, ITEMS, RULES, SLOTS, project, quote_rank, read


class EquipmentContract(unittest.TestCase):
    def test_strict_schema_rejects_recursive_hooks_and_untyped_values(self):
        schema = read(HERE / "equipment.schema.json")
        Draft202012Validator.check_schema(schema)
        check = Draft202012Validator(schema)
        check.validate(RULES)
        for key, value in [("attack", 0), ("bonusFromAttack", 800), ("attack", True),
                           ("attack", -3001), ("attack", "100")]:
            broken = copy.deepcopy(RULES)
            broken["items"][0]["bps"][key] = value
            self.assertFalse(check.is_valid(broken), key)

    def test_tables_join_existing_campaign_roles_sources_and_rank_paths(self):
        campaign = read(CONTENT / "campaign/v1/campaign.json")
        progression = read(CONTENT / "progression/v1/progression.json")
        for key in ["rosterVersion", "campaignVersion", "rulesVersion", "progressionVersion"]:
            self.assertEqual(RULES[key], progression[key])
        self.assertEqual(campaign["campaignVersion"], RULES["campaignVersion"])
        nodes = {n["id"] for n in campaign["nodes"]}
        roles = list(itertools.chain.from_iterable(RULES["classes"].values()))
        self.assertEqual(len(roles), len(set(roles)))
        self.assertEqual(set(roles), {h["role"] for h in HEROES.values()} |
                         {"row-warden", "rear-mender", "line-breaker"})
        choice = RULES["starterCopyChoice"]
        self.assertIn(choice["nodeId"], nodes)
        self.assertEqual(set(choice["eligibleHeroIds"]), set(HEROES))
        self.assertEqual(len(ITEMS), len(RULES["items"]))
        self.assertEqual([r["rank"] for r in RULES["ranks"]], [0,1,2])
        for item in ITEMS.values():
            self.assertIn(item["nodeId"], nodes)
            self.assertIn(item["slot"], RULES["ranks"][item["minRank"]]["openedSlots"])
            # Positive interval is slower, not an advantage.
            utility = [v if s != "intervalTicks" else -v for s,v in item["bps"].items()]
            self.assertLess(min(utility), 0)
            self.assertGreater(max(utility), 0)
        for role in roles:
            for slot in SLOTS:
                eligible = [i for i in ITEMS.values() if i["slot"] == slot
                            and any(role in RULES["classes"][c] for c in i["classes"])]
                self.assertGreaterEqual(len(eligible), 2, (role, slot))

    def test_compatibility_vectors(self):
        vectors = [
            ("vey",0,"grip","cadence-reed",None), ("iven",0,"grip","impact-spindle",None),
            ("orra",0,"grip","braced-loop",None), ("brannoc",0,"mantle","tide-lining",None),
            ("vey",0,"grip","ballast-loop","class_mismatch"),
            ("orra",0,"mantle","braced-loop","wrong_slot"),
            ("drost",0,"seal","silt-imprint","rank_locked"),
            ("kirsa",1,"seal","split-imprint","rank_locked"),
            ("elun",2,"seal","split-imprint",None)]
        for hero,rank,slot,item,err in vectors:
            with self.subTest(hero=hero, item=item, rank=rank):
                if err:
                    with self.assertRaisesRegex(ValueError, err):
                        project(HEROES[hero], 6, rank, [(slot,item)])
                else:
                    self.assertGreater(project(HEROES[hero],6,rank,[(slot,item)])["hp"],0)

    def test_hand_calculated_loadouts_and_skill_observables(self):
        hero = HEROES["vey"]; original = copy.deepcopy(hero)
        for item,expected,damage in [("cadence-reed",(890,90,38,38,18,3),45),
                                     ("impact-spindle",(890,116,38,38,25,3),58)]:
            s = project(hero,1,0,[("grip",item)])
            keys = ("hp","attack","defense","resistance","intervalTicks","rangeBands")
            self.assertEqual(tuple(s[k] for k in keys), expected)
            self.assertEqual(s["attack"] * 10000 // (100 * (100+100)), damage)
        # 107 * 0.9 -> 96; intervals -1800 -1100 limited at -2000.
        gear=[("grip","cadence-reed"),("stride","hollow-last"),("mantle","chalk-mantle")]
        expected=dict(hp=863,attack=96,defense=50,resistance=34,intervalTicks=18,rangeBands=3)
        for ordering in itertools.permutations(gear):
            self.assertEqual(project(hero,2,0,ordering), expected)
        self.assertEqual(hero,original)

    def test_empty_gear_preserves_level_and_skill_definitions(self):
        for h in HEROES.values():
            self.assertEqual(project(h,1,0,[]),h["baseStats"])
        self.assertEqual(project(HEROES["vey"],10,0,[]),
                         dict(hp=1611,attack=159,defense=59,resistance=59,intervalTicks=22,rangeBands=3))

    def test_all_legal_loadouts_and_level_extremes_remain_bounded(self):
        for h in HEROES.values():
            options=[[None]+[(s,i["id"]) for i in ITEMS.values() if i["slot"] == s
                             and any(h["role"] in RULES["classes"][c] for c in i["classes"])] for s in SLOTS]
            for loadout in itertools.product(*options):
                gear=[x for x in loadout if x]
                for lv in [6,10]:
                    project(h,lv,2,gear)  # checks the accepted engine envelope

    def test_fail_closed_and_ascension_quotes(self):
        h=HEROES["orra"]
        for level,rank,gear,err in [
            (1,1,[],"rank_level_mismatch"),(10,3,[],"invalid_rank"),(True,0,[],"invalid_level"),
            (3,1,[("grip","alien")],"unknown_item"),
            (3,1,[("grip","braced-loop"),("grip","ballast-loop")],"duplicate_slot")]:
            with self.assertRaisesRegex(ValueError,err):
                project(h,level,rank,gear)
        with self.assertRaisesRegex(ValueError,"unknown_role"):
            project(dict(h,role="unknown"),1,0,[])
        for args,expected in [((2,0,1),("level_locked",1)),((3,0,0),("insufficient_copies",1)),
                              ((3,0,1),("ready",1)),((6,1,1),("insufficient_copies",2)),
                              ((6,1,2),("ready",2)),((10,2,99),("max_rank",0))]:
            self.assertEqual(quote_rank(*args),expected)
