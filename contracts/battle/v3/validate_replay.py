"""Validate the v3 presentation recording, not the combat algorithm.

The v1/v2 readers and raw historical receipts remain independent. This reader
never re-executes skills, calculates damage multipliers, or authorizes rewards.
"""
from pathlib import Path
import json
import hashlib
from functools import lru_cache
from collections import defaultdict
from jsonschema import Draft202012Validator

SCHEMA = json.loads((Path(__file__).parent / "battle-result.schema.json").read_text())
VALIDATOR = Draft202012Validator(SCHEMA)
ROW_VALIDATOR = Draft202012Validator({"$schema": SCHEMA["$schema"], "$defs": SCHEMA["$defs"], "$ref": "#/$defs/event"})


def check(test, why):
    if not test:
        raise ValueError(why)


@lru_cache(maxsize=1)
def _product_catalog():
    # Match the declared version to the approved immutable source files.
    # This is content identity and wire metadata, not a second battle engine.
    root = Path(__file__).resolve().parents[3] / "content"
    paths = {
        "rosterSha256": "catalog/v1/roster.json",
        "shoalSha256": "acquisition/v1/pool.json",
        "wave2Sha256": "catalog/wave2/v1/extension.json",
        "effectsSha256": "catalog/enhanced/v1/effects.json",
        "scheduleSha256": "catalog/enhanced/v1/kits.json",
    }
    docs = {}
    for key, path in paths.items():
        raw = (root / path).read_bytes()
        check(hashlib.sha256(raw).hexdigest() == SCHEMA["$defs"]["catalogSnapshot"]["properties"][key]["const"], "local catalogue differs from replay version")
        docs[key] = json.loads(raw)
    kits = docs["scheduleSha256"]
    effects = docs["effectsSha256"]
    return (
        {h["heroId"]: h for h in docs["rosterSha256"]["heroes"]},
        {k["heroId"]: k["secondary"]["skillId"] for k in kits["kits"]},
        {b["id"]: b for b in effects["bindings"]},
        {e["id"]: e for e in effects["effects"]},
    )


