"""One real free-to-play journey, using the published seeded campaign and elective recruitment."""
import json
import os
from pathlib import Path
import sys
import traceback
import uuid

from support import Journal, Player, Report, ROOT, restart, rows, state

BATTLE = "/api/v1/campaign/battles"
RECRUIT = "/api/v1/profile/recruitment"
EQUIP = "/api/v1/profile/equipment"
PRACTICE = "/api/v1/profile/practice"
WALLET = "/api/v1/profile/wallet"
PICK = {"poolVersion": "shoal.v1", "mode": "choose", "heroId": "avren"}


def team(*heroes):
    return [{"slot": i, "heroId": h} for i, h in enumerate(heroes, 1)]


def run(report, binary, dsn):
    battles = json.loads((ROOT / "content/campaign/v1/campaign.json").read_text())["nodes"]
    expected_lines = []
    with restart.process(binary, dsn):
        a, b = Player(), Player()
        audit = Journal(dsn, a, b)
        untouched = state(dsn, b.owner)
        def preview(hero):
            return next(h for h in a.get(EQUIP)["heroes"] if h["heroId"] == hero)

        with report.step("Six published campaign encounters; only first clears grant tickets and equipment"):
            assert a.get(WALLET)["coins"] == "0" and a.get(RECRUIT)["tickets"] == 0
            assert len(a.get(EQUIP)["heroes"]) == 10 and a.get(EQUIP)["items"] == []
            empty = a.get(RECRUIT)["quote"]
            audit.reject(RECRUIT, "no-tickets", PICK, 409, "insufficient_earned", recruitment_quote=empty)
            audit.reject(BATTLE, "locked", {**restart.INTENT,"nodeId":"stage-1-2"}, 409, "node_locked")
            for n in range(1, 7):
                node = f"stage-1-{n}"
                key = f"clear-{n}"
                formation = restart.INTENT["formation"] if n < 3 else team("brannoc", "orra", "tovrin", "neme", "elun")
                win = audit.command(BATTLE, key, {"nodeId": node, "formation": formation})
                expected = next(x["firstClearCoins"] for x in battles if x["id"] == node)
                assert win["battle"]["outcome"] == "attacker_win" and win["firstClear"] and win["coinsGranted"] == expected
                expected_lines.append((key, expected))
            assert len(a.get(EQUIP)["items"]) == 8 and a.get(RECRUIT)["tickets"] == 6

        with report.step("Spend three earned tickets; the chosen hero is actually owned"):
            audit.reject(RECRUIT, "old-offer", PICK, 412, "stale_quote", recruitment_quote=empty)
            offer = a.get(RECRUIT)
            assert "avren" in offer["selectable"] and offer["choiceCost"] == 3
            received = audit.command(RECRUIT, "choose-avren", PICK, recruitment_quote=offer["quote"])
            assert (received["heroId"], received["outcome"], received["ticketsSpent"], received["tickets"]) == ("avren","new",3,3)
            assert len(a.get(EQUIP)["heroes"]) == 11 and preview("avren")["level"] == 1

        with report.step("Equip loot from a real clear, not a fixture grant"):
            gear = next(x for x in a.get(EQUIP)["items"] if x["definitionId"] == "braced-loop")
            equip = {"heroId":"avren","slot":"grip","instanceId":gear["instanceId"],"expectedRevision":0}
            audit.reject(EQUIP+"/equip", "stale-equip", {**equip,"expectedRevision":1}, 412, "stale_inventory")
            audit.command(EQUIP+"/equip", "equip-avren", equip)
            assert preview("avren")["items"][0]["instanceId"] == gear["instanceId"]

        with report.step("Spend earned coins and a personal copy; ranks are persistent only after confirmation"):
            copy = {"heroId":"vey"}
            audit.command(EQUIP+"/starter-copy", "choose-copy", copy)
            assert preview("vey")["copies"] == 1
            url = "/api/v1/profile/heroes/vey/upgrade"
            too_early = {"heroId":"vey","quote":preview("vey")["next"]["quote"]}
            audit.reject(EQUIP+"/ascend","too-early",too_early,409,"recipe_unavailable")
            previous = None
            for n, cost in enumerate((45,60), 1):
                q = a.get(url)["next"]
                assert int(q["cost"]) == cost
                if previous:
                    audit.reject(url,"old-level",None,412,"stale_quote",quote=previous)
                changed = audit.command(url,f"level-{n}",quote=q["quote"])
                assert changed["level"] == n+1
                expected_lines.append((f"level-{n}",-cost))
                previous = q["quote"]
            rank = audit.command(EQUIP+"/ascend","promote",{"heroId":"vey","quote":preview("vey")["next"]["quote"]})
            assert next(h for h in rank["heroes"] if h["heroId"] == "vey")["rank"] == 1
            assert preview("vey")["copies"] == 0

        with report.step("A changed formation fights with the earned item and assigned rank"):
            lineup = team("avren","vey","iven","saeli","kirsa")
            intent = {"nodeId":"stage-1-1","formation":lineup}
            audit.reject(BATTLE, "dup-slot", {**intent,"formation":[lineup[0],*lineup[:-1]]},422,"invalid_formation")
            result = audit.command(BATTLE,"replay-node",intent)
            fight = result["battle"]
            assert not result["firstClear"] and result["coinsGranted"] == 0 and len(fight["initialFighters"]) == 10
            assert len(fight["events"]) > 0 and fight["catalogVersion"] == "roster.v1-shoal.v1"
            private = json.loads(rows(dsn, f"SELECT convert_from(snapshot,'UTF8') FROM guest_campaign_battles WHERE profile_id='{uuid.UUID(a.owner)}' AND battle_id='{fight_id(fight)}'"))
            assert private["attackers"]["avren"]["loadout"]["items"][0]["instanceId"] == gear["instanceId"]
            assert private["attackers"]["vey"]["level"] == 3 and private["attackers"]["vey"]["loadout"]["rank"] == 1
            assert {(f["ID"], f["Slot"]) for f in private["fighters"] if f["ID"].startswith("a.")} == {("a."+p["heroId"],p["slot"]) for p in lineup}

        with report.step("Practice level selection uses the same recruit but cannot mint a reward"):
            p = a.get(PRACTICE)
            audit.command(PRACTICE+"/slots","practice-slot",{"slot":1,"heroId":"avren"},practice_quote=p["quote"])
            p = a.get(PRACTICE)
            trial = audit.command(PRACTICE+"/battles","practice-match",
                                  {"encounterId":"sluice-echo","formation":lineup},practice_quote=p["quote"])
            avren = next(h for h in trial["attackers"] if h["heroId"] == "avren")
            assert avren["effectiveLevel"] == 3 and avren["permanentLevel"] == 1
            assert len(trial["battle"]["initialFighters"]) == 10 and trial["battle"]["events"]
            assert preview("avren")["level"] == 1

        with report.step("Independently reconcile every credit and debit against wallet, tickets and receipts"):
            owner = uuid.UUID(a.owner)
            got = rows(dsn, f"""SELECT command_key,delta,balance_after FROM resource_lines
                JOIN resource_commands USING(profile_id,command_key) WHERE profile_id='{owner}'
                ORDER BY created_at,command_key,line_no""")
            balance, expected = 0, []
            for key, delta in expected_lines:
                balance += delta
                expected.append(f"{key}|{delta}|{balance}")
            assert got.splitlines() == expected, (got, expected)
            assert int(a.get(WALLET)["coins"]) == int(rows(dsn,f"SELECT balance FROM resource_wallets WHERE profile_id='{owner}'")) == balance
            assert (rows(dsn,f"SELECT count(*) FROM guest_ticket_grants WHERE profile_id='{owner}'"),
                    rows(dsn,f"SELECT spent FROM guest_recruitment WHERE profile_id='{owner}'"),
                    a.get(RECRUIT)["tickets"]) == ("6","3",3)
            actual_keys = rows(dsn, f"SELECT command_key FROM resource_commands WHERE profile_id='{owner}' ORDER BY command_key").splitlines()
            assert actual_keys == sorted(args["key"] for _,args,_ in audit.commands)
            assert state(dsn, b.owner) == untouched and b.get(WALLET)["coins"] == "0"
            saved = state(dsn, a.owner)
            # B may independently spend the same operation key; this must not recover A's receipt.
            alternate = Journal(dsn, b, a)
            other = alternate.command(BATTLE, "clear-1", restart.INTENT)
            assert other["firstClear"] and other["coinsGranted"] == 40
            assert other["battle"]["battleId"] != json.loads(audit.commands[0][2])["battle"]["battleId"]
            other_id = uuid.UUID(b.owner)
            assert rows(dsn, f"SELECT command_key,delta,balance_after FROM resource_lines WHERE profile_id='{other_id}'") == "clear-1|40|40"
            assert rows(dsn, f"SELECT balance FROM resource_wallets WHERE profile_id='{other_id}'") == b.get(WALLET)["coins"] == "40"
            assert b.get(RECRUIT)["tickets"] == 1 and len(b.get(EQUIP)["items"]) == 2
            alternate.reject(EQUIP+"/equip","foreign-item",{**equip,"heroId":"orra"},404,"resource_not_owned")
            assert state(dsn,a.owner) == saved
            saved_b = state(dsn,b.owner)
            report.evidence = {"seedSource":"published campaign.v1; elective recruit, no random injection",
                               "ledger":expected, "wallet":balance,"earnedTickets":6,"ticketsSpent":3,"ticketsLeft":3,
                               "earnedItems":len(a.get(EQUIP)["items"]),"recruit":"avren","finalBattleEvents":len(fight["events"]),
                               "otherWallet":40,"otherTickets":1,"otherOwnedItems":2,
                               "acceptedCommands":len(audit.commands)+len(alternate.commands),
                               "rejectedCommands":audit.rejections+alternate.rejections}
    with report.step("Restart the real API, replay every command byte-for-byte, verify identical database state"):
        with restart.process(binary, dsn):
            report.evidence["bytesReplayedAfterRestart"] = audit.replay_all() + alternate.replay_all()
            assert state(dsn, a.owner) == saved and state(dsn, b.owner) == saved_b
            assert a.get(RECRUIT)["tickets"] == 3 and a.get(WALLET)["coins"] == str(balance)
    print("PASS collection audit:", json.dumps(report.evidence))


def fight_id(fight):
    bid = fight["battleId"]
    assert bid.startswith("b-") and uuid.UUID(hex=bid[2:]).hex == bid[2:]
    return bid


if __name__ == "__main__":
    report = Report()
    try:
        run(report, str(Path(sys.argv[1]).resolve()), os.environ["CAMPAIGN_TEST_DSN"])
    except BaseException as e:
        report.save("failed" if isinstance(e, AssertionError) else "broken", traceback.format_exc())
        raise
    else:
        report.save("passed")
