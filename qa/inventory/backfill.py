"""Apply historical v6 -> v7 twice on a fresh isolated database and compare with equipment.v1."""
import json
import os
from pathlib import Path
import subprocess

root = Path(__file__).resolve().parents[2]
dsn = os.environ["INVENTORY_TEST_DSN"]
def psql(*args):
    return subprocess.check_output(["psql","-XAt","-v","ON_ERROR_STOP=1",dsn,*args],text=True).strip()
def query(stmt):
    return psql("-c",stmt)
for f in sorted((root/"backend/migrations").glob("*.sql")):
    if int(f.name[:4]) < 7:
        psql("-f",str(f))
rules=json.loads((root/"content/equipment/v1/equipment.json").read_text())
person=query("INSERT INTO guest_profiles DEFAULT VALUES RETURNING id;").splitlines()[0]
second=query("INSERT INTO guest_profiles DEFAULT VALUES RETURNING id;").splitlines()[0]
query(f"""INSERT INTO guest_campaign_clears SELECT '{person}', 'campaign.v1','stage-'||c||'-'||n,now() FROM generate_series(1,2) c,generate_series(1,6) n;
 INSERT INTO guest_campaign_clears VALUES('{second}','campaign.v2','stage-1-6',now());""")
migration=str(root/"backend/migrations/0007_equipment.sql")
def state():
    return query(f"SELECT definition_id||':'||source_node||':'||instance_id FROM guest_equipment_instances WHERE profile_id='{person}' ORDER BY definition_id")
psql("-f",migration)
first=state()
assert sorted((i["id"],i["nodeId"]) for i in rules["items"]) == [tuple(s.split(":")[:2]) for s in first.splitlines()]
assert query(f"SELECT count(*) FROM guest_starter_copy_choices WHERE profile_id='{person}' AND chosen_hero IS NULL")=="1"
assert query(f"SELECT count(*) FROM guest_starter_copy_choices WHERE profile_id='{second}'")=="0"
assert query(f"SELECT count(*) FROM guest_equipment_instances WHERE profile_id='{second}'")=="0"
psql("-f",migration)
assert state()==first
print("PASS backfill: 10 authentic contract rewards for 12 historical v1 clears; no v2 grants, same instance IDs after migration rerun.")