def validate_rows(rows, fighters=None, terminal=False, end_tick=1800, *, _schema_checked=False, _catalog=None):
    """Return final resources after applying *settled* events.
    With no fighters this is an isolated ledger/projection trace check, not a
    complete playable result. Production validate() always supplies all ten."""
    known = None if fighters is None else {f["fighterId"]: dict(f) for f in fighters}
    if known is not None:
        check(len(known) == len(fighters) == 10, "duplicate participant")
    statuses = {}
    applications = {}
    origins = {}
    damage_proofs = {}
    current_hp = {}
    reactions = {}
    casts = {}
    release_roots = {}
    seen_casts = set()
    seen_cast_ordinals = set()
    logical_emissions = set()
    seen_reactions = set()
    reaction_keys = set()
    seen_dispels = set()
    seen_dispel_keys = set()
    pending_dispels = {}
    applied_dispels = set()
    expected_dispels = set()
    executed_reactions = {}
    damage_ticks = {}
    origin_kinds = {}
    periodic_ticks = set()
    frozen_proofs = {}
    status_starts = set()
    energy_rows = set()
    intrinsic_keys = set()
    bindings, definitions = ({}, {}) if _catalog is None else _catalog[2:]
    hp_batch = defaultdict(list)
    heal_batch = defaultdict(list)
    moves = set()
    used_shields = set()
    last_tick = -1

    def fighter(fid):
        check(bool(fid) and (known is None or fid in known), "unknown fighter")
        return known[fid] if known is not None else None

    def emission_key(o):
        return tuple(o[k] for k in ("rootId", "sourceId", "targetId", "tokenKind", "bindingId", "effectId", "periodOrdinal"))

    def expect_dispel(root, actor, targets, binding):
        for target in targets:
            expected_dispels.add((root, actor, target, "binding", binding["id"], binding["effect"], 0))

    def consume_dispel(o):
        identity = emission_key(o)
        if _catalog is not None:
            check(identity in expected_dispels, "unexpected dispel receipt")
        expected_dispels.discard(identity)

    def definition_for(o, source):
        # The immutable catalogue and the versioned legacy adapter define
        # operation identity and authored numeric metadata, not computed HP.
        if o["tokenKind"] == "binding":
            binding = bindings.get(o["bindingId"])
            check(binding and binding["owner"] == source["heroId"] and binding["effect"] == o["effectId"], "unknown authored binding")
            return definitions[binding["effect"]]
        if o["skillId"] == o["effectId"] == "basic":
            return {"op": "damage", "channel": "physical", "coefficientBps": 10000}
        sig = _catalog[0][source["heroId"]]["signature"]
        check(o["skillId"] == sig["id"] and not any(b["owner"] == source["heroId"] and b["when"] == "signature" for b in bindings.values()), "invalid direct signature")
        effect = "legacy-" + sig["id"]
        if o["effectId"] == effect + "-control" and sig["id"] == "plumb-mark" and sig["effect"] == "drain":
            return {"op": "control", "priority": 50, "ticks": 20, "dispellable": True, "sourceDeath": "persist"}
        check(o["effectId"] == effect, "invalid direct effect")
        op = sig["effect"]
        if op in ("physical", "arcane"):
            return {"op": "damage", "channel": op, "coefficientBps": sig["attackBps"]}
        if op == "heal":
            return {"op": "heal", "coefficientBps": sig["attackBps"]}
        if op == "guard":
            return {"op": "shield", "priority": 50, "ticks": 100, "dispellable": True, "sourceDeath": "persist",
                    "points": max(1, source["attack"] * sig["attackBps"] // 10000)}
        check(op in ("drain", "energize"), "unsupported direct effect")
        return {"op": "energy", "points": sig["energyPoints"] * (-1 if op == "drain" else 1)}

    def metadata(o, category, source, data):
        if _catalog is None:
            return
        definition = definition_for(o, source)
        expected_op = {
            "status": ("modify", "shield", "control", "dot"),
            "damage": ("dot",) if o["periodOrdinal"] else ("damage",),
            "heal": ("heal",),
            "energy": ("energy",),
            "dispel": ("dispel",),
        }[category]
        check(definition["op"] in expected_op, "effect operation differs from pinned definition")
        if category == "status":
            fields = {
                "op": definition["op"], "priority": definition["priority"],
                "sourceDeath": definition["sourceDeath"], "dispellable": definition["dispellable"],
                "groupId": definition.get("group", ""), "factorBps": definition.get("factorBps", 0),
                "points": definition.get("points", 0), "period": definition.get("period", 0),
                "channel": definition.get("channel", ""), "coefficientBps": definition.get("coefficientBps", 0),
            }
            check(all(data[k] == v for k,v in fields.items()) and data["endTick"] - data["startTick"] == definition["ticks"], "status differs from pinned definition")
        elif category in ("damage", "heal"):
            check(data["coefficientBps"] == definition["coefficientBps"] and data["attack"] == source["attack"] and
                  (category == "heal" or data["channel"] == definition["channel"]), "impact differs from pinned coefficient/channel")
        elif category == "energy":
            check(data["points"] == definition["points"], "energy differs from pinned effect")
        else:
            check(data["removes"] == definition["removes"], "dispel differs from pinned effect")

    def remember(o, category, cause_tick, data):
        source = fighter(o["sourceId"])
        fighter(o["targetId"])
        check(not o["periodOrdinal"] or category == "damage" and bool(o["parentOriginId"]) and o["tokenKind"] == "binding", "only verified DoT damage may be periodic")
        check((o["tokenKind"] == "binding") == bool(o["bindingId"]), "invalid typed token")
        metadata(o, category, source, data)
        # One immutable origin/category across a status/dispel lifecycle only.
        key = o["originId"]
        if key in origins:
            check(origins[key] == o and origin_kinds[key] == category and category in ("status", "dispel"), "origin identity changed or emission duplicated")
            return
        identity = emission_key(o)
        check(identity not in logical_emissions, "duplicate logical emission")
        logical_emissions.add(identity)
        origins[key] = o
        origin_kinds[key] = category
        parent = o["parentOriginId"]
        if parent:
            check(parent != key and parent in origins and origins[parent]["rootId"] == o["rootId"], "unknown causal parent or mismatched root")
            if not o["periodOrdinal"]:
                reaction = executed_reactions.get((parent, o["sourceId"], o["bindingId"]))
                check(reaction and reaction["depth"] == o["depth"] and o["skillId"] == o["bindingId"] and
                      reaction["due"] == cause_tick and o["targetId"] in reaction["targets"], "emission lacks executed reaction")
        else:
            check(o["depth"] == 0 and o["periodOrdinal"] == 0, "missing causal parent")
            if o["skillId"] == "battle-start":
                check(category == "status" and cause_tick == 0 and o["tokenKind"] == "binding", "invalid battle-start origin")
                if _catalog is not None:
                    check(bindings[o["bindingId"]]["when"] == "battle-start", "invalid battle-start binding")
            elif known is not None:
                release = release_roots.get(o["rootId"])
                check(release and release["actorId"] == o["sourceId"] and release["skillId"] == o["skillId"] and
                      o["targetId"] in release["targets"] and release["releaseTick"] == cause_tick, "emission lacks matching release")
                if _catalog is not None and o["bindingId"]:
                    check(bindings[o["bindingId"]]["when"] == ("secondary" if source["secondaryId"] == o["skillId"] else "signature"), "incorrect cast binding")
        if o["effectId"] == "basic":
            check(o["skillId"] == "basic" and o["tokenKind"] == "direct", "bad basic origin")

    def finish_tick():
        check(not hp_batch and not heal_batch, "missing HP settlement")
        check(not used_shields, "missing shield depletion")
        check(not expected_dispels, "missing dispel receipt for released binding")
        check(all(d["appliesAt"] > last_tick for d in pending_dispels.values()), "missing due dispel application")
        if known is not None:
            cells = [(f["position"]["x"], f["position"]["y"]) for f in known.values() if f["hp"] > 0]
            check(len(set(cells)) == len(cells), "overlapping living cells")
        moves.clear()
        current_hp.clear()
        executed_reactions.clear()
        applied_dispels.clear()
        energy_rows.clear()
        intrinsic_keys.clear()

    for seq, row in enumerate(rows):
        if not _schema_checked:
            ROW_VALIDATOR.validate(row)
        tick, kind, d = row["tick"], row["kind"], row["data"]
        check(seq == row["seq"] and last_tick <= tick <= end_tick, "invalid event ordering")
        if tick != last_tick:
            finish_tick()
            last_tick = tick
        if kind == "move":
            a = fighter(d["actorId"])
            check(d["actorId"] not in moves and d["from"] != d["to"] and
                  max(abs(d["from"][axis] - d["to"][axis]) for axis in ("x", "y")) == 1, "invalid step")
            if a is not None:
                check(a["hp"] > 0 and a["position"] == d["from"], "invalid move origin")
                a["position"] = d["to"]
            moves.add(d["actorId"])
        elif kind == "cast":
            actor = fighter(d["actorId"])
            for target in d["targets"] + d["lostTargets"]:
                fighter(target)
            check(len(set(d["targets"] + d["lostTargets"])) == len(d["targets"] + d["lostTargets"]), "duplicate cast target")
            key, transition = d["castId"], d["transition"]
            if transition == "declared":
                check(key not in seen_casts and d["targets"] and not d["lostTargets"] and not d["rootId"] and
                      d["releaseTick"] == tick + d["windupTicks"], "invalid cast declaration")
                if actor is not None:
                    check(actor["hp"] > 0 and d["skillId"] in ("basic", actor["signatureId"], actor["secondaryId"]) and d["skillId"], "invalid known actor cast")
                ordinal_key = (d["actorId"], d["skillId"], d["ordinal"])
                check(ordinal_key not in seen_cast_ordinals, "reused actor skill ordinal")
                seen_cast_ordinals.add(ordinal_key)
                seen_casts.add(key)
                casts[key] = d
            else:
                start = casts.pop(key, None)
                check(start and d["actorId"] == start["actorId"] and d["skillId"] == start["skillId"] and
                      d["ordinal"] == start["ordinal"] and d["releaseTick"] == start["releaseTick"] and
                      set(d["targets"] + d["lostTargets"]) == set(start["targets"]), "unmatched or retargeted cast")
                if transition == "released":
                    check(tick == d["releaseTick"] and bool(d["rootId"]) and bool(d["targets"]) and d["rootId"] not in release_roots, "bad release")
                    release_roots[d["rootId"]] = d
                    # The reviewed product gives a dispel-only skill one
                    # authored binding, so every released target carries a
                    # receipt even when no eligible shield was present.
                    if _catalog is not None and actor is not None:
                        trigger = "secondary" if d["skillId"] == actor["secondaryId"] else "signature"
                        authored = [b for b in bindings.values() if b["owner"] == actor["heroId"] and b["when"] == trigger]
                        if d["skillId"] != "basic" and len(authored) == 1 and definitions[authored[0]["effect"]]["op"] == "dispel":
                            expect_dispel(d["rootId"], d["actorId"], d["targets"], authored[0])
                else:
                    check(not d["rootId"], "cancelled cast has release root")
        elif kind == "status":
            o, transition = d["origin"], d["transition"]
            key = o["originId"]
            cause_tick = d["startTick"] if o["parentOriginId"] or o["skillId"] == "battle-start" else d["startTick"] - 1
            remember(o, "status", cause_tick, d)
            original = applications.setdefault(key, d)
            check(all(original[k] == d[k] for k in d if k not in ("transition", "reason", "selected")), "status definition changed")
            if key not in statuses and transition == "rejected":
                check(d["startTick"] == tick or (d["reason"] == "battle-end" and tick == end_tick and d["startTick"] == tick + 1), "invalid rejected status boundary")
            check(d["startTick"] < d["endTick"], "empty status window")
            if transition in ("applied", "waiting"):
                check(key not in status_starts, "duplicate status application")
                status_starts.add(key)
                check(key not in statuses and d["startTick"] == tick < d["endTick"], "invalid status application")
                check(d["selected"] == (transition == "applied"), "wrong status eligibility")
                statuses[key] = d
            elif transition in ("promoted", "suppressed"):
                prior = statuses.get(key)
                check(prior and prior["startTick"] == d["startTick"] and prior["endTick"] == d["endTick"] and
                      prior["selected"] != d["selected"] and d["selected"] == (transition == "promoted"), "invalid status arbitration")
                statuses[key] = d
            elif transition == "ended":
                prior = statuses.pop(key, None)
                check(prior and prior["startTick"] == d["startTick"] and prior["endTick"] == d["endTick"], "unmatched status end")
                if d["reason"] == "depleted":
                    check(key in used_shields, "depletion without hit")
                    used_shields.remove(key)
                if d["reason"] == "dispelled":
                    check(prior["dispellable"] and prior["startTick"] < tick < prior["endTick"] and (o["targetId"], prior["op"]) in applied_dispels, "status removal lacks applied dispel")
                if d["reason"] == "expired":
                    check(tick == d["endTick"], "wrong expiry")
            else:
                check(transition == "rejected" and key not in statuses and key not in status_starts, "rejected status was active or duplicated")
                status_starts.add(key)
        elif kind == "damage-resolved":
            o = d["origin"]
            check(o["originId"] not in origins, "duplicate damage origin")
            remember(o, "damage", tick, d)
            check(d["unshielded"] == d["absorbed"] + d["hpIntent"] and d["actualLoss"] <= d["hpIntent"], "inconsistent damage proof")
            for proof in d["outgoing"] + d["incoming"]:
                fighter(proof["sourceId"]); fighter(proof["targetId"])
                app = applications.get(proof["originId"])
                check(app is not None and app["op"] == "modify" and proof["factorBps"] == app["factorBps"] and
                      proof["groupId"] == app["groupId"] and proof["startTick"] == app["startTick"] and proof["endTick"] == app["endTick"] and
                      all(proof[k] == app["origin"][k] for k in ("sourceId","targetId","skillId","effectId")), "unknown or inconsistent modifier proof")
            for proof in d["incoming"]:
                active = statuses.get(proof["originId"])
                check(active and active["selected"] and proof["targetId"] == o["targetId"], "inactive incoming modifier")
            for proof in d["outgoing"]:
                active = statuses.get(proof["originId"])
                check(proof["targetId"] == o["sourceId"] and (d["frozenOriginId"] or active and active["selected"]), "inactive outgoing modifier")
            if d["shield"]:
                shield = d["shield"]
                guard = statuses.get(shield["originId"])
                check(guard is not None and guard["op"] == "shield" and guard["selected"] and d["absorbed"] > 0 and
                      guard["points"] == shield["points"] and d["absorbed"] <= shield["points"] and shield["targetId"] == o["targetId"] and
                      all(shield[k] == guard["origin"][k] for k in ("sourceId","targetId","skillId","effectId")) and shield["originId"] not in used_shields, "unknown/invalid shield consumption")
                used_shields.add(shield["originId"])
            else:
                check(d["absorbed"] == 0, "absorption without shield evidence")
            if o["periodOrdinal"]:
                app = statuses.get(d["frozenOriginId"])
                check(d["frozenOriginId"] == o["parentOriginId"] and app and app["op"] == "dot" and app["selected"] and
                      all(o[k] == app["origin"][k] for k in ("rootId", "sourceId", "targetId", "skillId", "effectId", "tokenKind", "bindingId", "depth")) and
                      app["period"] > 0 and app["startTick"] < tick < app["endTick"] and
                      tick == app["startTick"] + app["period"] * o["periodOrdinal"] and
                      d["channel"] == app["channel"] and d["coefficientBps"] == app["coefficientBps"] and
                      (o["parentOriginId"], o["periodOrdinal"]) not in periodic_ticks, "invalid frozen DoT application or period")
                periodic_ticks.add((o["parentOriginId"], o["periodOrdinal"]))
                frozen = (d["attack"], d["channel"], d["coefficientBps"], d["outgoing"])
                check(frozen_proofs.setdefault(o["parentOriginId"], frozen) == frozen, "periodic frozen offense changed")
            else:
                check(not d["frozenOriginId"], "nonperiodic frozen proof")
            damage_proofs[o["originId"]] = d
            damage_ticks[o["originId"]] = tick
            hp_batch[o["targetId"]].append(d)
        elif kind == "heal-resolved":
            remember(d["origin"], "heal", tick, d)
            heal_batch[d["origin"]["targetId"]].append(d)
        elif kind == "hp-settled":
            a = fighter(d["targetId"])
            check(d["targetId"] not in current_hp, "duplicate HP settlement")
            current_hp[d["targetId"]] = d
            hits, heals = hp_batch.pop(d["targetId"], []), heal_batch.pop(d["targetId"], [])
            check(hits or heals, "HP settlement without contributions")
            check(sum(h["hpIntent"] for h in hits) == d["damage"] and sum(h["amount"] for h in heals) == d["heal"] and
                  sum(h["actualLoss"] for h in hits) == max(0, d["before"] - d["after"]), "HP batch evidence mismatch")
            losses = {h["origin"]["originId"] for h in hits if h["actualLoss"] > 0}
            check((d["primaryLossOriginId"] in losses) if losses else not d["primaryLossOriginId"], "primary loss lacks evidence")
            check(d["knockout"] == (d["before"] > 0 and d["after"] == 0), "invalid defeat")
            if a is not None:
                check(a["hp"] == d["before"] and d["after"] == max(0, min(a["maxHp"], d["before"] - d["damage"] + d["heal"])), "invalid HP settlement clamp")
                a["hp"] = d["after"]
        elif kind == "energy-settled":
            a = fighter(d["actorId"])
            row_key = (d["actorId"], d["stage"])
            check(row_key not in energy_rows, "duplicate energy settlement stage")
            energy_rows.add(row_key)
            check(not d["effects"] or d["stage"] == "settlement", "authored energy outside settlement")
            for c in d["effects"]:
                remember(c["origin"], "energy", tick, c)
                check(c["origin"]["targetId"] == d["actorId"], "misattributed energy effect")
            # Only validate authoritative resource settlement and signs;
            # replay never makes skill eligibility/movement/combat decisions.
            for c in d["intrinsic"]:
                kind = c["kind"]
                intrinsic_key = (d["actorId"], kind, c["originId"] if kind == "basic-hit" else "")
                check(intrinsic_key not in intrinsic_keys, "duplicate intrinsic energy contribution")
                intrinsic_keys.add(intrinsic_key)
                if kind == "regen":
                    check(d["stage"] == "boundary" and tick > 0 and tick % 20 == 0 and c["points"] == 7 and not c["originId"], "invalid boundary regen")
                elif kind == "signature-cost":
                    check(d["stage"] == "declaration" and d["before"] == 100 and c["points"] == -100 and not c["originId"] and
                          any(x["actorId"] == d["actorId"] and x["skillId"] == c["skillId"] and x["ordinal"] == c["ordinal"] and
                              x["releaseTick"] == c["releaseTick"] and x["releaseTick"] == tick + x["windupTicks"] for x in casts.values()), "unmatched signature cost")
                elif kind == "basic-hit":
                    proof = damage_proofs.get(c["originId"])
                    check(d["stage"] == "settlement" and c["points"] == 10 and proof and proof["origin"]["sourceId"] == d["actorId"] and
                          proof["origin"]["skillId"] == proof["origin"]["effectId"] == "basic" and damage_ticks[c["originId"]] == tick, "invalid basic gain")
                elif kind == "net-hp-loss":
                    hp = current_hp.get(d["actorId"])
                    check(d["stage"] == "settlement" and c["points"] == 4 and hp and hp["primaryLossOriginId"] == c["originId"] and
                          0 < hp["after"] < hp["before"], "invalid net loss gain")
            total = sum(c["points"] for c in d["effects"] + d["intrinsic"])
            check(d["effects"] or d["intrinsic"], "energy event without evidence")
            check(max(0, min(100, d["before"] + total)) == d["after"], "inconsistent energy clamp")
            if a is not None:
                check(a["energy"] == d["before"], "energy jumped")
                a["energy"] = d["after"]
        elif kind == "reaction":
            owner = fighter(d["ownerId"])
            if d["lockedEnemyId"]:
                fighter(d["lockedEnemyId"])
            for target in d["targets"]:
                fighter(target)
            parent = damage_proofs.get(d["parentOriginId"])
            check(parent and d["actualLoss"] == parent["actualLoss"] and d["rootId"] == parent["origin"]["rootId"] and
                  d["depth"] == parent["origin"]["depth"] + 1, "unknown reaction parent or attribution")
            key = d["reactionId"]
            if d["transition"] == "admitted":
                check(key not in seen_reactions and d["due"] == tick + 1 and damage_ticks[d["parentOriginId"]] == tick and not d["targets"], "invalid reaction admission")
                p = parent["origin"]
                check(d["ownerId"] in (p["sourceId"], p["targetId"]) and d["lockedEnemyId"] == (p["targetId"] if d["ownerId"] == p["sourceId"] else p["sourceId"]), "invalid reaction participants")
                if owner is not None:
                    check(owner["hp"] > 0, "reaction admitted by defeated owner")
                if _catalog is not None:
                    binding = bindings.get(d["bindingId"])
                    check(binding and binding["owner"] == owner["heroId"] and binding.get("listenTo") == p["effectId"], "unauthored reaction admission")
                    trigger, is_target = binding["when"], d["ownerId"] == p["targetId"]
                    delta = current_hp.get(p["targetId"])
                    primary = bool(delta and delta["primaryLossOriginId"] == d["parentOriginId"] and parent["actualLoss"] > 0)
                    qualified = (
                        trigger == "damage-resolved" and is_target and parent["unshielded"] > 0 or
                        trigger == "hp-loss" and is_target and parent["actualLoss"] > 0 or
                        trigger == "hp-cross-down" and is_target and primary and
                            delta["before"] * 10000 > binding["thresholdBps"] * owner["maxHp"] >= delta["after"] * 10000 or
                        trigger == "knockout" and not is_target and primary and delta["knockout"]
                    )
                    check(qualified, "reaction trigger does not match settled parent")
                identity = (d["rootId"], d["ownerId"], d["bindingId"])
                check(identity not in reaction_keys, "duplicate root/owner/binding reaction")
                reaction_keys.add(identity)
                seen_reactions.add(key)
                reactions[key] = d
            else:
                admission = reactions.pop(key, None)
                check(admission and all(admission[k] == d[k] for k in ("rootId", "parentOriginId", "ownerId", "bindingId", "lockedEnemyId", "depth", "due", "actualLoss")), "unmatched reaction")
                if d["transition"] == "executed":
                    check(tick == d["due"] and d["targets"] and not d["reason"] and len(set(d["targets"])) == len(d["targets"]), "invalid reaction execution")
                    if owner is not None:
                        check(owner["hp"] > 0, "defeated reaction owner executed")
                    executed_reactions[(d["parentOriginId"], d["ownerId"], d["bindingId"])] = d
                    if _catalog is not None:
                        binding = bindings[d["bindingId"]]
                        if definitions[binding["effect"]]["op"] == "dispel":
                            expect_dispel(d["rootId"], d["ownerId"], d["targets"], binding)
                else:
                    check(not d["targets"] and ((d["reason"] == "battle-end" and tick == end_tick and tick + 1 == d["due"]) or
                          (d["reason"] in ("owner-ko", "no-target") and tick == d["due"])), "invalid reaction cancellation")
                    if owner is not None and d["reason"] != "battle-end":
                        check((owner["hp"] == 0) == (d["reason"] == "owner-ko"), "reaction cancellation contradicts owner HP")
        elif kind == "dispel":
            o, transition = d["origin"], d["transition"]
            key = o["originId"]
            prior = pending_dispels.get(key)
            cause_tick = tick - 1 if transition == "applied" and prior else tick
            remember(o, "dispel", cause_tick, d)
            if transition == "scheduled":
                check(key not in seen_dispels and not o["parentOriginId"] and d["appliesAt"] == tick + 1, "invalid pending dispel")
                identity = emission_key(o)
                check(identity not in seen_dispel_keys, "duplicate dispel emission")
                seen_dispel_keys.add(identity)
                seen_dispels.add(key)
                pending_dispels[key] = d
                consume_dispel(o)
            elif transition == "applied":
                check(d["appliesAt"] == tick, "invalid applied dispel")
                if prior:
                    check(prior["appliesAt"] == tick and prior["removes"] == d["removes"], "mismatched dispel application")
                    del pending_dispels[key]
                else:
                    # Reactive dispels apply at the due boundary without a
                    # scheduled cast receipt, but must have executed lineage.
                    check(key not in seen_dispels and bool(o["parentOriginId"]) and not o["periodOrdinal"], "unmatched applied dispel")
                    identity = emission_key(o)
                    check(identity not in seen_dispel_keys, "duplicate reactive dispel emission")
                    seen_dispel_keys.add(identity)
                    seen_dispels.add(key)
                    consume_dispel(o)
                applied_dispels.add((o["targetId"], d["removes"]))
            else:
                # The resolver reports unscheduled final-tick declarations
                # directly as cancelled, not as hypothetical live pending.
                check(key not in seen_dispels and tick == end_tick and d["appliesAt"] == tick + 1 and not o["parentOriginId"], "invalid cancelled dispel")
                identity = emission_key(o)
                check(identity not in seen_dispel_keys, "duplicate cancelled dispel emission")
                seen_dispel_keys.add(identity)
                seen_dispels.add(key)
                consume_dispel(o)
    finish_tick()
    if terminal:
        check(not statuses and not reactions and not casts and not pending_dispels, "unterminated replay state")
    return known


def validate(result):
    VALIDATOR.validate(result)
    fighters = result["initialFighters"]
    slots = {(f["side"], f["slot"]) for f in fighters}
    heroes = {(f["side"], f["heroId"]) for f in fighters}
    cells = {(f["position"]["x"], f["position"]["y"]) for f in fighters}
    check(len(slots) == len(heroes) == len(cells) == 10, "invalid formation")
    check(all(f["hp"] == f["maxHp"] and f["energy"] == 0 for f in fighters), "not base-start state")
    check(result["snapshotId"] == "s-" + result["battleId"], "snapshot identity mismatch")
    catalog = _product_catalog()
    roster, secondaries = catalog[:2]
    for f in fighters:
        hero = roster.get(f["heroId"])
        check(hero is not None, "unknown base hero")
        stats = hero["baseStats"]
        side = f["side"]
        x = 2 if f["slot"] <= 2 else 0
        if side == "defender":
            x = 12 - x
        check(f["fighterId"] == ("a." if side == "attacker" else "d.") + f["heroId"] and
              f["position"] == {"x": x, "y": (0, 2, 4, 1, 3, 5)[f["slot"]]} and
              f["school"] == hero["school"] and f["role"] == hero["role"] and f["signatureId"] == hero["signature"]["id"] and
              f["secondaryId"] == secondaries.get(f["heroId"], "") and
              f["maxHp"] == stats["hp"] and all(f[k] == stats[k] for k in ("attack", "defense", "resistance", "intervalTicks", "rangeBands")),
              "initial fighter disagrees with pinned base roster")
    final = validate_rows(result["events"], fighters, terminal=True, end_tick=result["endTick"], _schema_checked=True, _catalog=catalog)
    alive = {f["side"] for f in final.values() if f["hp"] > 0}
    expected = next(iter(alive)) if len(alive) == 1 else "draw"
    check(expected == result["outcome"], "outcome disagrees with settled HP")
    check((result["reason"] == "time_limit" and result["endTick"] == 1800 and len(alive) == 2) or
          (result["reason"] == "elimination" and len(alive) < 2), "invalid end condition")
    return final
