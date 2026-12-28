"""Run against the real HTTP entry point, a migrated PostgreSQL and a fresh API process."""
import concurrent.futures
import json
import os
from pathlib import Path
import subprocess
import sys
import time
import uuid

from jsonschema import Draft202012Validator
from referencing import Registry, Resource

import restart

ROOT = Path(__file__).resolve().parents[2]
BASE = "/api/v1/profile/practice"
DSN = os.environ["CAMPAIGN_TEST_DSN"]
BIN = str(Path(sys.argv[1]).resolve())


def contract(which, value):
    local = ROOT / "contracts/api/v1/practice.schema.json"
    battle = ROOT / "contracts/battle/v2/battle-result.schema.json"
    registry = Registry().with_resources((p.as_uri(), Resource.from_contents(json.loads(p.read_text())))
                                        for p in (local, battle))
    Draft202012Validator({"$ref": local.as_uri() + "#/$defs/" + which}, registry=registry).validate(value)


class Client:
    def __init__(self):
        code, cookie, body = restart.request("POST", "/api/v1/session/guest")
        assert code == 201 and cookie
        self.token, self.owner = cookie.split(";", 1)[0], json.loads(body)["id"]

    def call(self, path=BASE, key=None, intent=None, status=200, **headers):
        code, _, data = restart.request("POST" if key else "GET", path, key=key, intent=intent,
                                       token=self.token, profile=headers.pop("profile", self.owner), **headers)
        if status is not None:
            assert code == status, (path, code, data[:400])
        return code, data

    def preview(self):
        v = json.loads(self.call()[1]); contract("view", v); return v


def hero(view, name):
    return next(h for h in view["heroes"] if h["heroId"] == name)


def signature(person):
    # Exclude the deliberately separate practice archive/command receipts; compare permanent rows.
    owner = uuid.UUID(person.owner)
    tables = ("guest_heroes", "guest_campaign_clears", "guest_campaign_battles", "guest_idle_cursors",
              "resource_wallets", "resource_lines", "guest_equipment_instances", "guest_equipped_items",
              "guest_ticket_grants", "guest_recruitment", "guest_hero_copies", "guest_starter_copy_choices")
    return [subprocess.check_output(["psql", "-XAt", "-v", "ON_ERROR_STOP=1", DSN, "-c",
        f"SELECT md5(COALESCE(string_agg(to_jsonb(t)::text, '|' ORDER BY to_jsonb(t)::text), '')) FROM {table} t WHERE profile_id='{owner}'"],
        text=True).strip() for table in tables]


