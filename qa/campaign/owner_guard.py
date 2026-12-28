"""Public HTTP regression for a pending command in tab A after tab B rotates the cookie."""
import json
import os
from pathlib import Path
import subprocess
import sys
import uuid

from restart import INTENT, process, request


def snapshot(dsn, profile):
    # Input is the server-issued UUID, verified before use in this isolated test DB.
    owner = str(uuid.UUID(profile))
    query = f"""SELECT jsonb_build_object(
      'balance',(SELECT balance FROM resource_wallets WHERE profile_id='{owner}' AND currency='coins'),
      'level',(SELECT level FROM guest_heroes WHERE profile_id='{owner}' AND hero_id='vey'),
      'commands',(SELECT count(*) FROM resource_commands WHERE profile_id='{owner}'),
      'lines',(SELECT count(*) FROM resource_lines WHERE profile_id='{owner}'),
      'clears',(SELECT count(*) FROM guest_campaign_clears WHERE profile_id='{owner}'),
      'battles',(SELECT count(*) FROM guest_campaign_battles WHERE profile_id='{owner}'),
      'cursor',(SELECT to_jsonb(c) FROM guest_idle_cursors c WHERE profile_id='{owner}')
    )"""
    return json.loads(subprocess.check_output(
        ["psql", "-X", "-qAt", "-v", "ON_ERROR_STOP=1", dsn, "-c", query],
        text=True,
    ))


def enter():
    status, cookie, body = request("POST", "/api/v1/session/guest")
    assert status == 201 and cookie
    return json.loads(body)["id"], cookie.split(";", 1)[0]


def check_error(result, status, code):
    assert result[0] == status and json.loads(result[2]) == {"error": {"code": code}}, result


def main():
    binary = str(Path(sys.argv[1]).resolve())
    dsn = os.environ["CAMPAIGN_TEST_DSN"]
    battle = "/api/v1/campaign/battles"
    upgrade = "/api/v1/profile/heroes/vey/upgrade"
    idle = "/api/v1/profile/idle/claim"
    with process(binary, dsn):
        a, token_a = enter()
        b, token_b = enter()
        for profile, token in ((a, token_a), (b, token_b)):
            for stage in (1, 2):
                result = request("POST", battle, token=token, profile=profile,
                                 key=f"clear-{stage}", intent={**INTENT, "nodeId": f"stage-1-{stage}"})
                assert result[0] == 200 and json.loads(result[2])["firstClear"]
        assert snapshot(dsn, b)["balance"] == 88
        status, _, raw = request("GET", upgrade, token=token_a, profile=a)
        assert status == 200
        offer = json.loads(raw)["next"]["quote"]
        intents = (
            (battle, dict(key="tab-a-battle", intent=INTENT)),
            (idle, dict(key="tab-a-chest")),
            (upgrade, dict(key="tab-a-upgrade", quote=offer)),
        )
        before_a, before_b = snapshot(dsn, a), snapshot(dsn, b)
        for path, args in intents:
            check_error(request("POST", path, token=token_b, profile=a, **args), 409, "profile_changed")
            check_error(request("POST", path, token=token_b, **args), 400, "invalid_request")
            check_error(request("POST", path, token=token_b, profile="malformed", **args), 400, "invalid_request")
            check_error(request("POST", path, profile=a, **args), 401, "unauthenticated")
        for path in ("/api/v1/profile", "/api/v1/profile/inventory", "/api/v1/profile/wallet",
                     "/api/v1/campaign", "/api/v1/profile/idle", upgrade):
            check_error(request("GET", path, token=token_b, profile=a), 409, "profile_changed")
        assert snapshot(dsn, a) == before_a and snapshot(dsn, b) == before_b
        receipts = []
        for path, args in intents:
            response = request("POST", path, token=token_a, profile=a, **args)
            assert response[0] == 200, response
            receipts.append(response[2])
    with process(binary, dsn):
        for (path, args), receipt in zip(intents, receipts):
            check_error(request("POST", path, token=token_b, profile=a, **args), 409, "profile_changed")
            response = request("POST", path, token=token_a, profile=a, **args)
            assert response[0] == 200 and response[2] == receipt
        assert snapshot(dsn, b) == before_b
        # Session entry itself deliberately remains unbound, allowing explicit identity recovery.
        status, _, body = request("POST", "/api/v1/session/guest", token=token_b, profile=a)
        assert status == 200 and json.loads(body)["id"] == b
    print("PASS A expected + B cookie: all 3 mutations rejected before receipt/write; "
          "6 reads rejected; missing/malformed 400, unauthenticated 401; "
          "A same-owner byte-identical replay after restart, B SQL snapshot unchanged")


if __name__ == "__main__":
    main()
