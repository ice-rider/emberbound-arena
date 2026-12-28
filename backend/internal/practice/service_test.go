package practice

import (
	"errors"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/campaign"
	"github.com/ice-rider/emberbound-arena/backend/internal/equipment"
)

func TestPreviewUsesOnlyPermanentPeakAndNeverMutatesOwned(t *testing.T) {
	s := Service{Project: func(_ string, h campaign.Owned) (battle.Stats, error) {
		return battle.Stats{HP: h.Level*100 + h.Loadout.Rank}, nil
	}}
	st := State{Owned: map[string]campaign.Owned{"a": {Level: 2, Loadout: equipment.Loadout{Rank: 1}}, "b": {Level: 6}, "z": {Level: 3}}}
	base, _, err := s.preview(st)
	if err != nil {
		t.Fatal(err)
	}
	st.Slots = [2]string{"a", "z"}
	st.Revision = 1
	active, team, err := s.preview(st)
	if err != nil {
		t.Fatal(err)
	}
	if team["a"].Level != 6 || team["z"].Level != 6 || team["a"].Loadout.Rank != 1 || st.Owned["a"].Level != 2 || active.Heroes[0].Stats.HP != 601 {
		t.Fatalf("bad preview: %+v", active)
	}
	st.Slots = [2]string{}
	st.Revision = 2
	reset, _, _ := s.preview(st)
	if reset.Heroes[0] != base.Heroes[0] || reset.Quote == base.Quote {
		t.Fatal("ABA or permanent data drift")
	}
	again, _, _ := s.preview(st)
	if again.Quote != reset.Quote {
		t.Fatal("unstable quote")
	}
	altered := st.Owned["a"]
	altered.Loadout.Revision++
	st.Owned["a"] = altered
	different, _, _ := s.preview(st)
	if different.Quote == again.Quote {
		t.Fatal("gear revision missing")
	}
	s.Project = func(string, campaign.Owned) (battle.Stats, error) { return battle.Stats{}, errors.New("bad gear") }
	if _, _, e := s.preview(st); e == nil {
		t.Fatal("do not silently omit invalid gear")
	}
}
