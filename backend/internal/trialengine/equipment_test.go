package trialengine_test

import (
	"context"
	"os"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/campaign"
	"github.com/ice-rider/emberbound-arena/backend/internal/equipment"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialengine"
)

func TestShoalNativeFiveVersusFiveEquipment(t *testing.T) {
	file := func(p string) *os.File {
		t.Helper()
		f, e := os.Open("../../../content/" + p)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { _ = f.Close() })
		return f
	}
	base, e := trialcatalog.Load(file("catalog/v1/roster.json"))
	if e != nil {
		t.Fatal(e)
	}
	extended, _, e := base.WithRecruits(file("acquisition/v1/pool.json"))
	if e != nil {
		t.Fatal(e)
	}
	rules, e := equipment.ReadRules(file("equipment/v1/equipment.json"))
	if e != nil {
		t.Fatal(e)
	}
	sim := trialengine.Engine{Catalog: extended, Equipment: rules}
	owned := map[string]campaign.Owned{}
	in := trial.Input{BattleID: "b-00000000000000000000000000000001", Seed: "000000005ca1015b", EncounterID: "stage-1-1"}
	for i, id := range []string{"avren", "liora", "veskar", "vey", "orra"} {
		in.Attackers[i] = trial.Pick{Slot: i + 1, HeroID: id}
		owned[id] = campaign.Owned{Level: 6}
	}
	for i, id := range []string{"orra", "brannoc", "tovrin", "saeli", "drost"} {
		in.Defenders[i] = trial.Pick{Slot: i + 1, HeroID: id}
	}
	for id, gear := range map[string]string{"avren": "braced-loop", "liora": "cadence-reed", "veskar": "impact-spindle"} {
		owned[id] = campaign.Owned{Level: 6, Loadout: equipment.Loadout{Rank: 2, Revision: 3, Items: []equipment.Instance{{Slot: "grip", InstanceID: "owned-" + id, DefinitionID: gear, Version: equipment.Version}}}}
	}
	replay, snapshot, e := sim.Campaign(context.Background(), in, owned)
	if e != nil {
		t.Fatal(e)
	}
	if replay.CatalogVersion != trialcatalog.ExtendedVersion || len(replay.InitialFighters) != 10 || len(replay.Events) == 0 || snapshot.CatalogVersions[0] != replay.CatalogVersion {
		t.Fatal("not an extended native battle")
	}
	for _, f := range snapshot.Fighters {
		h, ok := extended.Hero(f.HeroID)
		if !ok {
			t.Fatal("unknown hero")
		}
		if f.Side == battle.Defender && f.Stats != battle.Stats(h.BaseStats) {
			t.Fatal("enemy changed")
		}
		if f.Signature != battle.Signature(h.Signature) {
			t.Fatal("signature changed")
		}
	}
	delete(owned, "avren")
	if _, _, e = sim.Campaign(context.Background(), in, owned); e == nil {
		t.Fatal("accepted unowned recruit")
	}
}
