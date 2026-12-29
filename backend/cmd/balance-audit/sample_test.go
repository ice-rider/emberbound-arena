package main

import (
	"slices"
	"strings"
	"testing"
)

func unordered(t team) string { s := t; slices.Sort(s[:]); return strings.Join(s[:], "/") }

func TestDesignIsBalancedBeforeLookingAtOutcomes(t *testing.T) {
	pairs := map[[2]string]bool{}
	seeds := map[string]bool{}
	cells := map[string]int{}
	type slots [2][5]int
	counts := map[string]slots{}
	for _, f := range fixtures() {
		comps := [2]string{unordered(f.A), unordered(f.D)}
		slices.Sort(comps[:])
		if pairs[comps] || seeds[f.Seed] {
			t.Fatalf("%s repeats a composition pair or seed", f.ID)
		}
		pairs[comps], seeds[f.Seed] = true, true
		cells[f.AStyle+":"+f.DStyle]++
		for side, team := range []team{f.A, f.D} {
			var picked = map[string]bool{}
			for slot, h := range team {
				if picked[h] {
					t.Fatalf("%s duplicate %s", f.ID, h)
				}
				picked[h] = true
				c := counts[h]
				c[side][slot]++
				counts[h] = c
			}
		}
	}
	if len(pairs) != 400 || len(cells) != 16 || len(counts) != 20 {
		t.Fatalf("unexpected design %d/%d/%d", len(pairs), len(cells), len(counts))
	}
	for k, n := range cells {
		if n != 25 {
			t.Errorf("%s: %d", k, n)
		}
	}
	for h, x := range counts {
		for side, v := range x {
			if v != [5]int{20, 20, 20, 20, 20} {
				t.Errorf("%s side %d: %v", h, side, v)
			}
		}
	}
}

func TestRecordedMirrorWitnessUsesRealDeclarations(t *testing.T) {
	engine, e := load("../../../content")
	if e != nil {
		t.Fatal(e)
	}
	f := fixtures()[0]
	r, first, e := simulate(engine, "mirror-proof", f.Seed, f.A, f.A)
	if e != nil {
		t.Fatal(e)
	}
	_, again, e := simulate(engine, "mirror-proof", f.Seed, f.A, f.A)
	if e != nil || first != again {
		t.Fatalf("nonreproducible %v", e)
	}
	div := firstDivergence(r, r)
	if div == nil || div.Tick != 12 || div.Actor != "a.brannoc" || div.Original.Kind != "move" || div.Reflected.Kind != "cast" || div.Reflected.Targets != "d.brannoc" {
		t.Fatalf("v2 mirror witness changed: %+v; inspect the rules version.", div)
	}
}
