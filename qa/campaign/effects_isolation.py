"""Actual native API + PostgreSQL v3 isolation and raw v2 receipt gate."""
import copy
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
from urllib.parse import urlparse

from jsonschema import Draft202012Validator
from jsonschema.exceptions import ValidationError
import restart

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "contracts/battle/v3"))
from validate_replay import validate

PATH = "/api/v1/battles/effects/simulate"
OLD_PATH = "/api/v1/campaign/battles"
REQ = Draft202012Validator(json.loads((ROOT / "contracts/api/v1/effects-simulate-request.schema.json").read_text()))


def sql(dsn, stmt):
    return subprocess.check_output(["psql", "-XAt", "-v", "ON_ERROR_STOP=1", dsn, "-c", stmt])


def fingerprint(dsn):
    # All public user tables, including the migration ledger; ordered row
    # bytes (including bytea receipt and snapshots), not a count-only check.
    tables = sql(dsn, "SELECT tablename FROM pg_tables WHERE schemaname='public' ORDER BY tablename").decode().splitlines()
    assert len(tables) >= 20
    out = {}
    for table in tables:
        assert re.fullmatch(r"[a-z_][a-z0-9_]*", table)
        raw = sql(dsn, f'SELECT row_to_json(t)::text FROM public."{table}" t ORDER BY row_to_json(t)::text')
        out[table] = (len(raw.splitlines()), hashlib.sha256(raw).hexdigest())
    # No hidden sequence advancement, even if a compensating delete existed.
    seq = sql(dsn, "SELECT row_to_json(s)::text FROM pg_sequences s WHERE schemaname='public' ORDER BY sequencename")
    out["__sequences__"] = (len(seq.splitlines()), hashlib.sha256(seq).hexdigest())
    return out


def picks(names):
    return [{"slot": i, "heroId": name} for i, name in enumerate(names, 1)]


def guest():
    status, cookie, body = restart.request("POST", "/api/v1/session/guest")
    assert status == 201 and cookie
    return json.loads(body)["id"], cookie.split(";", 1)[0]


def check_old(dsn, profile, battle_id, first):
    # ID strings originate from our disposable API guest/receipt, never input SQL.
    assert re.fullmatch(r"[0-9a-f-]{36}", profile) and re.fullmatch(r"b-[0-9a-f]{32}", battle_id)
    archived = bytes.fromhex(sql(dsn,
        f"SELECT encode(result,'hex') FROM guest_campaign_battles WHERE profile_id='{profile}' AND battle_id='{battle_id}'").decode().strip())
    receipt = bytes.fromhex(sql(dsn,
        f"SELECT encode(result,'hex') FROM resource_commands WHERE profile_id='{profile}' AND command_key='effects-v3-baseline'").decode().strip())
    assert archived == first and json.loads(receipt) == {"owner": profile, "battleId": battle_id}
    return hashlib.sha256(receipt).hexdigest()


