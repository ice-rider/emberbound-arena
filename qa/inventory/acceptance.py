"""Inventory acceptance against real API processes and a private PostgreSQL database."""
import concurrent.futures
import json
import os
from pathlib import Path
import subprocess
import sys
import time
import uuid

from jsonschema import Draft202012Validator, FormatChecker

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "campaign"))
import restart

ROOT = Path(__file__).resolve().parents[2]
BASE = "/api/v1/profile/equipment"
DSN = os.environ["INVENTORY_TEST_DSN"]
BIN = str(Path(sys.argv[1]).resolve())
CONTRACT = json.loads((ROOT / "contracts/api/v1/equipment.schema.json").read_text())
VALIDATOR = Draft202012Validator(CONTRACT["$defs"]["snapshot"], format_checker=FormatChecker())


def sql(stmt, *args):
    return subprocess.check_output(["psql", "-XAt", "-v", "ON_ERROR_STOP=1", DSN, *args, "-c", stmt], text=True).strip()


class Client:
    def __init__(self):
        code, cookie, body = restart.request("POST", "/api/v1/session/guest")
        assert code == 201 and cookie, (code, body)
        self.token, self.profile = cookie.split(";", 1)[0], json.loads(body)["id"]

    def call(self, endpoint="", key=None, intent=None, status=200, profile=None, quote=None):
        code, _, body = restart.request("POST" if key else "GET", endpoint or BASE,
            token=self.token, key=key, intent=intent, quote=quote,
            profile=self.profile if profile is None else profile)
        if status is not None:
            assert code == status, (endpoint, key, code, body[:300])
        if code == 200 and (not endpoint or endpoint == BASE or endpoint.startswith(BASE + "/")):
            VALIDATOR.validate(json.loads(body))
        return code, body

    def snapshot(self):
        return json.loads(self.call()[1])

    def hero(self, name):
        return next(h for h in self.snapshot()["heroes"] if h["heroId"] == name)


def equipment(name, instance, revision):
    return {"heroId": name, "instanceId": instance, "expectedRevision": revision, "slot": "grip"}


def campaign(client, index, key, status=200):
    other = ["brannoc", "orra", "tovrin", "neme", "elun"]
    team = ["orra", "vey", "iven", "saeli", "kirsa"] if index < 3 else other
    intent = {"nodeId": f"stage-1-{index}", "formation": [{"slot": i, "heroId": h} for i, h in enumerate(team, 1)]}
    return json.loads(client.call("/api/v1/campaign/battles", key, intent, status)[1])


