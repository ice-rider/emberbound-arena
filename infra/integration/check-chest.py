"""Check the real, same-origin native API after database migrations, no test routes."""
import http.client
import json
import sys
from http.cookies import SimpleCookie
from urllib.parse import urlparse


def run(url):
    endpoint = urlparse(url)
    assert endpoint.hostname in ("127.0.0.1", "localhost"), "disposable loopback only"
    connection = http.client.HTTPConnection(endpoint.hostname, endpoint.port, timeout=5)
    cookie = ""
    profile = None

    def request(method, path, body=None, key=None):
        headers = {"Cookie": cookie} if cookie else {}
        if profile:
            headers["X-Expected-Profile"] = profile
        if key:
            headers["Idempotency-Key"] = key
        data = None
        if body is not None:
            data = json.dumps(body)
            headers["Content-Type"] = "application/json"
        connection.request(method, path, data, headers)
        response = connection.getresponse()
        payload = json.loads(response.read())
        assert response.status in (200, 201), (path, response.status, payload)
        return payload, response.getheader("Set-Cookie")

    try:
        identity, issued = request("POST", "/api/v1/session/guest")
        profile = identity["id"]
        jar = SimpleCookie()
        jar.load(issued)
        cookie = "__Host-ember_guest=" + jar["__Host-ember_guest"].value
        chest = "/api/v1/profile/idle"
        before, _ = request("GET", chest)
        assert before["coinsPerHour"] == 120 and before["capSeconds"] == 36000, before
        request_body = {
            "nodeId": "stage-1-1",
            "formation": [{"slot": i, "heroId": name} for i, name in enumerate(
                ("orra", "vey", "iven", "saeli", "kirsa"), start=1)],
        }
        first, _ = request("POST", "/api/v1/campaign/battles", request_body, "chest-first")
        assert first["firstClear"] is True and first["coinsGranted"] == 40
        upgraded, _ = request("GET", chest)
        assert upgraded["coinsPerHour"] == 132, upgraded
        second, _ = request("POST", "/api/v1/campaign/battles", request_body, "chest-repeat")
        assert second["firstClear"] is False and second["coinsGranted"] == 0
        reward, _ = request("POST", chest + "/claim", key="chest-collect")
        replay, _ = request("POST", chest + "/claim", key="chest-collect")
        wallet, _ = request("GET", "/api/v1/profile/wallet")
        assert replay == reward
        assert int(wallet["coins"]) == 40 + int(reward["claimedCoins"]), wallet
        print("PASS guest -> 5v5 clear -> chest 120 to 132/h -> repeat -> idempotent claim -> wallet")
    finally:
        connection.close()


if __name__ == "__main__":
    run(sys.argv[1])

