package campaignpg_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/api"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/campaign"
	"github.com/ice-rider/emberbound-arena/backend/internal/inventory"
	"github.com/ice-rider/emberbound-arena/backend/internal/inventorypg"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledgerpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
)

func equipRig(t *testing.T) rig {
	t.Helper()
	r := setup(t, nil)
	root := os.Getenv("CAMPAIGN_TEST_CONTENT")
	if root == "" {
		root = "../../../content"
	}
	load := func(path string) *os.File {
		f, e := os.Open(filepath.Join(root, path))
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { _ = f.Close() })
		return f
	}
	rules, e := inventory.Parse(load("equipment/v1/equipment.json"))
	if e != nil {
		t.Fatal(e)
	}
	heroes, e := trialcatalog.Load(load("catalog/v1/roster.json"))
	if e != nil {
		t.Fatal(e)
	}
	s := inventory.Service{Auth: r.auth, Reader: inventorypg.Reader{DB: r.db}, Rules: rules, Role: func(id string) string { h, _ := heroes.Hero(id); return h.Role }, Commands: ledger.Service[inventory.Work]{Auth: r.auth, Store: ledgerpg.New(r.db, inventorypg.Bind)}}
	mux := http.NewServeMux()
	api.InventoryRoutes(s)(mux)
	api.CampaignRoutes(r.svc)(mux)
	r.http = mux
	return r
}
func privateSnapshot(t *testing.T, r rig, owner, battleID string) campaign.Snapshot {
	t.Helper()
	var raw []byte
	if e := r.db.QueryRow("SELECT snapshot FROM guest_campaign_battles WHERE profile_id=$1 AND battle_id=$2", owner, battleID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var v campaign.Snapshot
	if e := json.Unmarshal(raw, &v); e != nil {
		t.Fatal(e)
	}
	if v.BattleID != battleID || v.Seed == "" || len(v.Fighters) != 10 {
		t.Fatal("not a full immutable private input")
	}
	return v
}

func TestEquipmentSwapChangesNewBattleOnly(t *testing.T) {
	r := equipRig(t)
	owner, a := r.user(t)
	_, b := r.user(t)
	req := marshal(t, intent("stage-1-1", winning))
	// Earn both physical instances via first clear rather than inserting fixtures.
	for _, n := range []string{"stage-1-1", "stage-1-2"} {
		v := decode(t, r.call(t, 200, a, n, commands, marshal(t, intent(n, winning))))
		if !v.FirstClear {
			t.Fatalf("didn't earn %s", n)
		}
	}
	var bag inventory.View
	if e := json.Unmarshal(r.call(t, 200, a, "", api.InventoryPath, ""), &bag); e != nil {
		t.Fatal(e)
	}
	ids := map[string]string{}
	for _, it := range bag.Items {
		ids[it.DefinitionID] = it.InstanceID
	}
	set := func(token, key, item string, rev int64, want int) {
		id := ids[item]
		if id == "" {
			t.Fatalf("%s not earned", item)
		}
		r.call(t, want, token, key, api.InventoryPath+"/equip", marshal(t, inventory.Change{Hero: "vey", Slot: "grip", Revision: rev, Instance: &id}))
	}
	set(b, "foreign", "cadence-reed", 0, 404)
	set(a, "equip-a", "cadence-reed", 0, 200)
	old := r.call(t, 200, a, "battle-before", commands, req)
	first := decode(t, old)
	set(a, "equip-b", "impact-spindle", 1, 200)
	r.call(t, 400, a, "inject", commands, req[:len(req)-1]+",\"attack\":99999}")
	fresh := r.call(t, 200, a, "battle-after", commands, req)
	second := decode(t, fresh)
	// Independently verify real inputs and real native event damage. No stats sent by client.
	for _, v := range []struct {
		res                        campaign.Result
		rank                       int
		rev                        int64
		item                       string
		atk, interval, firstDamage int
	}{{first, 0, 1, "cadence-reed", 90, 18, 58}, {second, 0, 2, "impact-spindle", 116, 25, 74}} {
		snap := privateSnapshot(t, r, owner, v.res.Battle.BattleID)
		load := snap.Attackers["vey"].Loadout
		if len(load.Items) != 1 || load.Items[0].DefinitionID != v.item || load.Items[0].InstanceID != ids[v.item] || load.Revision != v.rev || load.Rank != v.rank || snap.EquipmentVersion != "equipment.v1" {
			t.Fatal("wrong owner/revision/definition frozen")
		}
		vals := map[string]battle.SkillLoadout{}
		for _, f := range snap.Fighters {
			vals[f.ID] = f
		}
		h := vals["a.vey"]
		if h.Stats.Attack != v.atk || h.Stats.IntervalTicks != v.interval || h.Stats.HP != 890 || h.Slot != 2 || h.Signature.ID == "" {
			t.Fatalf("gear not used: %+v", h)
		}
		found := false
		for _, ev := range v.res.Battle.Events {
			if ev.Actor == "a.vey" && ev.Skill == "basic" && ev.Kind == "damage" {
				want := 100 * v.atk / (100 + vals[ev.Target].Stats.Defense)
				if ev.Amount != want || ev.Amount != v.firstDamage || ev.Target != "d.drost" {
					t.Fatalf("first hit %d, want %d", ev.Amount, want)
				}
				t.Logf("%s: attack %d / %d ticks, first damage %d on %s", v.item, v.atk, v.interval, ev.Amount, ev.Target)
				found = true
				break
			}
		}
		if !found {
			t.Fatal("no real damage")
		}
	}
	for _, raw := range [][]byte{old, fresh} {
		for _, secret := range []string{"\"Seed\"", "\"seed\"", "instanceId", "cadence-reed", "impact-spindle"} {
			if bytes.Contains(raw, []byte(secret)) {
				t.Fatalf("private input %s leaked", secret)
			}
		}
	}
	// New service and new DB connection: retry returns archived bytes, not a resimulation with new loadout.
	_ = r.db.Close()
	r = equipRig(t)
	if retry := r.call(t, 200, a, "battle-before", commands, req); !bytes.Equal(old, retry) {
		t.Fatal("old public replay changed across swap/restart")
	}
	// Model a pre-equipment archive by clearing only its nullable private snapshot.
	if _, e := r.db.Exec("UPDATE guest_campaign_battles SET snapshot=NULL WHERE profile_id=$1 AND battle_id=$2", owner, first.Battle.BattleID); e != nil {
		t.Fatal(e)
	}
	if retry := r.call(t, 200, a, "battle-before", commands, req); !bytes.Equal(old, retry) {
		t.Fatal("legacy result was recomputed")
	}
}
