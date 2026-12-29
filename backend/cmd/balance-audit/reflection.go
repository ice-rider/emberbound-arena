package main

import (
	"cmp"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"slices"
	"strings"
)

// Compare first *declaration* per actor/tick, not raw event-list order or IDs:
// exchange a./d. and mirror the x-axis of the second replay. No tie reordering,
// slot change or mechanical correction is applied. Downstream HP is not inferred.
type action struct {
	Kind, Skill, Targets string
	From, To             battle.Position
}
type divergence struct {
	Tick                uint32
	Actor               string
	Original, Reflected action
}
type key struct {
	tick  uint32
	actor string
}

func decisionTrace(r battle.ResultV2, flip bool) map[key]action {
	side := func(s string) string {
		if !flip {
			return s
		}
		if strings.HasPrefix(s, "a.") {
			return "d." + s[2:]
		}
		return "a." + s[2:]
	}
	pos := func(p battle.Position) battle.Position {
		if flip {
			p.X = 12 - p.X
		}
		return p
	}
	at := map[string]battle.Position{}
	for _, f := range r.InitialFighters {
		at[f.FighterID] = f.Position
	}
	actions := map[key]action{}
	for _, e := range r.Events {
		if e.Kind != "move" && e.Kind != "cast" {
			continue
		}
		targets := make([]string, 0, len(e.Targets))
		for _, t := range e.Targets {
			targets = append(targets, side(t))
		}
		a := action{e.Kind, e.Skill, strings.Join(targets, ","), pos(at[e.Actor]), pos(at[e.Actor])}
		if e.To != nil {
			a.To = pos(*e.To)
			at[e.Actor] = *e.To
		}
		actions[key{e.Tick, side(e.Actor)}] = a
	}
	return actions
}

func firstDivergence(orig, flip battle.ResultV2) *divergence {
	a, d := decisionTrace(orig, false), decisionTrace(flip, true)
	var keys []key
	for k, v := range a {
		if v != d[k] {
			keys = append(keys, k)
		}
	}
	for k := range d {
		if _, ok := a[k]; !ok {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	slices.SortFunc(keys, func(x, y key) int {
		if n := cmp.Compare(x.tick, y.tick); n != 0 {
			return n
		}
		return cmp.Compare(x.actor, y.actor)
	})
	k := keys[0]
	return &divergence{k.tick, k.actor, a[k], d[k]}
}
