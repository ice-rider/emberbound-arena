package inventory

import (
	"github.com/ice-rider/emberbound-arena/backend/internal/equipment"
	"os"
	"testing"
)

// The quote is a typed precondition: personal copies, level or revision changes invalidate it even if the player can still afford the recipe.
func TestAscensionOfferUsesPersonalState(t *testing.T) {
	f, e := os.Open("../../../content/equipment/v1/equipment.json")
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = f.Close() }()
	rules, e := Parse(f)
	if e != nil {
		t.Fatal(e)
	}
	s := Service{Rules: rules}
	view := View{Heroes: []Hero{{ID: "vey", Level: 6, Copies: 2, Loadout: equipment.Loadout{Rank: 1, Revision: 3}}}}
	s.offers(&view)
	hero := &view.Heroes[0]
	initial := hero.Next
	if !initial.CanConfirm || initial.ToRank != 2 || initial.Cost != 2 || initial.Remaining == nil || *initial.Remaining != 0 {
		t.Fatal(initial)
	}
	for _, change := range []func(*Hero){func(h *Hero) { h.Copies++ }, func(h *Hero) { h.Level++ }, func(h *Hero) { h.Revision++ }} {
		old := hero.Next.Quote
		change(hero)
		s.offers(&view)
		if hero.Next.Quote == old {
			t.Fatal("stale quote survived a change")
		}
	}
	hero.Copies = 1
	s.offers(&view)
	if hero.Next.CanConfirm || hero.Next.Remaining != nil {
		t.Fatal("cross-hero or fractional fallback not allowed")
	}
	hero.Rank = 2
	s.offers(&view)
	if hero.Next != nil {
		t.Fatal("rank cap advertised a recipe")
	}
}
