package recruitment

import (
	"errors"
	"testing"
)

var rules = Rules{Weights: []Weight{{"avren", 4000}, {"liora", 3500}, {"veskar", 2500}}, DrawCost: 1, ChoiceCost: 3, PityAfterDuplicates: 2, PityChoiceCost: 1}

func TestWeightsAndGuarantee(t *testing.T) {
	s := Snapshot{Tickets: 9, Owned: map[string]bool{}, Copies: map[string]int64{}}
	o := rules.offer(s)
	counts := map[string]int{}
	for n := 0; n < 10000; n++ {
		r, e := resolve(o, Intent{Mode: "draw"}, func() (int, error) { return n, nil })
		if e != nil || r.Outcome != "new" || r.Tickets != 8 {
			t.Fatal(n, e, r)
		}
		counts[r.HeroID]++
	}
	for _, w := range rules.Weights {
		if counts[w.HeroID] != w.BP {
			t.Fatal(counts)
		}
	}
	s.Owned["avren"] = true
	s.Misses = 1
	o = rules.offer(s)
	dup, e := resolve(o, Intent{Mode: "draw"}, func() (int, error) { return 0, nil })
	if e != nil || dup.Grant.Kind != "hero_copy" || dup.MissesAfter != 2 {
		t.Fatal(dup, e)
	}
	forbidden := func() (int, error) { t.Fatal("unexpected entropy"); return 0, nil }
	s.Misses = 2
	o = rules.offer(s)
	if !o.ChoiceRequired || o.NewBP != 6000 {
		t.Fatal(o)
	}
	if _, e = resolve(o, Intent{Mode: "draw"}, forbidden); !errors.Is(e, ErrChoice) {
		t.Fatal(e)
	}
	chosen, e := resolve(o, Intent{Mode: "choose", HeroID: "liora"}, forbidden)
	if e != nil || chosen.TicketsSpent != 1 || chosen.MissesAfter != 0 {
		t.Fatal(chosen, e)
	}
	s.Misses = 0
	s.Owned["liora"] = true
	s.Owned["veskar"] = true
	o = rules.offer(s)
	full, e := resolve(o, Intent{Mode: "draw"}, func() (int, error) { return 9999, nil })
	if e != nil || full.MissesAfter != 0 || full.HeroID != "veskar" || len(o.Selectable) != 0 {
		t.Fatal(full, o, e)
	}
	if _, e = resolve(o, Intent{Mode: "choose", HeroID: "avren"}, forbidden); !errors.Is(e, ErrTarget) {
		t.Fatal(e)
	}
	s.Owned["veskar"] = false
	o = rules.offer(s)
	chosen, e = resolve(o, Intent{Mode: "choose", HeroID: "veskar"}, forbidden)
	if e != nil || chosen.TicketsSpent != 3 {
		t.Fatal(chosen, e)
	}
	s.Tickets = 2
	if _, e = resolve(rules.offer(s), Intent{Mode: "choose", HeroID: "veskar"}, forbidden); !errors.Is(e, ErrTickets) {
		t.Fatal(e)
	}
}
