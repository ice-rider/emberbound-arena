"""Golden equipment swap using real HTTP and an actual API process restart."""
import json
import time
import uuid

import acceptance as a

def first_hit(result):
    return next(e for e in result["battle"]["events"]
                if e.get("actor") == "a.vey" and e["kind"] == "damage" and e.get("skill") == "basic")

def main():
    with a.restart.process(a.BIN, a.DSN):
        c = a.Client()
        assert a.campaign(c, 1, "earn-a")["firstClear"]
        assert a.campaign(c, 2, "earn-b")["firstClear"]
        ids = {x["definitionId"]: x["instanceId"] for x in c.snapshot()["items"]}
        intent = {"nodeId":"stage-1-1", "formation":[{"slot":i,"heroId":h}
                  for i,h in enumerate(["orra","vey","iven","saeli","kirsa"], 1)]}
        endpoint = "/api/v1/campaign/battles"
        slot = a.BASE + "/equip"
        c.call(slot,"reed",a.equipment("vey",ids["cadence-reed"],0))
        _, old = c.call(endpoint,"before",intent)
        c.call(slot,"spindle",a.equipment("vey",ids["impact-spindle"],1))
        _, new = c.call(endpoint,"after",intent)
        for raw, item, rev, attack, interval, damage in (
            (old,"cadence-reed",1,90,18,58), (new,"impact-spindle",2,116,25,74)):
            result = json.loads(raw)
            ev = first_hit(result)
            assert ev["target"] == "d.drost" and ev["amount"] == damage, ev
            owner = uuid.UUID(c.profile)
            battle_id = result["battle"]["battleId"]
            assert battle_id.startswith("b-") and len(battle_id) == 34
            uuid.UUID(hex=battle_id[2:])
            snap=json.loads(a.sql(f"SELECT convert_from(snapshot,'UTF8') FROM guest_campaign_battles WHERE profile_id='{owner}' AND battle_id='{battle_id}'"))
            assert snap["equipmentVersion"] == "equipment.v1" and snap["seed"]
            assert len(snap["fighters"]) == 10 and "seed" not in result["battle"]
            assert snap["attackers"]["vey"]["loadout"]["revision"] == rev
            assert snap["attackers"]["vey"]["loadout"]["items"][0]["instanceId"] == ids[item]
            stats=next(f["Stats"] for f in snap["fighters"] if f["ID"]=="a.vey")
            assert (stats["attack"],stats["intervalTicks"],stats["hp"])==(attack,interval,890)
        assert old != new
    with a.restart.process(a.BIN,a.DSN):
        assert c.call(endpoint,"before",intent)[1] == old
        assert c.call(endpoint,"after",intent)[1] == new
        # Remain compatible with legacy rows from before snapshot was required.
        a.sql(f"UPDATE guest_campaign_battles SET snapshot=NULL WHERE profile_id='{owner}' AND battle_id='{json.loads(old)['battle']['battleId']}'")
        assert c.call(endpoint,"before",intent)[1] == old
    print("PASS battle projection: Vey 90/18/58 → 116/25/74; exact receipts across process restart and legacy NULL snapshot")

if __name__ == "__main__":
    start = int(time.time()*1000)
    status = "broken"
    try:
        main()
        status = "passed"
    except AssertionError:
        status = "failed"
        raise
    finally:
        out = a.ROOT / "qa/out/inventory-allure-results"
        out.mkdir(parents=True, exist_ok=True)
        uid = str(uuid.uuid4())
        report = {"uuid":uid,"historyId":"equipment-combat-projection-v1",
                  "name":"Gear swap changes native combat without rewriting archived replay",
                  "fullName":"inventory.equipment_combat_projection",
                  "labels":[{"name":"suite","value":"Equipment API / PostgreSQL"}],
                  "status":status,"stage":"finished","start":start,"stop":int(time.time()*1000)}
        (out/(uid+"-result.json")).write_text(json.dumps(report))