def arc_mutation_cases(data):
    """ARC-12 consistency regressions built from actual complete recordings."""
    events = data["events"]
    cases = []
    def resequence(es):
        for i, e in enumerate(es):
            e["seq"] = i

    # A fresh hash is not a new logical release emission. Recompute the
    # declared resource settlement so the test cannot pass on HP algebra alone.
    last_hp = {e["data"]["targetId"]: i for i,e in enumerate(events) if e["kind"] == "hp-settled"}
    terminal_heal = next((i for i in last_hp.values() if events[i]["data"]["heal"] > 0 and
                          events[i]["data"]["after"] > events[i]["data"]["before"] + 1), None)
    if terminal_heal is not None:
        hp = events[terminal_heal]
        target = hp["data"]["targetId"]
        max_hp = next(f["maxHp"] for f in data["initialFighters"] if f["fighterId"] == target)
        heal_i = next(i for i,e in enumerate(events) if e["kind"] == "heal-resolved" and e["tick"] == hp["tick"] and e["data"]["origin"]["targetId"] == target)
        def duplicate_logical_heal(doc):
            es = doc["events"]
            extra = copy.deepcopy(es[heal_i])
            extra["data"]["origin"]["originId"] = hashlib.sha256(b"duplicate-logical-heal").hexdigest()
            settled = es[terminal_heal]["data"]
            settled["heal"] += extra["data"]["amount"]
            settled["after"] = min(max_hp, max(0, settled["before"] - settled["damage"] + settled["heal"]))
            es.insert(heal_i + 1, extra)
            resequence(es)
        cases.append(("duplicate logical heal with fresh origin and balanced HP", duplicate_logical_heal))

    heal = next(i for i,e in enumerate(events) if e["kind"] == "heal-resolved")
    old_hit = next(e["data"]["origin"] for e in events[:heal] if e["kind"] == "damage-resolved")
    cases.append(("non-damage forged periodic ancestry", lambda d:d["events"][heal]["data"]["origin"].update(
        periodOrdinal=1, rootId=old_hit["rootId"], parentOriginId=old_hit["originId"])))

    dot = next(e["data"]["origin"]["originId"] for e in events if e["kind"] == "status" and e["data"]["op"] == "dot" and e["data"]["transition"] == "applied")
    assert any(e["kind"] == "damage-resolved" and e["data"]["frozenOriginId"] == dot for e in events)
    def replace_frozen_definition(doc):
        for e in doc["events"]:
            d = e["data"]
            if e["kind"] == "status" and d["origin"]["originId"] == dot or e["kind"] == "damage-resolved" and d["frozenOriginId"] == dot:
                d["coefficientBps"] = 3001
    cases.append(("self-consistent forged pinned DoT coefficient", replace_frozen_definition))

    # Capture an actual living target, wrong-owner reactive binding, and
    # fabricate only the admission plus owner-ko cancellation. No impact.
    victim_hit = next(e for e in events if e["kind"] == "damage-resolved" and e["data"]["origin"]["skillId"] == "basic" and
                      e["data"]["actualLoss"] > 0 and not e["data"]["origin"]["targetId"].endswith(".vey"))
    origin = victim_hit["data"]["origin"]
    def fake_reaction(doc):
        t = victim_hit["tick"]
        body = {"reactionId": hashlib.sha256(b"fake-other-owner-reaction").hexdigest(),
                "rootId": origin["rootId"], "parentOriginId": origin["originId"], "bindingId": "vey-loop-on-loss",
                "ownerId": origin["targetId"], "lockedEnemyId": origin["sourceId"], "depth": origin["depth"]+1,
                "due": t+1, "actualLoss": victim_hit["data"]["actualLoss"], "transition": "admitted", "targets": [], "reason": ""}
        es = doc["events"]
        position = next(i for i,e in enumerate(es) if e["tick"] > t)
        es[position:position] = [
            {"tick":t,"kind":"reaction","data":body},
            {"tick":t+1,"kind":"reaction","data":dict(body,transition="cancelled",reason="owner-ko")},
        ]
        resequence(es)
    cases.append(("unauthored cancelled reaction while owner alive", fake_reaction))
    # A genuine admission with a surviving owner cannot claim owner-ko.
    # Choose an executed reaction whose status is never used in a proof;
    # remove that status's entire lifecycle, leaving all other receipts intact.
    proof_refs = set()
    for e in events:
        d = e["data"]
        if "origin" in d:
            proof_refs.add(d["origin"]["parentOriginId"])
        if e["kind"] == "damage-resolved":
            proof_refs.update(p["originId"] for p in d["incoming"] + d["outgoing"])
            if d["shield"]:
                proof_refs.add(d["shield"]["originId"])
    for ri,e in enumerate(events):
        if e["kind"] != "reaction" or e["data"]["transition"] != "executed":
            continue
        r = e["data"]
        ids = {x["data"]["origin"]["originId"] for x in events if x["kind"] == "status" and
               x["data"]["origin"]["parentOriginId"] == r["parentOriginId"] and
               x["data"]["origin"]["bindingId"] == r["bindingId"] and x["data"]["origin"]["sourceId"] == r["ownerId"]}
        if not ids or ids & proof_refs:
            continue
        def false_ko_cancellation(doc):
            doc["events"][ri]["data"].update(transition="cancelled",reason="owner-ko",targets=[])
            doc["events"] = [x for x in doc["events"] if not (x["kind"] == "status" and x["data"]["origin"]["originId"] in ids)]
            resequence(doc["events"])
        cases.append(("genuine reaction falsely cancelled by living owner KO", false_ko_cancellation))
        break


    sched = next(i for i,e in enumerate(events) if e["kind"] == "dispel" and e["data"]["transition"] == "scheduled")
    dispel_id = events[sched]["data"]["origin"]["originId"]
    apply = next(i for i,e in enumerate(events) if e["kind"] == "dispel" and e["data"]["transition"] == "applied" and e["data"]["origin"]["originId"] == dispel_id)
    def fake_dispel(doc):
        es = doc["events"]
        for i in (apply,sched):
            extra = copy.deepcopy(es[i])
            extra["data"]["origin"].update(originId=hashlib.sha256(b"fake-direct-dispel").hexdigest(),tokenKind="direct",bindingId="")
            es.insert(i + 1, extra)
        resequence(es)
    cases.append(("extra unauthorized no-op dispel pair", fake_dispel))

    declared = [e["data"] for e in events if e["kind"] == "cast" and e["data"]["transition"] == "declared" and e["data"]["skillId"] == "basic"]
    old, new = next((a,b) for i,a in enumerate(declared) for b in declared[i+1:] if a["actorId"] == b["actorId"])
    def same_ordinal(doc):
        for e in doc["events"]:
            if e["kind"] == "cast" and e["data"]["castId"] == new["castId"]:
                e["data"]["ordinal"] = old["ordinal"]
    cases.append(("distinct cast IDs reuse actor skill ordinal", same_ordinal))
    return cases