def run():
    slot, trial = BASE+"/slots", BASE+"/battles"
    with restart.process(BIN, DSN):
        a,b = Client(), Client()
        fresh = a.preview()
        assert fresh["slots"] == ["",""] and all(h["effectiveLevel"] == 1 for h in fresh["heroes"])
        a.call(profile="",status=400); b.call(profile=a.owner,status=409)
        # Earn a level normally, and equip a real campaign item on a different L1 hero.
        for n in (1,2):
            campaign_replay = a.call("/api/v1/campaign/battles",f"clear-{n}",
                {**restart.INTENT,"nodeId":f"stage-1-{n}"})[1]
            victory = json.loads(campaign_replay)
            assert victory["firstClear"]
        upgrade = "/api/v1/profile/heroes/orra/upgrade"
        uq=json.loads(a.call(upgrade)[1])["next"]["quote"]
        a.call(upgrade,"upgrade-orra",quote=uq)
        gear=json.loads(a.call("/api/v1/profile/equipment")[1])
        reed=next(i for i in gear["items"] if i["definitionId"]=="cadence-reed")
        before_gear=a.preview()
        a.call("/api/v1/profile/equipment/equip","equip-reed",{"heroId":"vey","slot":"grip","instanceId":reed["instanceId"],"expectedRevision":0})
        r={"slot":1,"heroId":"vey"};a.call(slot,"stale-gear",r,412,practice_quote=before_gear["quote"])
        before=a.preview();v0=hero(before,"vey")
        assert v0["equipmentRevision"] == 1 and v0["permanentLevel"] == v0["effectiveLevel"] == 1
        assert hero(before,"orra")["permanentLevel"] == 2
        a.call(slot,"unowned",{"slot":1,"heroId":"avren"},422,practice_quote=before["quote"])
        a.call(slot,"too-many",{"slot":3,"heroId":"vey"},422,practice_quote=before["quote"])
        a.call(slot,"inject",{**r,"level":10},400,practice_quote=before["quote"])
        a.call(slot,"no-owner",r,400,profile="",practice_quote=before["quote"])
        b.call(slot,"stale-owner",r,409,profile=a.owner,practice_quote=before["quote"])
        permanent=signature(a); other=signature(b)
        match={"encounterId":"sluice-echo","formation":restart.INTENT["formation"]}
        pre_battle=json.loads(a.call(trial,"pre-match",match,practice_quote=before["quote"])[1])
        assert hero({"heroes":pre_battle["attackers"]},"vey")==v0
        assert next(f for f in pre_battle["battle"]["initialFighters"] if f["fighterId"]=="a.vey")["maxHp"]==v0["stats"]["hp"]
        start_receipt=a.call(slot,"assign",r,practice_quote=before["quote"])[1]
        during=json.loads(start_receipt);v1=hero(during,"vey")
        assert (v1["permanentLevel"],v1["effectiveLevel"])==(1,2) and v1["stats"]["hp"]>v0["stats"]["hp"]
        a.call(slot,"duplicate",{"slot":2,"heroId":"vey"},409,practice_quote=during["quote"])
        a.call(slot,"assign",{"slot":2,"heroId":"vey"},409,practice_quote=before["quote"])
        # Exactly one of two different valid placements reading the same quote wins.
        def contender(name):
            return a.call(slot,"also-"+name,{"slot":2,"heroId":name},None,practice_quote=during["quote"])[0]
        with concurrent.futures.ThreadPoolExecutor(2) as pool:
            assert sorted(pool.map(contender,["brannoc","neme"])) == [200,412]
        active=a.preview()
        assert active["slots"][0]=="vey" and all(active["slots"])
        a.call(trial,"bad-attacker",{**match,"formation":[{"slot":1,"heroId":"avren"},*match["formation"][1:]]},422,practice_quote=active["quote"])
        a.call(trial,"stale-match",match,412,practice_quote=before["quote"])
        a.call(trial,"client-stats",{**match,"attack":999},400,practice_quote=active["quote"])
        played=a.call(trial,"match",match,practice_quote=active["quote"])[1]
        result=json.loads(played); contract("battleRequest",match); contract("battleResult",result)
        # Demonstrate specifically that a victory grants nothing, not just a loss.
        outcomes={pre_battle["battle"]["outcome"],result["battle"]["outcome"]}
        # Test varied formations, not a spin on the same RNG state.
        formations = [
            ("sluice-echo", ("orra","vey","iven","saeli","kirsa")),
            ("kite-crossing", ("orra","brannoc","elun","iven","saeli")),
            ("amber-weir", ("brannoc","orra","vey","iven","saeli")),
            ("sluice-echo", ("brannoc","orra","tovrin","neme","elun")),
        ]
        for attempt in range(16):
            if {"attacker_win","defender_win"} <= outcomes:
                break
            encounter, team=formations[attempt % len(formations)]
            witness={"encounterId":encounter,"formation":[{"slot":i,"heroId":h} for i,h in enumerate(team,1)]}
            candidate=json.loads(a.call(trial,f"victory-witness-{attempt}",witness,practice_quote=active["quote"])[1])
            outcomes.add(candidate["battle"]["outcome"])
        assert {"attacker_win","defender_win"} <= outcomes, f"missing win/loss practice witness: {outcomes}"

        selected=[hero(active,p["heroId"]) for p in match["formation"]]
        assert result["attackers"]==selected and result["mode"]=="practice.v1"
        initial=result["battle"]["initialFighters"];assert len(initial)==10 and result["battle"]["events"]
        for h in selected:
            fighter=next(f for f in initial if f["fighterId"]=="a."+h["heroId"])
            assert fighter["maxHp"]==h["stats"]["hp"]
        cleared=json.loads(a.call(slot,"remove",{"slot":1,"heroId":None},practice_quote=active["quote"])[1])
        assert hero(cleared,"vey")==v0
        post_battle=json.loads(a.call(trial,"post-match",match,practice_quote=cleared["quote"])[1])
        assert hero({"heroes":post_battle["attackers"]},"vey")==v0
        assert next(f for f in post_battle["battle"]["initialFighters"] if f["fighterId"]=="a.vey")["maxHp"]==v0["stats"]["hp"]
        assert b.preview()["slots"]==["",""] and signature(a)==permanent and signature(b)==other
    with restart.process(BIN,DSN):
        assert a.preview()==cleared
        assert a.call("/api/v1/campaign/battles","clear-2",{**restart.INTENT,"nodeId":"stage-1-2"})[1]==campaign_replay
        assert a.call(trial,"match",match,practice_quote=active["quote"])[1]==played
        assert a.call(slot,"assign",r,practice_quote=before["quote"])[1]==start_receipt
        b.call(trial,"match",match,409,profile=a.owner,practice_quote=active["quote"])
        assert signature(a)==permanent and signature(b)==other
    print(f'PASS practice: Vey HP {v0["stats"]["hp"]} -> {v1["stats"]["hp"]} -> {hero(cleared,"vey")["stats"]["hp"]}; '
          f'{len(played)} replay bytes identical after restart; {result["battle"]["outcome"]}; both win and loss grant nothing; 2 profiles and 12 permanent tables unchanged; historical campaign replay exact.')


if __name__=="__main__":
    start=int(time.time()*1000);status="broken"
    try:
        run();status="passed"
    except AssertionError:
        status="failed";raise
    finally:
        out=ROOT/"qa/out/practice-allure-results";out.mkdir(parents=True,exist_ok=True)
        uid=str(uuid.uuid4())
        record={"uuid":uid,"historyId":"practice-native-owner-restart-v1","name":"Experiment with owned trained heroes without permanent rewards",
                "fullName":"practice.level_before_during_after","stage":"finished","status":status,"start":start,"stop":int(time.time()*1000),
                "labels":[{"name":"suite","value":"Practice API / PostgreSQL"}]}
        (out/(uid+"-result.json")).write_text(json.dumps(record))
