"""Exercise isolated native Wave2 on the actual API and verify PostgreSQL is unchanged."""
import json
import os
from pathlib import Path
import subprocess
import sys

from jsonschema import Draft202012Validator

import restart

ROOT = Path(__file__).resolve().parents[2]
PATH = "/api/v1/battles/wave2/simulate"
REQUEST = Draft202012Validator(json.loads((ROOT / "contracts/api/v1/wave2-simulate-request.schema.json").read_text()))
RESULT = Draft202012Validator(json.loads((ROOT / "contracts/battle/v2/battle-result.schema.json").read_text()))
TABLES = (
    "guest_profiles", "guest_sessions", "guest_inventory", "resource_wallets",
    "resource_commands", "resource_lines", "guest_heroes", "guest_campaign_clears",
    "guest_campaign_battles", "guest_idle_cursors", "guest_ticket_grants",
    "guest_recruitment", "guest_hero_copies", "guest_equipment_instances",
    "guest_equipped_items", "guest_starter_copy_choices", "guest_practice_state",
    "guest_practice_slots", "guest_practice_battles",
)


def fingerprint(dsn):
    # Read-only fixture SQL; unlike a count-only check, detects any changed row
    # or existing receipt, even if a compensating deletion/insertion preserves counts.
    stmt = " UNION ALL ".join(
        f"SELECT '{table}',count(*),md5(coalesce(string_agg(row_to_json(t)::text,'' ORDER BY row_to_json(t)::text),'')) FROM {table} AS t"
        for table in TABLES
    )
    return subprocess.check_output(["psql", "-XAt", "-v", "ON_ERROR_STOP=1", dsn, "-c", stmt])


def picks(ids):
    return [{"slot": i, "heroId": hero} for i, hero in enumerate(ids, 1)]


def main():
    restart.PORT = int(os.environ.get("WAVE2_TEST_PORT", "4208"))
    binary, dsn = str(Path(sys.argv[1]).resolve()), os.environ["CAMPAIGN_TEST_DSN"]
    intent = {
        "attackers": picks(["vorren","mavira","terrik","ossin","lumea"]),
        "defenders": picks(["radek","tesra","avren","liora","veskar"]),
    }
    REQUEST.validate(intent)
    with restart.process(binary, dsn):
        status, cookie, body = restart.request("POST","/api/v1/session/guest")
        assert status == 201 and cookie
        profile, token = json.loads(body)["id"],cookie.split(";",1)[0]
        status, _, first = restart.request("POST","/api/v1/campaign/battles",token=token,key="wave2-baseline",intent=restart.INTENT,profile=profile)
        assert status == 200 and json.loads(first)["firstClear"]
        initial=fingerprint(dsn)
        # One anonymous and one cookie-bearing request are equally hypothetical.
        for cookie_value in (None, token):
            status, new_cookie, raw=restart.request("POST",PATH,token=cookie_value,intent=intent)
            assert status==200 and new_cookie is None
            result=json.loads(raw)
            RESULT.validate(result)
            assert result["catalogVersion"]=="roster.v1-shoal.v1-wave2.v1"
            assert len(result["initialFighters"])==10 and result["endTick"]>0 and result["events"]
            assert "seed" not in result and "reward" not in result
        assert fingerprint(dsn)==initial, "anonymous wave2 altered durable state"
        invalid={"nodeId":"stage-1-1","formation":intent["attackers"]}
        status,_,_=restart.request("POST","/api/v1/campaign/battles",token=token,key="reject-wave2-owned",intent=invalid,profile=profile)
        assert status==422
        old_trial={"encounterId":"sluice-echo","formation":intent["attackers"]}
        assert restart.request("POST","/api/v1/battles/simulate",intent=old_trial)[0]==422
        # The existing anonymous route still has its original content version.
        old_trial["formation"]=restart.INTENT["formation"]
        code,_,raw=restart.request("POST","/api/v1/battles/simulate",intent=old_trial)
        assert code==200 and json.loads(raw)["catalogVersion"]=="roster.v1"
    with restart.process(binary,dsn):
        status,_,retry=restart.request("POST","/api/v1/campaign/battles",token=token,key="wave2-baseline",intent=restart.INTENT,profile=profile)
        assert status==200 and retry==first
    print("PASS isolated native Wave2: anonymous and cookie-bearing 5v5; 19 durable tables byte-fingerprint unchanged; live campaign/old trial reject Wave2; old archive byte-identical across process restart")


if __name__=="__main__":
    main()