def reject_corrupt_record(data, *, expect_reactions=False):
    # Mutate genuine complete recordings, not canned successful fixtures.
    events = data["events"]
    hit = next(i for i,e in enumerate(events) if e["kind"] == "damage-resolved" and e["data"]["actualLoss"] > 0)
    shield = next(i for i,e in enumerate(events) if e["kind"] == "damage-resolved" and e["data"]["shield"])
    periodic = next(i for i,e in enumerate(events) if e["kind"] == "damage-resolved" and e["data"]["frozenOriginId"])
    scheduled = next(i for i,e in enumerate(events) if e["kind"] == "dispel" and e["data"]["transition"] == "scheduled")
    dispel_id = events[scheduled]["data"]["origin"]["originId"]
    applied = next(i for i,e in enumerate(events) if e["kind"] == "dispel" and e["data"]["transition"] == "applied" and e["data"]["origin"]["originId"] == dispel_id)

    def remove_rows(doc, *indices):
        doc["events"] = [dict(e, seq=i) for i,e in enumerate(e for j,e in enumerate(doc["events"]) if j not in indices)]

    def duplicate_row(doc, index):
        es = doc["events"]
        es.insert(index + 1, copy.deepcopy(es[index]))
        for i,e in enumerate(es):
            e["seq"] = i

    releases = [e for e in events if e["kind"] == "cast" and e["data"]["transition"] == "released"]
    earlier = next((i,r["data"]["rootId"]) for i,e in enumerate(events)
                   if e["kind"] == "damage-resolved" and e["data"]["origin"]["skillId"] == "basic"
                   for r in releases if r["tick"] < e["tick"] and r["data"]["actorId"] == e["data"]["origin"]["sourceId"]
                   and r["data"]["skillId"] == "basic" and e["data"]["origin"]["targetId"] in r["data"]["targets"])
    # The latest heal at a surviving fighter is not followed by another HP
    # row: changing its after HP used to pass loss and continuity checks.
    last_hp = {e["data"]["targetId"]: i for i,e in enumerate(events) if e["kind"] == "hp-settled"}
    terminal_heal = next((i for i in last_hp.values() if events[i]["data"]["heal"] > 0 and
                          events[i]["data"]["after"] > events[i]["data"]["before"] + 1), None)

    cases = [
        ("v2 version", lambda d:d.update(contractVersion="battle.v2")),
        ("rules version", lambda d:d.update(rulesVersion="unknown-v3")),
        ("effects digest", lambda d:d["catalogSnapshot"].update(effectsSha256="0"*64)),
        ("private seed", lambda d:d.update(seed="0000000000000042")),
        ("damage accounting", lambda d:d["events"][hit]["data"].update(actualLoss=0)),
        ("shield origin", lambda d:d["events"][shield]["data"]["shield"].update(originId="f"*64)),
        ("unknown release", lambda d:d["events"][hit]["data"]["origin"].update(rootId="f"*64)),
        ("earlier unrelated-in-time release", lambda d:d["events"][earlier[0]]["data"]["origin"].update(rootId=earlier[1])),
        ("missing dispel schedule", lambda d:remove_rows(d, scheduled)),
        ("missing dispel application", lambda d:remove_rows(d, applied)),
        ("missing no-op dispel pair", lambda d:remove_rows(d, scheduled, applied)),
        ("duplicate dispel application", lambda d:duplicate_row(d, applied)),
        ("changed dispel category", lambda d:d["events"][applied]["data"].update(removes="modify")),
        ("false early dispel cancellation", lambda d:d["events"][scheduled]["data"].update(transition="cancelled")),
        ("wrong periodic ordinal", lambda d:d["events"][periodic]["data"]["origin"].update(periodOrdinal=99)),
        ("changed periodic coefficient", lambda d:d["events"][periodic]["data"].update(coefficientBps=1)),
        ("base attack forged", lambda d:d["initialFighters"][0].update(attack=1)),
        ("base signature forged", lambda d:d["initialFighters"][0].update(signatureId="forged")),
        ("fighter identity forged", lambda d:d["initialFighters"][0].update(fighterId="forged")),
        ("snapshot identity changed", lambda d:d.update(snapshotId="forged")),
    ]
    if terminal_heal is not None:
        cases.append(("terminal HP clamp", lambda d:d["events"][terminal_heal]["data"].update(after=events[terminal_heal]["data"]["after"]-1)))
    else:
        assert expect_reactions, "the first real fixture must exercise the healed terminal survivor"

    basic_energy = next(i for i,e in enumerate(events) if e["kind"] == "energy-settled" and any(c["kind"] == "basic-hit" for c in e["data"]["intrinsic"]))
    cases.append(("duplicate energy stage", lambda d:duplicate_row(d, basic_energy)))
    def duplicate_intrinsic(d):
        es = d["events"][basic_energy]["data"]
        basic = next(c for c in es["intrinsic"] if c["kind"] == "basic-hit")
        es["intrinsic"].append(copy.deepcopy(basic))
    cases.append(("duplicate intrinsic contribution", duplicate_intrinsic))
    energy_rows = [(i,e) for i,e in enumerate(events) if e["kind"] == "energy-settled" and any(c["kind"] == "basic-hit" for c in e["data"]["intrinsic"])]
    old_origin, new_i = next((next(c["originId"] for c in older["data"]["intrinsic"] if c["kind"] == "basic-hit"), j)
        for _,older in energy_rows for j,newer in energy_rows
        if older["tick"] < newer["tick"] and older["data"]["actorId"] == newer["data"]["actorId"])
    def old_basic_gain(d):
        next(c for c in d["events"][new_i]["data"]["intrinsic"] if c["kind"] == "basic-hit")["originId"] = old_origin
    cases.append(("wrong-tick basic contribution", old_basic_gain))

    heal_idx = next(i for i,e in enumerate(events) if e["kind"] == "heal-resolved")
    heal_row = events[heal_idx]
    heal_target = heal_row["data"]["origin"]["targetId"]
    heal_settle = next(i for i,e in enumerate(events) if e["kind"] == "hp-settled" and
                       e["tick"] == heal_row["tick"] and e["data"]["targetId"] == heal_target)
    def duplicate_heal(d):
        d["events"][heal_settle]["data"]["heal"] += heal_row["data"]["amount"]
        duplicate_row(d, heal_idx)
    cases.append(("reused heal origin", duplicate_heal))

    # A previous cast ID cannot be recycled even after its release completed.
    cast_rows = [(i,e) for i,e in enumerate(events) if e["kind"] == "cast" and e["data"]["transition"] == "declared"]
    old_cast, new_cast = next((a["data"]["castId"], b["data"]["castId"]) for i,a in cast_rows for j,b in cast_rows
                             if i < j and a["data"]["actorId"] == b["data"]["actorId"] and a["data"]["skillId"] == b["data"]["skillId"])
    def reused_cast(d):
        for e in d["events"]:
            if e["kind"] == "cast" and e["data"]["castId"] == new_cast:
                e["data"]["castId"] = old_cast
    cases.append(("reused cast identity", reused_cast))


    terminal_reaction = next((i for i,e in enumerate(events) if e["kind"] == "reaction" and e["data"]["transition"] == "executed"), None)
    if expect_reactions:
        assert terminal_reaction is not None, "second real fixture must exercise reactions"
    if terminal_reaction is not None:
        cases.extend([
            ("changed reaction depth", lambda d:d["events"][terminal_reaction]["data"].update(depth=4)),
            ("changed reaction due", lambda d:d["events"][terminal_reaction]["data"].update(due=events[terminal_reaction]["tick"]+1)),
            ("changed reaction root", lambda d:d["events"][terminal_reaction]["data"].update(rootId="f"*64)),
            ("changed locked enemy", lambda d:d["events"][terminal_reaction]["data"].update(lockedEnemyId=events[terminal_reaction]["data"]["ownerId"])),
        ])
    cases.extend(arc_mutation_cases(data))
    for label, mutate in cases:
        forged = copy.deepcopy(data)
        mutate(forged)
        try:
            validate(forged)
        except (ValueError, ValidationError):
            continue
        raise AssertionError("corrupt replay accepted: " + label)
    return len(cases)


