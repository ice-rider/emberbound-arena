"""Small observers for the real, isolated QA database. No SQL grants or state writes."""
import contextlib
import json
from pathlib import Path
import subprocess
import sys
import time
import uuid

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "qa/campaign"))
import restart

TABLES = (
    "guest_heroes", "guest_campaign_clears", "guest_campaign_battles", "guest_idle_cursors",
    "resource_commands", "resource_lines", "resource_wallets", "guest_equipment_instances",
    "guest_equipped_items", "guest_ticket_grants", "guest_recruitment", "guest_hero_copies",
    "guest_starter_copy_choices", "guest_practice_state", "guest_practice_slots", "guest_practice_battles",
)


def rows(dsn, statement):
    raw = subprocess.check_output(
        ["psql", "-XAt", "--no-psqlrc", "-v", "ON_ERROR_STOP=1", dsn, "-c", statement], text=True)
    return raw.strip()


def state(dsn, owner):
    # Capture every touched table, including private receipts and both immutable archives.
    owner = uuid.UUID(owner)
    parts = [f"SELECT '{table}', md5(COALESCE(string_agg(to_jsonb(t)::text, '|' ORDER BY to_jsonb(t)::text), ''))"
             f" FROM {table} t WHERE profile_id='{owner}'" for table in TABLES]
    return rows(dsn, " UNION ALL ".join(parts))


class Player:
    def __init__(self):
        code, cookie, body = restart.request("POST", "/api/v1/session/guest")
        assert code == 201 and cookie, code
        self.owner = str(uuid.UUID(json.loads(body)["id"]))
        self.cookie = cookie.split(";", 1)[0]

    def call(self, path, *, key=None, intent=None, status=200, **headers):
        code, _, data = restart.request("POST" if key else "GET", path, key=key, intent=intent,
                                       token=self.cookie, profile=headers.pop("profile", self.owner), **headers)
        assert code == status, (path, key, code, status, data[:240])
        return data

    def get(self, path):
        return json.loads(self.call(path))


class Journal:
    def __init__(self, dsn, a, b):
        self.dsn, self.a, self.b = dsn, a, b
        self.commands = []
        self.rejections = 0

    def command(self, path, key, intent=None, **headers):
        args = dict(key=key, intent=intent, **headers)
        # Another session with a stale expected owner must not get even the original receipt.
        self.reject(path, key, intent, 409, "profile_changed", player=self.b, profile=self.a.owner, **headers)
        receipt = self.a.call(path, **args)
        before = state(self.dsn, self.a.owner)
        assert self.a.call(path, **args) == receipt, key
        assert state(self.dsn, self.a.owner) == before, f"retry mutated state: {key}"
        # Same key with a different valid intent is a conflict, not a second transaction.
        self.reject("/api/v1/campaign/battles", key, {**restart.INTENT, "nodeId":"stage-2-6"},
                    409, "idempotency_conflict")
        self.commands.append((path, args, receipt))
        return json.loads(receipt)

    def reject(self, path, key, intent, status, error, *, player=None, **headers):
        before = [state(self.dsn, p.owner) for p in (self.a, self.b)]
        body = (player or self.a).call(path, key=key, intent=intent, status=status, **headers)
        assert json.loads(body)["error"]["code"] == error, (path, body[:220])
        assert before == [state(self.dsn, p.owner) for p in (self.a, self.b)], f"rejection mutated state: {key}"
        self.rejections += 1

    def replay_all(self):
        for path, args, receipt in self.commands:
            assert self.a.call(path, **args) == receipt, args["key"]
        return sum(len(receipt) for _, _, receipt in self.commands)


class Report:
    def __init__(self):
        self.started = self.now()
        self.steps = []
        self.evidence = {}

    @staticmethod
    def now():
        return time.time_ns() // 1_000_000

    @contextlib.contextmanager
    def step(self, name):
        s = {"name": name, "start": self.now(), "status": "broken"}
        self.steps.append(s)
        try:
            yield
        except AssertionError:
            s["status"] = "failed"
            raise
        else:
            s["status"] = "passed"
        finally:
            s["stop"] = self.now()

    def save(self, status, detail=""):
        out = ROOT / "qa/out/collection-audit-allure-results"
        out.mkdir(parents=True, exist_ok=True)
        uid = str(uuid.uuid4())
        att = uid + "-ledger.json"
        (out / att).write_text(json.dumps(self.evidence, indent=2) + "\n")
        result = {"uuid": uid, "historyId": "collection-economy-audit-v1",
                  "name": "First clears → recruit → earned equipment → new formation → real 5×5",
                  "fullName": "collection.connected_f2p_audit", "stage": "finished",
                  "labels": [{"name": "suite", "value": "Collection economy / real Go + PostgreSQL"}],
                  "status": status, "start": self.started, "stop": self.now(), "steps": self.steps,
                  "attachments": [{"name":"Independent ledger reconciliation", "source":att, "type":"application/json"}]}
        if detail:
            result["statusDetails"] = {"message": detail.splitlines()[-1], "trace": detail}
        (out / (uid+"-result.json")).write_text(json.dumps(result))
