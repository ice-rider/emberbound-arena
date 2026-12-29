package main

import (
	"fmt"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
)

// Each library has 5 authored heroes. Names below describe the dominant
// mechanic, not a new game role or an assertion of equal combat strength.
var styles = [4]string{"guard", "sustain", "strike", "pressure"}
var pools = [4][5]string{
	{"orra", "brannoc", "avren", "vorren", "tesra"},
	{"iven", "saeli", "liora", "mavira", "drost"},
	{"vey", "neme", "elun", "lumea", "terrik"},
	{"tovrin", "kirsa", "veskar", "ossin", "radek"},
}

type team [5]string

func (t team) picks() [5]trial.Pick {
	var out [5]trial.Pick
	for i, id := range t {
		out[i] = trial.Pick{Slot: i + 1, HeroID: id}
	}
	return out
}

type fixture struct {
	ID             string
	Seed           string
	AStyle, DStyle string
	A, D           team
}

func lineup(style, pick, rotation int, def bool) team {
	// A and D use distinct role-preserving permutations to avoid reverse/diagonal
	// duplicates. Opposing teams may share heroes (legal in training).
	support := (style + 1) % 4
	flex := (style + 2) % 4
	index := [5]int{pick, (pick + 1) % 5, (pick + 2) % 5, (pick + 3) % 5, (pick + 4) % 5}
	groups := [5]int{style, style, style, support, flex}
	if def {
		index = [5]int{pick, (pick + 2) % 5, (pick + 4) % 5, (pick + 1) % 5, (pick + 3) % 5}
	}
	var out team
	for i, g := range groups {
		out[(i+rotation)%5] = pools[g][index[i]]
	}
	return out
}

func fixtures() []fixture {
	out := make([]fixture, 0, 400)
	for a := range styles {
		for d := range styles {
			for i := range 5 {
				for j := range 5 {
					n := len(out) + 1
					out = append(out, fixture{fmt.Sprintf("pair-%03d", n), fmt.Sprintf("%016x", uint64(n)*0x9e3779b97f4a7c15), styles[a], styles[d], lineup(a, i, j, false), lineup(d, j, i, true)})
				}
			}
		}
	}
	return out
}
