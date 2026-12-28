"""Earn on the live campaign, recruit, restart the API, use and level the actual hero."""
import json
import os
import sys
from pathlib import Path

from restart import INTENT, process, request


def main():
    binary = str(Path(sys.argv[1]).resolve())
    dsn = os.environ["CAMPAIGN_TEST_DSN"]
    url = "/api/v1/profile/recruitment"
    battles = "/api/v1/campaign/battles"
    with process(binary, dsn):
        status, cookie, body = request("POST", "/api/v1/session/guest")
        assert status == 201 and cookie
        auth = {"token": cookie.split(";", 1)[0], "profile": json.loads(body)["id"]}
        status, _, first = request("POST", battles, key="earned-first", intent=INTENT, **auth)
        assert status == 200 and json.loads(first)["firstClear"]
        status, _, offer = request("GET", url, **auth)
        offer = json.loads(offer)
        assert status == 200 and offer["tickets"] == 1 and offer["newBp"] == 10000
        assert [(r["heroId"], r["bp"]) for r in offer["entries"]] == [
            ("avren", 4000), ("liora", 3500), ("veskar", 2500)]
        cmd = {**auth, "key": "earned-recruit", "recruitment_quote": offer["quote"],
               "intent": {"poolVersion": "shoal.v1", "mode": "draw"}}
        status, _, receipt = request("POST", url, **cmd)
        assert status == 200, receipt
        result = json.loads(receipt)
        assert result["tickets"] == 0 and result["outcome"] == "new"
        hero = result["heroId"]
    with process(binary, dsn):
        status, _, replay = request("POST", url, **cmd)
        assert status == 200 and replay == receipt
        status, _, first_again = request("POST", battles, key="earned-first", intent=INTENT, **auth)
        assert status == 200 and first_again == first
        status, _, roster = request("GET", "/api/v1/campaign", **auth)
        heroes = json.loads(roster)["heroes"]
        assert status == 200 and len(heroes) == 11 and {h["heroId"]: h["level"] for h in heroes}[hero] == 1
        status, _, second = request("POST", battles, key="second-clear",
                                     intent={**INTENT, "nodeId": "stage-1-2"}, **auth)
        assert status == 200 and json.loads(second)["firstClear"]
        upgrade = f"/api/v1/profile/heroes/{hero}/upgrade"
        status, _, raw = request("GET", upgrade, **auth)
        preview = json.loads(raw)
        assert status == 200 and preview["canAfford"]
        status, _, raw = request("POST", upgrade, key="raise-recruit",
                                  quote=preview["next"]["quote"], **auth)
        assert status == 200, raw
        status, _, raw = request("GET", upgrade, **auth)
        raised = json.loads(raw)
        assert status == 200 and raised["level"] == 2
        formation = [dict(p) for p in INTENT["formation"]]
        formation[0]["heroId"] = hero
        status, _, raw = request("POST", battles, key="play-recruit",
                                  intent={**INTENT, "formation": formation}, **auth)
        assert status == 200, raw
        fight = json.loads(raw)["battle"]
        assert fight["catalogVersion"] == "roster.v1-shoal.v1"
        fighter = next(f for f in fight["initialFighters"] if f["fighterId"] == f"a.{hero}")
        assert fighter["maxHp"] == raised["stats"]["hp"]
        status, _, raw = request("GET", url, **auth)
        assert status == 200 and json.loads(raw)["tickets"] == 1
    print(f"PASS earned recruitment real API restart: identical {len(receipt)} bytes; 11 heroes, upgraded recruit fought at L2")


if __name__ == "__main__":
    main()
