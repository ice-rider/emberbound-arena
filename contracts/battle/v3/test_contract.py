import copy
import json
import unittest
from fractions import Fraction
from itertools import permutations
from math import prod

from jsonschema import Draft202012Validator, ValidationError
from validate import HERE, STRUCTURE, longest_path, load, reject_duplicates, validate


class Contract(unittest.TestCase):
    def setUp(self):
        self.catalog = load(HERE / "examples/catalog.json")

    def test_known_good_and_schema(self):
        STRUCTURE.check_schema(STRUCTURE.schema)
        validate(self.catalog)

    def test_invalid_vectors(self):
        for spec in load(HERE / "examples/invalid-cases.json"):
            with self.subTest(spec=spec["case"]):
                obj = copy.deepcopy(self.catalog)
                dest = obj
                keys = spec["path"].strip("/").split("/")
                for key in keys[:-1]:
                    dest = dest[int(key)] if isinstance(dest, list) else dest[key]
                dest[keys[-1]] = spec["value"]
                error = ValidationError if spec["error"] == "schema" else ValueError
                with self.assertRaises(error):
                    validate(obj)

    def test_duplicate_key_refused_before_schema(self):
        with self.assertRaisesRegex(ValueError, "duplicate JSON key"):
            json.loads('{"op":"control","op":"damage"}', object_pairs_hook=reject_duplicates)

    def test_chain_and_permutation(self):
        # Proper diamond: memoized longest path must not hide a via-longer-prefix route.
        edges = {"basic":{"b","a"}, "a":{"b"}, "b":{"c"}, "c":{"d"}, "d":set()}
        self.assertEqual(longest_path(edges),4)
        edges["d"]={"e"}
        edges["e"]=set()
        self.assertEqual(longest_path(edges),5)
        edges["e"]={"basic"}
        with self.assertRaisesRegex(ValueError, "cycle"):
            longest_path(edges)
        for field in ("effects","bindings","groups"):
            self.catalog[field].reverse()
        validate(self.catalog)

    def test_real_catalog_reaction_depth_and_cycle(self):
        # Every edge can really emit damage; no false safety from a non-damaging node.
        dot = self.catalog["effects"][-1]
        for i in range(5):
            self.catalog["effects"].append(dict(dot,id=f"r-{i}"))
            self.catalog["bindings"].append({"id":f"b-{i}", "owner":"orra", "when":"hp-loss",
                                            "listenTo":"basic" if not i else f"r-{i-1}", "effect":f"r-{i}"})
        with self.assertRaisesRegex(ValueError,"too deep"):
            validate(self.catalog)
        self.catalog["bindings"][-5]["listenTo"]="r-4"
        with self.assertRaisesRegex(ValueError,"cycle"):
            validate(self.catalog)

    def test_versioned_numeric_oracle(self):
        # Conformance vectors, not an implementation or a server replay.
        def multiplier(factors):
            return min(4,prod((Fraction(f,10000) for f in factors),start=Fraction(1)))
        for v in load(HERE / "examples/damage-vectors.json"):
            with self.subTest(name=v["name"]):
                defense=v["defense"] if v["channel"]=="physical" else v["resistance"]
                for order in set(permutations(v["incoming"])):
                    for out in set(permutations(v["outgoing"])):
                        unshielded=int(Fraction(v["attack"]*v["coefficientBps"],100*(100+defense))
                                   *multiplier(out)*multiplier(order))
                        absorbed=min(unshielded,v["shield"])
                        self.assertEqual((unshielded,absorbed,unshielded-absorbed),
                                         (v["unshielded"],v["absorbed"],v["hpIntent"]))

    def test_semantic_catalog_constraints(self):
        for kind,mutate,why in [
                ("duplicate id",lambda d:d["effects"].append(d["effects"][0]),"duplicate effect"),
                ("reserved basic",lambda d:d["effects"][1].update(id="basic"),"reserved"),
                ("impossible trigger",lambda d:d["bindings"][3].update(listenTo="ten-point-ward"),"cannot deal damage"),
                ("threshold absent",lambda d:d["bindings"][3].update(when="hp-cross-down"),"threshold"),
                ("friendly DoT", lambda d:d["effects"][-1].update(selector={"which":"all-allies"}),"offensive"),
                ("unknown stack group", lambda d:d["effects"][1].update(group="elsewhere"),"unknown stacking group")]:
            with self.subTest(kind=kind):
                doc=copy.deepcopy(self.catalog)
                mutate(doc)
                with self.assertRaisesRegex(ValueError,why):
                    validate(doc)

    def test_no_battle_start_hp_or_duplicate_binding(self):
        for label, mutator, error, why in [
                ("invalid precombat DoT",
                 lambda c:c["bindings"][-1].update(when="battle-start"),
                 ValueError,"battle-start must be a status"),
                ("same meaning, new id",
                 lambda c:c["bindings"].append(dict(c["bindings"][0],id="extra-binding")),
                 ValueError,"duplicate semantic binding"),
                ("unknown shield semantics",
                 lambda c:c["effects"][2].update(mode="stack"),
                 ValidationError,""),
                ("absent shield semantics",
                 lambda c:c["effects"][2].pop("mode"),
                 ValidationError,"")]:
            with self.subTest(label=label):
                obj = copy.deepcopy(self.catalog)
                mutator(obj)
                with self.assertRaisesRegex(error, why):
                    validate(obj)

    def test_batch_conformance_vectors(self):
        # These are independent, point-in-time arithmetic/arbitration oracles.
        # They do not simulate skill lifecycles. All shields target one living unit;
        # all shield sources are allies, all damaging sources enemies.
        for vector in load(HERE / "examples/batch-vectors.json"):
            with self.subTest(case=vector["name"]):
                for guards in permutations(vector["guards"]):
                    for hits in permutations(vector["hits"]):
                        self.assertEqual(batch_oracle(vector, guards, hits), vector["expected"])

    def test_reaction_competition_and_budget(self):
        spec = load(HERE / "examples/reaction-vectors.json")
        for rule in spec["competitions"]:
            batch = spec["batches"][rule["batch"]]
            with self.subTest(case=rule["name"]):
                # One binding/owner/root and qualification tick per competition.
                # Both impacts in each fixture share the root; only descendant
                # action paths differ. Actual attribution is computed by the HP oracle.
                self.assertEqual(len({tuple(h["rank"][3:-1]) for h in batch["hits"]}),1)
                for hits in permutations(batch["hits"]):
                    result = batch_oracle(batch,batch["guards"],hits)
                    self.assertEqual((result["hp"],result["losses"],result["absorbed"]),
                                     (batch["expectedHp"],batch["expectedLosses"],batch["expectedAbsorbed"]))
                    def qualified(h):
                        if rule["when"]=="damage-resolved":
                            return h["amount"]>0
                        return result["losses"].get(h["id"],0)>0
                    eligible = [h for h in hits if qualified(h)]
                    chosen = None if rule["alreadyConsumed"] or not eligible else min(
                        eligible,key=lambda h:(-result["losses"].get(h["id"],0),h["rank"]))["id"]
                    self.assertEqual(chosen,rule["winner"])
                    # Count admission, not hits, eventual targets or outcomes.
                    self.assertEqual(int(chosen is not None),rule["admitted"])
        for case in spec["budgets"]:
            with self.subTest(case=case["name"]):
                self.assertEqual(case["tickBefore"]+case["admitted"]<=256
                                 and case["battleBefore"]+case["admitted"]<=16384,case["allowed"])

    def test_action_token_discriminant(self):
        # The two author-chosen IDs are legal. They cannot shadow the direct
        # discriminator or each other, even with the same remaining path.
        catalog = copy.deepcopy(self.catalog)
        catalog["bindings"][0]["id"] = "direct"
        catalog["bindings"][1]["id"] = "basic"
        validate(catalog)
        schema = {"$ref":"#/$defs/actionToken","$defs":STRUCTURE.schema["$defs"]}
        checker = Draft202012Validator(schema)
        spec = load(HERE / "examples/action-token-vectors.json")
        tokens = []
        for obj in spec["valid"]:
            checker.validate(obj)
            tokens.append((obj["kind"],obj.get("bindingId","")))
        self.assertEqual(len(set(tokens)),len(tokens))
        for obj in spec["invalid"]:
            with self.assertRaises(ValidationError):
                checker.validate(obj)
        # The internal key is not an accepted input field on an authored effect.
        catalog["effects"][0]["actionToken"] = spec["valid"][0]
        with self.assertRaises(ValidationError):
            validate(catalog)

    def test_duplicate_action_key_fails_before_batch(self):
        v = load(HERE / "examples/batch-vectors.json")[0]
        hit = v["hits"][0]
        with self.assertRaisesRegex(ValueError, "duplicate action key"):
            batch_oracle(v, v["guards"], [hit, dict(hit, id="not-a-fix")])