def training(intent, token=None, profile=None, *, negatives=False, expect_reactions=False):
    status, cookie, body = restart.request("POST", PATH, token=token, profile=profile, intent=intent)
    assert status == 200 and cookie is None
    data = json.loads(body)
    validate(data)
    assert data["contractVersion"] == "battle.v3"
    assert not any(key in data for key in ("seed", "profileId", "reward", "gear"))
    return {"bytes": len(body), "eventCount": len(data["events"]), "endTick": data["endTick"],
            "sha256": hashlib.sha256(body).hexdigest(), "rejectedCorruptReplays": reject_corrupt_record(data, expect_reactions=expect_reactions) if negatives else 0}


def main():
    binary, dsn = str(Path(sys.argv[1]).resolve()), os.environ["EFFECTS_TEST_DSN"]
    target = urlparse(dsn)
    assert target.hostname in ("127.0.0.1", "localhost") and target.path.rsplit("/", 1)[-1] in ("arena", "effects_test", "guest_test"), "disposable loopback DB only"
    restart.PORT = int(os.environ.get("EFFECTS_TEST_PORT", "4216"))
    intent = {"attackers": picks(["iven","orra","neme","vey","saeli"]),
              "defenders": picks(["kirsa","elun","brannoc","drost","tovrin"])}
    REQ.validate(intent)
    reaction_intent = {"attackers": picks(["vey","iven","orra","neme","tovrin"]),
                       "defenders": picks(["elun","kirsa","saeli","brannoc","drost"])}
    REQ.validate(reaction_intent)
    evidence = []
    with restart.process(binary, dsn):
        profile_a, token_a = guest()
        profile_b, token_b = guest()
        assert profile_a != profile_b
        status, _, first = restart.request("POST", OLD_PATH, token=token_a, key="effects-v3-baseline",
                                        intent=restart.INTENT, profile=profile_a)
        original = json.loads(first)
        assert status == 200 and original["firstClear"] and original["coinsGranted"] == 40
        assert original["battle"]["contractVersion"] == "battle.v2"
        battle_id = original["battle"]["battleId"]
        receipt_sha = check_old(dsn, profile_a, battle_id, first)
        before = fingerprint(dsn)
        # Anonymous, real cookie A, real cookie B and malicious old cookie are
        # all equivalent training; none can create/change account records.
        for cookie, profile in ((None,None),(token_a,profile_b),(token_b,profile_a),("__Host-ember_guest=invalid",profile_a)):
            # Exercise the actual second formation as well. It is the same
            # stateless endpoint; no extra owner or persistence path.
            reaction_fixture = cookie == token_b
            evidence.append(training(reaction_intent if reaction_fixture else intent, cookie, profile,
                                     negatives=cookie is None or reaction_fixture, expect_reactions=reaction_fixture))
        for bad in (dict(intent,seed="0000000000000042"),dict(intent,rulesVersion="classic-skills-v2"),
                    dict(intent,effects=[]),dict(intent,stats={}),dict(intent,gear=[]),dict(intent,auto=False),
                    dict(intent,attackers=picks(["vorren","orra","neme","vey","saeli"])),
                    dict(intent,attackers=picks(["iven","iven","neme","vey","saeli"]))):
            status, new_cookie, _ = restart.request("POST",PATH,token=token_a,intent=bad)
            assert 400 <= status < 500 and new_cookie is None
        # Old route remains v2 (new version has no global default effect).
        code, _, raw = restart.request("POST", "/api/v1/battles/wave2/simulate", intent=intent)
        assert code == 200 and json.loads(raw)["contractVersion"] == "battle.v2"
        old_trial={"encounterId":"sluice-echo","formation":restart.INTENT["formation"]}
        code, _, raw = restart.request("POST", "/api/v1/battles/simulate", intent=old_trial)
        r=json.loads(raw)
        assert code==200 and r["contractVersion"]=="battle.v2" and r["catalogVersion"]=="roster.v1"
        assert fingerprint(dsn) == before, "training changed durable state"
        assert check_old(dsn, profile_a, battle_id, first) == receipt_sha
    # No reuse of an in-memory service. This is a new process with the same DB.
    with restart.process(binary, dsn):
        status, _, retry = restart.request("POST",OLD_PATH,token=token_a,key="effects-v3-baseline",
                                         intent=restart.INTENT,profile=profile_a)
        assert status==200 and retry==first
        assert check_old(dsn, profile_a, battle_id, first)==receipt_sha
        evidence.append(training(intent,token_a,profile_a))
        assert fingerprint(dsn)==before, "post-restart durable rows changed"
    print(json.dumps({"actualTrainingRequests":len(evidence),"invalidRequests":8,"records":evidence,
        "publicTables":len(before)-1,"allRowFingerprints":before,"oldReceiptSHA256":receipt_sha,
        "oldArchiveBytes":len(first),"oldArchiveSHA256":hashlib.sha256(first).hexdigest(),
        "oldProcessRestart":"byte-identical","legacyRoutes":"battle.v2"}, indent=2))


if __name__ == "__main__":
    main()
