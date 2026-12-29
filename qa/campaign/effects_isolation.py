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


def reject_corrupt_record(data):
    # Mutate a genuine complete recording, not canned successful fixtures.
    hit = next(i for i,e in enumerate(data["events"]) if e["kind"]=="damage-resolved" and e["data"]["actualLoss"]>0)
    shield = next(i for i,e in enumerate(data["events"]) if e["kind"]=="damage-resolved" and e["data"]["shield"])
    cases = (
        lambda d:d.update(contractVersion="battle.v2"),
        lambda d:d.update(rulesVersion="unknown-v3"),
        lambda d:d["catalogSnapshot"].update(effectsSha256="0"*64),
        lambda d:d.update(seed="0000000000000042"),
        lambda d:d["events"][hit]["data"].update(actualLoss=0),
        lambda d:d["events"][shield]["data"]["shield"].update(originId="f"*64),
        lambda d:d["events"][hit]["data"]["origin"].update(rootId="f"*64),
    )
    for mutate in cases:
        forged=copy.deepcopy(data);mutate(forged)
        try:
            validate(forged)
        except (ValueError, ValidationError):
            continue
        raise AssertionError("corrupt replay accepted")
    return len(cases)


def training(intent, token=None, profile=None, *, negatives=False):
    status, cookie, body = restart.request("POST", PATH, token=token, profile=profile, intent=intent)
    assert status == 200 and cookie is None
    data = json.loads(body)
    validate(data)
    assert data["contractVersion"] == "battle.v3"
    assert not any(key in data for key in ("seed", "profileId", "reward", "gear"))
    return {"bytes": len(body), "eventCount": len(data["events"]), "endTick": data["endTick"],
            "sha256": hashlib.sha256(body).hexdigest(), "rejectedCorruptReplays": reject_corrupt_record(data) if negatives else 0}


def main():
    binary, dsn = str(Path(sys.argv[1]).resolve()), os.environ["EFFECTS_TEST_DSN"]
    target = urlparse(dsn)
    assert target.hostname in ("127.0.0.1", "localhost") and target.path.rsplit("/", 1)[-1] in ("arena", "effects_test", "guest_test"), "disposable loopback DB only"
    restart.PORT = int(os.environ.get("EFFECTS_TEST_PORT", "4216"))
    intent = {"attackers": picks(["iven","orra","neme","vey","saeli"]),
              "defenders": picks(["kirsa","elun","brannoc","drost","tovrin"])}
    REQ.validate(intent)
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
            evidence.append(training(intent,cookie,profile,negatives=cookie is None))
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
