"""Public HTTP test: close the API process, start a new one and replay the same command."""
import contextlib
import http.client
import json
import os
from pathlib import Path
import subprocess
import sys
import time

ROOT = Path(__file__).resolve().parents[2]
PORT = 4198
INTENT = {"nodeId": "stage-1-1", "formation": [
    {"slot": i, "heroId": hero}
    for i, hero in enumerate(("orra", "vey", "iven", "saeli", "kirsa"), 1)
]}


def request(method, path, *, token=None, key=None, intent=None, quote=None, profile=None, recruitment_quote=None, practice_quote=None):
    connection = http.client.HTTPConnection("127.0.0.1", PORT, timeout=5)
    headers = {"Content-Type": "application/json"}
    if profile:
        headers["X-Expected-Profile"] = profile
    if practice_quote:
        headers["X-Practice-Quote"] = practice_quote
    if recruitment_quote:
        headers["X-Recruitment-Quote"] = recruitment_quote
    if quote:
        headers["X-Upgrade-Quote"] = quote
    if token:
        headers["Cookie"] = token
    if key:
        headers["Idempotency-Key"] = key
    try:
        connection.request(method, path, json.dumps(intent) if intent else None, headers)
        response = connection.getresponse()
        return response.status, response.getheader("Set-Cookie"), response.read()
    finally:
        connection.close()


@contextlib.contextmanager
def process(binary, dsn):
    with subprocess.Popen([binary], cwd=ROOT, env={
        **os.environ,
        "HTTP_ADDR": f"127.0.0.1:{PORT}",
        "DATABASE_URL": dsn,
        "BATTLE_CATALOG_PATH": str(ROOT / "content/catalog/v1/roster.json"),
        "CAMPAIGN_CATALOG_PATH": str(ROOT / "content/campaign/v1/campaign.json"),
    }) as proc:
        try:
            for _ in range(100):
                if proc.poll() is not None:
                    raise RuntimeError("API exited before readiness")
                try:
                    if request("GET", "/readyz")[0] == 200:
                        break
                except OSError:
                    pass
                time.sleep(0.05)
            else:
                raise RuntimeError("API did not become ready")
            yield
        finally:
            proc.terminate()
            proc.wait(timeout=8)


def main():
    binary, dsn = str(Path(sys.argv[1]).resolve()), os.environ["CAMPAIGN_TEST_DSN"]
    url = "/api/v1/campaign/battles"
    with process(binary, dsn):
        status, cookie, profile_json = request("POST", "/api/v1/session/guest")
        profile = json.loads(profile_json)["id"]
        assert status == 201 and cookie
        token = cookie.split(";", 1)[0]
        status, _, first = request("POST", url, token=token, key="smoke-first", intent=INTENT, profile=profile)
        data = json.loads(first)
        assert status == 200 and data["firstClear"] and data["coinsGranted"] == 40
        assert data["battle"]["outcome"] == "attacker_win" and len(data["battle"]["initialFighters"]) == 10
    with process(binary, dsn):
        status, _, retry = request("POST", url, token=token, key="smoke-first", intent=INTENT, profile=profile)
        assert status == 200 and first == retry
        status, _, money = request("GET", "/api/v1/profile/wallet", token=token)
        assert status == 200 and json.loads(money) == {"coins": "40"}
    print(f"PASS real process restart: {len(first)} identical bytes, 10 fighters, wallet 40 coins")


if __name__ == "__main__":
    main()
