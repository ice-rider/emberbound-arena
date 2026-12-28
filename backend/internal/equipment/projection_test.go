package equipment

import (
	"bytes"
	"os"
	"slices"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
)

func rules(t *testing.T) Rules {
	t.Helper()
	f, err := os.Open("../../../content/equipment/v1/equipment.json")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	r, err := ReadRules(f)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func pick(slot, id string) Instance {
	return Instance{Slot: slot, InstanceID: "owned:" + id, DefinitionID: id, Version: Version}
}
func vey() battle.Stats {
	return battle.Stats{HP: 890, Attack: 100, Defense: 38, Resistance: 38, IntervalTicks: 22, RangeBands: 3}
}
func TestGoldenLoadouts(t *testing.T) {
	r := rules(t)
	reed, spindle := pick("grip", "cadence-reed"), pick("grip", "impact-spindle")
	for _, row := range []struct {
		name  string
		level int
		items []Instance
		want  battle.Stats
	}{
		{"none", 1, nil, vey()},
		{"reed", 1, []Instance{reed}, battle.Stats{HP: 890, Attack: 90, Defense: 38, Resistance: 38, IntervalTicks: 18, RangeBands: 3}},
		{"spindle", 1, []Instance{spindle}, battle.Stats{HP: 890, Attack: 116, Defense: 38, Resistance: 38, IntervalTicks: 25, RangeBands: 3}},
		{"level-first-sum-then-cap", 2, []Instance{reed, pick("stride", "hollow-last"), pick("mantle", "chalk-mantle")}, battle.Stats{HP: 863, Attack: 96, Defense: 50, Resistance: 34, IntervalTicks: 18, RangeBands: 3}},
	} {
		t.Run(row.name, func(t *testing.T) {
			for range 2 {
				got, e := r.Project(vey(), "finisher", row.level, Loadout{Items: row.items})
				if e != nil || got != row.want {
					t.Fatalf("got %+v (%v), want %+v", got, e, row.want)
				}
				slices.Reverse(row.items)
			}
		})
	}
}
func TestClosedWorld(t *testing.T) {
	r := rules(t)
	invalidVersion := pick("grip", "cadence-reed")
	invalidVersion.Version = "equipment.v2"
	for _, v := range []struct {
		role  string
		level int
		gear  Loadout
	}{
		{"unknown", 1, Loadout{}}, {"finisher", 0, Loadout{}}, {"finisher", 1, Loadout{Rank: 2}}, {"finisher", 1, Loadout{Revision: -1}}, {"finisher", 10, Loadout{Rank: 3}},
		{"anchor", 1, Loadout{Items: []Instance{pick("grip", "cadence-reed")}}}, {"finisher", 1, Loadout{Items: []Instance{pick("other", "cadence-reed")}}},
		{"finisher", 1, Loadout{Items: []Instance{pick("grip", "unknown")}}}, {"finisher", 1, Loadout{Items: []Instance{invalidVersion}}},
		{"finisher", 1, Loadout{Items: []Instance{pick("grip", "cadence-reed"), pick("grip", "impact-spindle")}}},
		{"finisher", 6, Loadout{Rank: 1, Items: []Instance{pick("seal", "split-imprint")}}},
	} {
		if _, e := r.Project(vey(), v.role, v.level, v.gear); e == nil {
			t.Errorf("accepted %+v", v)
		}
	}
	for role, id := range map[string]string{"row-warden": "braced-loop", "rear-mender": "cadence-reed", "line-breaker": "impact-spindle"} {
		if _, e := r.Project(vey(), role, 6, Loadout{Items: []Instance{pick("grip", id)}}); e != nil {
			t.Error(e)
		}
	}
	if _, e := ReadRules(bytes.NewReader([]byte("{}"))); e == nil {
		t.Error("accepted a different catalog")
	}
}
