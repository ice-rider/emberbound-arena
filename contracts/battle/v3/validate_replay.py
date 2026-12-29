"""Validate the v3 presentation recording, not the combat algorithm.

The v1/v2 readers and raw historical receipts remain independent. This reader
never re-executes skills, calculates damage multipliers, or authorizes rewards.
"""
from pathlib import Path
import json
from collections import defaultdict
from jsonschema import Draft202012Validator

SCHEMA = json.loads((Path(__file__).parent / "battle-result.schema.json").read_text())
VALIDATOR = Draft202012Validator(SCHEMA)
ROW_VALIDATOR = Draft202012Validator({"$schema": SCHEMA["$schema"], "$defs": SCHEMA["$defs"], "$ref": "#/$defs/event"})


def check(test, why):
    if not test:
        raise ValueError(why)


def validate_rows(rows, fighters=None, terminal=False, end_tick=1800, *, _schema_checked=False):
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
    release_roots = set()
    hp_batch = defaultdict(list)
    heal_batch = defaultdict(list)
    moves = set()
    used_shields = set()
    last_tick = -1

    def fighter(fid):
        check(bool(fid) and (known is None or fid in known), "unknown fighter")
        return known[fid] if known is not None else None

    def remember(o):
        fighter(o["sourceId"])
        fighter(o["targetId"])
        # An application has one immutable origin across all its status rows.
        previous = origins.setdefault(o["originId"], o)
        check(previous == o, "origin identity changed")
        parent = o["parentOriginId"]
        if parent:
            check(parent != o["originId"] and parent in origins and origins[parent]["rootId"] == o["rootId"], "unknown causal parent or mismatched root")
        else:
            check(o["depth"] == 0 and o["periodOrdinal"] == 0, "missing causal parent")
            if known is not None and o["skillId"] != "battle-start":
                check(o["rootId"] in release_roots, "unknown release root")
        check((o["tokenKind"] == "binding") == bool(o["bindingId"]), "invalid typed token")
        if o["effectId"] == "basic":
            check(o["skillId"] == "basic" and o["tokenKind"] == "direct", "bad basic origin")

    def finish_tick():
        check(not hp_batch and not heal_batch, "missing HP settlement")
        check(not used_shields, "missing shield depletion")
        if known is not None:
            cells = [(f["position"]["x"], f["position"]["y"]) for f in known.values() if f["hp"] > 0]
            check(len(set(cells)) == len(cells), "overlapping living cells")
        moves.clear()
        current_hp.clear()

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
                check(key not in casts and d["targets"] and not d["lostTargets"] and not d["rootId"] and
                      d["releaseTick"] == tick + d["windupTicks"], "invalid cast declaration")
                if actor is not None:
                    check(actor["hp"] > 0, "cast started by dead actor")
                casts[key] = d
            else:
                start = casts.pop(key, None)
                check(start and d["actorId"] == start["actorId"] and d["skillId"] == start["skillId"] and
                      d["ordinal"] == start["ordinal"] and d["releaseTick"] == start["releaseTick"] and
                      set(d["targets"] + d["lostTargets"]) == set(start["targets"]), "unmatched or retargeted cast")
                if transition == "released":
                    check(tick == d["releaseTick"] and bool(d["rootId"]) and bool(d["targets"]) and d["rootId"] not in release_roots, "bad release")
                    release_roots.add(d["rootId"])
                else:
                    check(not d["rootId"], "cancelled cast has release root")
        elif kind == "status":
            o, transition = d["origin"], d["transition"]
            remember(o)
            key = o["originId"]
            applications.setdefault(key,d)
            check(d["startTick"] < d["endTick"], "empty status window")
            if transition in ("applied", "waiting"):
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
                if d["reason"] == "expired":
                    check(tick == d["endTick"], "wrong expiry")
            else:
                check(transition == "rejected" and key not in statuses, "rejected status was active")
        elif kind == "damage-resolved":
            o = d["origin"]
            check(o["originId"] not in origins, "duplicate damage origin")
            remember(o)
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
                check(d["frozenOriginId"] == o["parentOriginId"] and d["frozenOriginId"] in origins, "missing frozen application")
            else:
                check(not d["frozenOriginId"], "nonperiodic frozen proof")
            damage_proofs[o["originId"]] = d
            hp_batch[o["targetId"]].append(d)
        elif kind == "heal-resolved":
            remember(d["origin"])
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
                check(a["hp"] == d["before"] and 0 <= d["after"] <= a["maxHp"], "invalid HP state")
                a["hp"] = d["after"]
        elif kind == "energy-settled":
            a = fighter(d["actorId"])
            for c in d["effects"]:
                remember(c["origin"])
                check(c["origin"]["targetId"] == d["actorId"], "misattributed energy effect")
            # Only validate authoritative resource settlement and signs;
            # replay never makes skill eligibility/movement/combat decisions.
            for c in d["intrinsic"]:
                kind = c["kind"]
                if kind == "regen":
                    check(d["stage"] == "boundary" and tick > 0 and tick % 20 == 0 and c["points"] == 7 and not c["originId"], "invalid boundary regen")
                elif kind == "signature-cost":
                    check(d["stage"] == "declaration" and d["before"] == 100 and c["points"] == -100 and not c["originId"] and
                          any(x["actorId"] == d["actorId"] and x["skillId"] == c["skillId"] and x["ordinal"] == c["ordinal"] and
                              x["releaseTick"] == c["releaseTick"] and x["releaseTick"] == tick + x["windupTicks"] for x in casts.values()), "unmatched signature cost")
                elif kind == "basic-hit":
                    proof = damage_proofs.get(c["originId"])
                    check(d["stage"] == "settlement" and c["points"] == 10 and proof and proof["origin"]["sourceId"] == d["actorId"] and
                          proof["origin"]["skillId"] == proof["origin"]["effectId"] == "basic", "invalid basic gain")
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
            fighter(d["ownerId"])
            if d["lockedEnemyId"]:
                fighter(d["lockedEnemyId"])
            for target in d["targets"]:
                fighter(target)
            check(d["parentOriginId"] in damage_proofs and d["actualLoss"] == damage_proofs[d["parentOriginId"]]["actualLoss"], "unknown reaction parent or attribution")
            key = d["reactionId"]
            if d["transition"] == "admitted":
                check(key not in reactions and d["due"] == tick + 1 and not d["targets"], "invalid reaction admission")
                reactions[key] = d
            else:
                admission = reactions.pop(key, None)
                check(admission and admission["parentOriginId"] == d["parentOriginId"] and
                      admission["ownerId"] == d["ownerId"] and admission["bindingId"] == d["bindingId"], "unmatched reaction")
                check(tick == d["due"] or d["reason"] == "battle-end", "wrong reaction execution tick")
        elif kind == "dispel":
            remember(d["origin"])
            if d["transition"] == "scheduled":
                check(d["appliesAt"] == tick + 1, "invalid pending dispel")
            elif d["transition"] == "applied":
                check(d["appliesAt"] == tick, "invalid applied dispel")
    finish_tick()
    if terminal:
        check(not statuses and not reactions and not casts, "unterminated replay state")
    return known


def validate(result):
    VALIDATOR.validate(result)
    fighters = result["initialFighters"]
    slots = {(f["side"], f["slot"]) for f in fighters}
    heroes = {(f["side"], f["heroId"]) for f in fighters}
    cells = {(f["position"]["x"], f["position"]["y"]) for f in fighters}
    check(len(slots) == len(heroes) == len(cells) == 10, "invalid formation")
    check(all(f["hp"] == f["maxHp"] and f["energy"] == 0 for f in fighters), "not base-start state")
    final = validate_rows(result["events"], fighters, terminal=True, end_tick=result["endTick"], _schema_checked=True)
    alive = {f["side"] for f in final.values() if f["hp"] > 0}
    expected = next(iter(alive)) if len(alive) == 1 else "draw"
    check(expected == result["outcome"], "outcome disagrees with settled HP")
    check((result["reason"] == "time_limit" and result["endTick"] == 1800 and len(alive) == 2) or
          (result["reason"] == "elimination" and len(alive) < 2), "invalid end condition")
    return final
