"""Public journey only: play twice, spend earned coins and replay the first encounter."""
import json
import os
from pathlib import Path
import sys
from restart import INTENT, process, request


def main():
    binary = str(Path(sys.argv[1]).resolve())
    dsn = os.environ["CAMPAIGN_TEST_DSN"]
    url = "/api/v1/profile/heroes/vey/upgrade"
    battles = "/api/v1/campaign/battles"
    with process(binary, dsn):
        status, cookie, profile_json = request("POST", "/api/v1/session/guest")
        profile = json.loads(profile_json)["id"]
        assert status == 201 and cookie
        token = cookie.split(";", 1)[0]

        def play(node, key):
            status, _, receipt = request("POST", battles, token=token, key=key,
                                        intent={**INTENT, "nodeId": node}, profile=profile)
            assert status == 200
            return json.loads(receipt)

        def amount(hit):
            return next(e["amount"] for e in hit["events"] if e["kind"] == "damage"
                        and e["actor"] == "a.vey" and e["skill"] == "basic")

        first = play("stage-1-1", "first")
        second = play("stage-1-2", "second")
        assert first["firstClear"] and second["firstClear"]
        assert first["coinsGranted"] + second["coinsGranted"] == 88
        status, _, raw = request("GET", url, token=token)
        state = json.loads(raw)
        assert status == 200 and state["coins"] == "88" and state["next"]["cost"] == "45"
        command = dict(token=token, key="upgrade-vey-once", quote=state["next"]["quote"], profile=profile)
        status, _, receipt = request("POST", url, **command)
        after = json.loads(receipt)
        assert status == 200 and after["level"] == 2 and after["coins"] == "43"
        assert state["next"]["stats"] == after["stats"]
    with process(binary, dsn):
        status, _, replay = request("POST", url, **command)
        assert status == 200 and receipt == replay
        last = play("stage-1-1", "revisit")
        warrior = next(h for h in last["battle"]["initialFighters"] if h["fighterId"] == "a.vey")
        assert warrior["maxHp"] == 970 and not last["firstClear"] and last["coinsGranted"] == 0
        low, high = map(amount, (first["battle"], last["battle"]))
        assert high > low, (low, high)
    print(f"PASS two campaign clears (+40/+48), upgrade (-45), restart, "
          f"970 HP in battle, first Vey hit {low} -> {high}, remaining 43 coins")


if __name__ == "__main__":
    main()