def main():
    with restart.process(BIN, DSN):
        a, b = Client(), Client()
        assert len(a.snapshot()["heroes"]) == 10 and a.snapshot()["items"] == []
        # These queries are for the isolated fixture, not authority to grant game resources.
        def no_first_clear():
            assert a.snapshot()["items"] == []
            assert json.loads(a.call("/api/v1/profile/wallet")[1])["coins"] == "0"
            assert json.loads(a.call("/api/v1/profile/recruitment")[1])["tickets"] == 0
            owner = uuid.UUID(a.profile)
            for table in ("resource_commands", "resource_lines", "resource_wallets",
                          "guest_campaign_clears", "guest_campaign_battles",
                          "guest_equipment_instances", "guest_ticket_grants"):
                assert sql(f"SELECT count(*) FROM {table} WHERE profile_id='{owner}'") == "0", table

        # Early failure inside the equipment first-clear trigger.
        sql("""CREATE FUNCTION reject_item_test() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'fixture failure'; END $$;
         CREATE TRIGGER reject_item_test BEFORE INSERT ON guest_equipment_instances FOR EACH ROW EXECUTE FUNCTION reject_item_test();""")
        try:
            assert campaign(a, 1, "first", 503)["error"]["code"] == "campaign_unavailable"
            no_first_clear()
        finally:
            sql("DROP TRIGGER reject_item_test ON guest_equipment_instances; DROP FUNCTION reject_item_test()")
        # Late failure at ledger receipt commit, only when ALL preceding mutations
        # are visible inside the same transaction. If a write is missing, permit
        # insert: the expected 503 assertion fails rather than faking the proof.
        sql("""CREATE FUNCTION reject_campaign_receipt_test() RETURNS trigger LANGUAGE plpgsql AS $$
          BEGIN
            IF NEW.kind='campaign.battle' AND NEW.command_key='first'
              AND (SELECT count(*) FROM guest_campaign_clears WHERE profile_id=NEW.profile_id)=1
              AND (SELECT count(*) FROM guest_campaign_battles WHERE profile_id=NEW.profile_id)=1
              AND (SELECT count(*) FROM guest_equipment_instances WHERE profile_id=NEW.profile_id)=2
              AND (SELECT count(*) FROM guest_ticket_grants WHERE profile_id=NEW.profile_id)=1
              AND (SELECT count(*) FROM resource_lines WHERE profile_id=NEW.profile_id AND command_key=NEW.command_key)=1
              AND (SELECT balance FROM resource_wallets WHERE profile_id=NEW.profile_id AND currency='coins')=40
            THEN RAISE EXCEPTION 'fixture failure after all campaign writes';
            END IF;
            RETURN NEW;
          END $$;
          CREATE TRIGGER reject_campaign_receipt_test BEFORE INSERT ON resource_commands FOR EACH ROW EXECUTE FUNCTION reject_campaign_receipt_test();""")
        try:
            assert campaign(a, 1, "first", 503)["error"]["code"] == "campaign_unavailable"
            no_first_clear()
        finally:
            sql("DROP TRIGGER reject_campaign_receipt_test ON resource_commands; DROP FUNCTION reject_campaign_receipt_test()")
        assert campaign(a, 1, "first")["firstClear"]
        assert not campaign(a, 1, "second")["firstClear"]
        assert len(a.snapshot()["items"]) == 2 and not b.snapshot()["items"]
        for i in range(2, 7):
            assert campaign(a, i, f"node-{i}")["firstClear"]
        before = a.snapshot()
        assert len(before["items"]) == 8 and before["starterCopyChoice"] == {"available": True}
        ids = {x["definitionId"]: x["instanceId"] for x in before["items"]}
        slot_url = BASE + "/equip"
        race = [("fit-vey", equipment("vey", ids["cadence-reed"], 0)), ("fit-iven", equipment("iven", ids["cadence-reed"], 0))]
        with concurrent.futures.ThreadPoolExecutor(2) as pool:
            result = list(pool.map(lambda p: a.call(slot_url, *p, status=None), race))
        assert sorted(x[0] for x in result) == [200, 409], result
        winner = next(i for i, res in enumerate(result) if res[0] == 200)
        key, intent = race[winner]
        name = intent["heroId"]
        original = result[winner][1]
        assert a.hero(name)["revision"] == 1
        assert sum(len(h["items"]) for h in a.snapshot()["heroes"]) == 1
        a.call(slot_url, "old-rev", equipment(name, ids["impact-spindle"], 0), 412)
        a.call(slot_url, "wrong-class", equipment(name, ids["ballast-loop"], 1), 422)
        b.call(slot_url, "foreign-item", intent, 404)
        b.call(slot_url, key, intent, 409, profile=a.profile)
        b.call(BASE, status=409, profile=a.profile)
        a.call(slot_url, "unconfirmed", intent, 400, profile="")
        a.call(slot_url, key, equipment(name, None, 1), 409)
        assert a.call(slot_url, key, intent)[1] == original
        changed = json.loads(a.call(slot_url, "replace", equipment(name, ids["impact-spindle"], 1))[1])
        assert next(x for x in changed["items"] if x["definitionId"] == "cadence-reed").get("equippedBy") is None
        a.call(slot_url, "same", equipment(name, ids["impact-spindle"], 2))
        assert a.hero(name)["revision"] == 2
        a.call(slot_url, "unequip", equipment(name, None, 2))
        assert a.hero(name)["items"] == []
        assert a.hero(name)["revision"] == 3
        # The grant for one starter cannot mint copies for the other nine.
        pick = {"heroId": "vey"}
        choice = a.call(BASE+"/starter-copy", "choose", pick)[1]
        assert a.hero("vey")["copies"] == 1
        a.call(BASE+"/starter-copy", "choose-again", pick)
        a.call(BASE+"/starter-copy", "choose-other", {"heroId":"iven"}, 409)
        assert a.hero("vey")["copies"] == 1 and a.hero("iven")["copies"] == 0
        promote = BASE+"/ascend"
        vey = a.hero("vey")
        too_early = {"heroId":"vey","quote":vey["next"]["quote"]}
        snap = a.snapshot()
        a.call(promote, "too-early", too_early, 409)
        assert a.snapshot() == snap
        # Real coin ledger funds both levels from the previous campaign victories.
        for i in (1, 2):
            upgrade = "/api/v1/profile/heroes/vey/upgrade"
            q = json.loads(a.call(upgrade)[1])["next"]["quote"]
            a.call(upgrade, f"level-{i}", quote=q)
        a.call(promote, "old-quote", too_early, 412)
        # A level-eligible different hero cannot spend Vey's personal copy.
        for i in (1, 2):
            upgrade = "/api/v1/profile/heroes/iven/upgrade"
            q = json.loads(a.call(upgrade)[1])["next"]["quote"]
            a.call(upgrade, f"iven-level-{i}", quote=q)
        other = a.hero("iven")
        assert other["level"] == 3 and other["copies"] == 0 and not other["next"]["canConfirm"]
        a.call(promote, "wrong-copy", {"heroId":"iven","quote":other["next"]["quote"]}, 409)
        assert a.hero("vey")["copies"] == 1
        current=a.hero("vey")
        assert current["next"]["canConfirm"] and current["next"]["remainingCopies"] == 0
        asc={"heroId":"vey","quote":current["next"]["quote"]}
        # Inject a DB fault after the decrement, before rank write; the caller must observe no debit or receipt.
        sql("""CREATE FUNCTION reject_rank_test() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'fixture failure'; END $$;
         CREATE TRIGGER reject_rank_test BEFORE UPDATE OF equipment_rank ON guest_heroes FOR EACH ROW EXECUTE FUNCTION reject_rank_test();""")
        try:
            a.call(promote, "ascend", asc, 503)
            assert a.hero("vey") == current
        finally:
            sql("DROP TRIGGER reject_rank_test ON guest_heroes; DROP FUNCTION reject_rank_test()")
        asc_receipt=a.call(promote,"ascend",asc)[1]
        assert a.hero("vey")["rank"] == 1 and a.hero("vey")["copies"] == 0
        # Six earned tickets and at most three new heroes guarantee at least one natural duplicate.
        recruit_path = "/api/v1/profile/recruitment"
        personal = None
        for n in range(6):
            offer = json.loads(a.call(recruit_path)[1])
            action = {"poolVersion":"shoal.v1","mode":"draw"}
            if offer["choiceRequired"]:
                action = {"poolVersion":"shoal.v1","mode":"choose","heroId":offer["selectable"][0]}
            code,_,data=restart.request("POST",recruit_path,token=a.token,profile=a.profile,key=f"earn-{n}",intent=action,recruitment_quote=offer["quote"])
            assert code==200, data
            result=json.loads(data)
            if result["outcome"]=="duplicate":
                personal=result["heroId"]
                break
        assert personal is not None
        assert a.hero(personal)["copies"]==1 and a.hero("vey")["copies"]==0
        for n in (1,2):
            upgrade=f"/api/v1/profile/heroes/{personal}/upgrade"
            q=json.loads(a.call(upgrade)[1])["next"]["quote"]
            a.call(upgrade,f"raise-recruit-{n}",quote=q)
        a.call(promote,"ascend-recruit",{"heroId":personal,"quote":a.hero(personal)["next"]["quote"]})
        assert a.hero(personal)["rank"]==1 and a.hero(personal)["copies"]==0
        a.call(slot_url,"equip-recruit",{"heroId":personal,"slot":"mantle","instanceId":ids["chalk-mantle"],"expectedRevision":1})
        assert a.hero(personal)["items"][0]["definitionId"]=="chalk-mantle"
        before=a.snapshot()
        a.call(promote,"no-spare",{"heroId":"vey","quote":a.hero("vey")["next"]["quote"]},409)
        assert a.snapshot() == before
    # Fresh process and connection pool: no dependency on in-process snapshots.
    with restart.process(BIN, DSN):
        status, cookie, identity = restart.request("POST", "/api/v1/session/guest", token=a.token)
        assert status == 200 and cookie is None and json.loads(identity)["id"] == a.profile
        assert a.snapshot() == before
        # The older compact inventory resource still advertises actual owned gear.
        assert len(json.loads(a.call("/api/v1/profile/inventory")[1])["items"]) == 8
        assert a.call(slot_url,key,intent)[1] == original
        assert a.call(BASE+"/starter-copy","choose",pick)[1] == choice
        assert a.call(promote,"ascend",asc)[1] == asc_receipt
        assert b.snapshot()["items"] == []
        # A previous-version world is covered independently by the isolated migration fixture.
    print("PASS inventory: real campaign grants and rollback, duplicate clear, owner, 2-way race, swap/unequip, starter choice, personal recruit copy and rank debit/rollback, schema validation and receipt replay after process restart")


if __name__ == "__main__":
    start = int(time.time() * 1000)
    status = "broken"
    try:
        main()
        status = "passed"
    except AssertionError:
        status = "failed"
        raise
    finally:
        out = ROOT / "qa/out/inventory-allure-results"
        out.mkdir(parents=True, exist_ok=True)
        uid = str(uuid.uuid4())
        report = {"uuid": uid, "historyId": "inventory-campaign-ownership-replay-v1", "name": "Earn gear, race a slot, spend a personal copy and replay after process restart", "fullName": "inventory.campaign_to_ascension", "labels":[{"name":"suite","value":"Equipment API / PostgreSQL"}], "status": status, "stage":"finished", "start":start, "stop":int(time.time()*1000)}
        (out / (uid+"-result.json")).write_text(json.dumps(report))
