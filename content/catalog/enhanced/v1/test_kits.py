"""Validate authored enhancement data against the already accepted v3 contract."""
import copy
import hashlib
import json
import sys
import unittest
from fractions import Fraction
from pathlib import Path

from jsonschema import Draft202012Validator, ValidationError

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
sys.path.insert(0, str(ROOT / "contracts/battle/v3"))
from validate import load, validate as validate_effects

SCHEMA = Draft202012Validator(load(HERE / "kits.schema.json"))
STARTERS = {h["heroId"]:h for h in load(ROOT / "content/catalog/v1/roster.json")["heroes"]}


def validate_manifest(manifest, effects, source_effect_bytes):
    SCHEMA.validate(manifest)
    if hashlib.sha256(source_effect_bytes).hexdigest() != manifest["effectsSHA256"]:
        raise ValueError("effect digest mismatch")
    validate_effects(effects)
    if manifest["allowedHeroIds"] != sorted(STARTERS):
        raise ValueError("wrong starter slice")
    bindings = {b["id"]:b for b in effects["bindings"]}
    definitions = {e["id"]:e for e in effects["effects"]}
    claimed = set()
    def claim(identity, hero, allowed):
        if identity in claimed or identity not in bindings:
            raise ValueError("ambiguous binding")
        b = bindings[identity]
        if b["owner"] != hero or b["when"] not in allowed:
            raise ValueError("binding owner or trigger mismatch")
        claimed.add(identity)
        return definitions[b["effect"]]
    migrated=set()
    for baseline in manifest["baselineAuthored"]:
        hero=baseline["heroId"]
        if hero not in STARTERS:
            raise ValueError("unknown baseline hero")
        sig=STARTERS[hero]["signature"]
        effect=claim(baseline["bindingId"],hero,{"signature"})
        target_modes={"own-front-row":"ally-front","enemy-front-row":"enemy-front"}
        if (hero in migrated or baseline["signatureId"]!=sig["id"] or
            effect["selector"]["which"]!=target_modes.get(sig["target"]) or
            effect["coefficientBps"]!=sig["attackBps"] or
            (sig["effect"]=="heal" and effect["op"]!="heal") or
            (sig["effect"]=="arcane" and (effect["op"]!="damage" or effect["channel"]!="arcane"))):
            raise ValueError("baseline not equivalent")
        migrated.add(hero)
    if migrated!={"tovrin","saeli"}:
        raise ValueError("wrong baseline set")
    seen=set()
    names={h["signature"]["id"] for h in STARTERS.values()}
    for k in manifest["kits"]:
        hero=k["heroId"]
        if hero not in STARTERS:
            raise ValueError("unknown enhanced hero")
        if hero in seen or k["signatureId"]!=STARTERS[hero]["signature"]["id"]:
            raise ValueError("duplicate/wrong original kit")
        seen.add(hero)
        for role,triggers in (("secondary",{"secondary"}),
                              ("passive",{"battle-start","damage-resolved","hp-loss","hp-cross-down","knockout"})):
            c=k[role]
            if c["skillId"]=="basic" or c["skillId"] in names:
                raise ValueError("duplicate skill identity")
            names.add(c["skillId"])
            for b in c["bindingIds"]:
                claim(b,hero,triggers)
        s=k["secondary"]
        if not (s["firstReadyTick"] < s["cooldownTicks"] and
                s["windupTicks"] + s["recoveryTicks"] < s["cooldownTicks"]):
            raise ValueError("invalid secondary cooldown")
    if seen!={"orra","iven","vey","neme"} or claimed!=set(bindings):
        raise ValueError("wrong kit set or unclaimed effect binding")


class KitsContract(unittest.TestCase):
    def setUp(self):
        self.manifest=load(HERE/"kits.json")
        self.effects=load(HERE/"effects.json")
        self.raw=(HERE/"effects.json").read_bytes()

    def test_canonical_authored_product(self):
        SCHEMA.check_schema(SCHEMA.schema)
        validate_manifest(self.manifest,self.effects,self.raw)
        self.assertEqual((len(self.effects["effects"]),len(self.effects["bindings"])),(11,11))

    def test_closed_schedule_schema(self):
        for case,mutate in [
            ("client override",lambda m:m.update(attack=1000)),
            ("empty hero ID",lambda m:m["kits"][0].update(heroId="")),
            ("invalid cooldown",lambda m:m["kits"][0]["secondary"].update(cooldownTicks=0)),
            ("duplicate reference",lambda m:m["kits"][0]["secondary"]["bindingIds"].append(m["kits"][0]["secondary"]["bindingIds"][0])),
            ("malformed digest",lambda m:m.update(effectsSHA256="wrong")),
        ]:
            with self.subTest(case=case):
                m=copy.deepcopy(self.manifest);mutate(m)
                with self.assertRaises(ValidationError):
                    SCHEMA.validate(m)

    def test_semantic_cross_references(self):
        for case,mutate in [
            ("unknown binding",lambda m:m["kits"][0]["secondary"].update(bindingIds=["missing"])),
            ("wrong owner",lambda m:m["kits"][0]["secondary"].update(bindingIds=m["kits"][1]["secondary"]["bindingIds"])),
            ("wrong signature ID",lambda m:m["kits"][0].update(signatureId="other")),
            ("secondary overlap",lambda m:m["kits"][0]["secondary"].update(firstReadyTick=161)),
            ("digest mismatch",lambda m:m.update(effectsSHA256="0"*64)),
        ]:
            with self.subTest(case=case):
                m=copy.deepcopy(self.manifest);mutate(m)
                with self.assertRaises(ValueError):
                    validate_manifest(m,self.effects,self.raw)

    def test_ab_variants_are_test_only_valid_catalogues(self):
        f=load(HERE/"acceptance.json")
        self.assertEqual((len(f["lineups"]),len(f["variants"]),len(f["diagnostics"])),(2,5,2))
        for lineup in f["lineups"]+f["diagnostics"]:
            self.assertEqual(sorted(lineup["attackers"]+lineup["defenders"]),sorted(STARTERS))
        for v in f["variants"]:
            disabled=set(v["disableEffects"])
            self.assertLessEqual(disabled,{"orra-canopy","iven-string","iven-string-shield"})
            alternate=copy.deepcopy(self.effects)
            alternate["effects"]=[e for e in alternate["effects"] if e["id"] not in disabled]
            alternate["bindings"]=[b for b in alternate["bindings"] if b["effect"] not in disabled]
            validate_effects(alternate)
            definitions={e["id"]:e for e in alternate["effects"]}
            factor=Fraction(1)
            for group_effect in ("orra-canopy","iven-string"):
                if group_effect in definitions:
                    factor*=Fraction(definitions[group_effect]["factorBps"],10000)
            shield=definitions.get("iven-string-shield",{}).get("points",0)
            self.assertEqual(max(0,int(100*factor)-shield),v["normalized100"])
            actual_source=Fraction(STARTERS["kirsa"]["baseStats"]["attack"]*100,
                                   100+STARTERS["iven"]["baseStats"]["defense"])
            unshielded=int(actual_source*factor)
            absorbed=min(unshielded,shield)
            self.assertEqual((unshielded,absorbed,unshielded-absorbed),
                             (v["unshielded"],v["absorbed"],v["hpIntent"]))