def batch_oracle(v, guards, hits):
    tick, start = v["tick"], v["startHp"]
    reasons, eligible = {}, []
    for g in guards:
        if g["start"] > tick:
            continue
        if g["end"] <= tick:
            reasons[g["id"]] = "expired"
        elif not g["sourceAlive"] and g["sourceDeath"] == "remove":
            reasons[g["id"]] = "source-ko"
        elif g["start"] < tick and g["dispellable"] and v["dispelShield"]:
            reasons[g["id"]] = "dispelled"
        else:
            eligible.append(g)
    # Within one source/effect, newer start takes precedence. In these fixtures
    # a simultaneous refresh differs only by its canonical root ordinal.
    sorted_latest = sorted(eligible,key=lambda g:(-g["start"],g["ordinal"]))
    pairs = {}
    for g in sorted_latest:
        key = (g["sourceSlot"],g["effectId"])
        if key in pairs:
            reasons[g["id"]] = "replaced"
        else:
            pairs[key] = g
    candidates = sorted(pairs.values(),key=lambda g:(-g["points"],-g["priority"],-g["end"],
                                                   g["effectId"],g["sourceSlot"]))
    winner = candidates[0] if candidates else None
    for g in candidates[1:]:
        reasons[g["id"]] = "replaced"
    # ActionKey is represented by the fully relative ImpactRank fixture.
    # Convert descendant path lists into nested tuples for hashing.
    ranks = [tuple(h["rank"][:-1])+tuple(tuple(p) for p in h["rank"][-1]) for h in hits]
    if len(set(ranks)) != len(ranks):
        raise ValueError("duplicate action key")
    resolved = {h["id"]:h["amount"] for h in hits}
    positive = sorted((h for h in hits if h["amount"]>0),
                      key=lambda h:(-h["amount"],h["rank"]))
    absorbed = {}
    if winner and positive:
        target = positive[0]
        amount = min(winner["points"],target["amount"])
        absorbed[target["id"]] = amount
        resolved[target["id"]] -= amount
        reasons[winner["id"]] = "depleted"
    hp = min(v["maxHp"],max(0,start+v["heal"]-sum(resolved.values())))
    remaining_loss = max(0,start-hp)
    losses = {}
    for h in sorted(hits,key=lambda h:(-resolved[h["id"]],h["rank"])):
        amount = min(remaining_loss,resolved[h["id"]])
        if amount:
            losses[h["id"]] = amount
            remaining_loss -= amount
    return {"winner":winner["id"] if winner else None,"absorbed":absorbed,
            "hp":hp,"losses":losses,"reasons":reasons}
