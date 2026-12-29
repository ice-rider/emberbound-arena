package world

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/effects"
)

func healthCompare(a, b effects.Actor) int { return cmp.Compare(a.HP*b.MaxHP, b.HP*a.MaxHP) }
func rearLane(slot uint8) int              { return [...]int{0, 3, 5, 3, 4, 5}[slot] }

// legacyTargets preserves the original ten signature classes, full-health
// fallback for wounded-ally, row selection and lane preferences. The v3 tie
// is relative formation slot instead of v2's absolute fighter ID.
func legacyTargets(owner effects.Actor, actors []effects.Actor, rule string) []string {
	var pool []effects.Actor
	for _, v := range actors {
		if v.HP == 0 {
			continue
		}
		ally := v.Slot.Side == owner.Slot.Side
		front := v.Slot.Number <= 2
		ok := false
		switch rule {
		case "front-ally", "own-front-row":
			ok = ally && front
		case "single-ally-rear":
			ok = ally && !front
		case "wounded-ally":
			ok = ally
		case "ready-ally":
			ok = ally && v.ID != owner.ID && v.Energy < effects.EnergyCap
		case "enemy-front-row":
			ok = !ally && front
		case "opposite-rear", "enemy-front", "weak-enemy":
			ok = !ally
		}
		if ok {
			pool = append(pool, v)
		}
	}
	slices.SortFunc(pool, func(a, b effects.Actor) int {
		switch rule {
		case "front-ally", "wounded-ally", "weak-enemy":
			if c := healthCompare(a, b); c != 0 {
				return c
			}
		case "ready-ally":
			if c := cmp.Compare(b.Energy, a.Energy); c != 0 {
				return c
			}
		case "opposite-rear", "single-ally-rear", "enemy-front":
			rear := rule != "enemy-front"
			ag, bg := (a.Slot.Number > 2) == rear, (b.Slot.Number > 2) == rear
			if ag != bg {
				if ag {
					return -1
				}
				return 1
			}
			if c := cmp.Compare(abs(rearLane(owner.Slot.Number)-rearLane(a.Slot.Number)), abs(rearLane(owner.Slot.Number)-rearLane(b.Slot.Number))); c != 0 {
				return c
			}
		}
		return cmp.Compare(a.Slot.Number, b.Slot.Number)
	})
	if len(pool) == 0 {
		return nil
	}
	if rule != "enemy-front-row" && rule != "own-front-row" {
		pool = pool[:1]
	}
	out := make([]string, len(pool))
	for i, a := range pool {
		out[i] = a.ID
	}
	return out
}

// EquivalentSignature checks the subset that can be losslessly migrated
// into effects.v1 data. Row damage/heal are exact; ranked single selections,
// scaled guard and energy targeting remain legacy resolved direct proposals.
func EquivalentSignature(s Signature, e effects.Definition) bool {
	if e.Selector.School != "" || e.CoefficientBPS != int64(s.AttackBps) {
		return false
	}
	switch s.Target {
	case "enemy-front-row":
		ch := damage.Channel(s.Effect)
		return e.Op == effects.Damage && e.Selector.Which == effects.EnemyFront && (ch == damage.Physical || ch == damage.Arcane) && e.Channel == ch
	case "own-front-row":
		return s.Effect == "heal" && e.Op == effects.Heal && e.Selector.Which == effects.AllyFront
	default:
		return false
	}
}
func MigratableSignature(s Signature) (effects.Definition, bool) {
	e := effects.Definition{ID: s.ID, CoefficientBPS: int64(s.AttackBps), Priority: 50}
	switch s.Target {
	case "enemy-front-row":
		e.Op, e.Selector.Which, e.Channel = effects.Damage, effects.EnemyFront, damage.Channel(s.Effect)
	case "own-front-row":
		e.Op, e.Selector.Which = effects.Heal, effects.AllyFront
	default:
		return effects.Definition{}, false
	}
	return e, EquivalentSignature(s, e)
}

// The named, version-pinned old signature overlay is data, not a hero branch.
// v2 plumb-mark drains and separately installs 20-tick signature-start control.
// Other drain skills have no such implicit behavior.
var baselineControlOverlay = map[string]uint32{"plumb-mark": 20}

func legacyActions(source effects.Actor, skill Signature, ordinal uint32, targets []string) ([]effects.DirectAction, error) {
	var out []effects.DirectAction
	def := effects.Definition{ID: "legacy-" + skill.ID, Priority: 50}
	switch skill.Effect {
	case "physical", "arcane":
		def.Op, def.Channel, def.CoefficientBPS = effects.Damage, damage.Channel(skill.Effect), int64(skill.AttackBps)
	case "heal":
		def.Op, def.CoefficientBPS = effects.Heal, int64(skill.AttackBps)
	case "guard":
		def.Op, def.Points, def.Mode, def.Ticks, def.SourceDeath, def.Dispellable = effects.Shield, max(1, source.Attack*int64(skill.AttackBps)/damage.Basis), damage.StrongestSingleHit, 100, effects.Persist, true
		if def.Points > damage.MaxStat {
			return nil, fmt.Errorf("scaled guard exceeds bound")
		}
	case "energize", "drain":
		sign := int64(1)
		if skill.Effect == "drain" {
			sign = -1
		}
		def.Op, def.Points = effects.Energy, sign*int64(skill.EnergyPoints)
	default:
		return nil, fmt.Errorf("unsupported baseline signature")
	}
	for _, target := range targets {
		out = append(out, effects.DirectAction{SourceID: source.ID, TargetID: target, SkillID: skill.ID, Ordinal: ordinal, Effect: def})
		if ticks, ok := baselineControlOverlay[skill.ID]; ok && def.Op == effects.Energy && def.Points < 0 {
			extra := effects.Definition{ID: def.ID + "-control", Op: effects.Control, Priority: 50, Blocks: "signature-start", Ticks: ticks, SourceDeath: effects.Persist, Dispellable: true}
			out = append(out, effects.DirectAction{SourceID: source.ID, TargetID: target, SkillID: skill.ID, Ordinal: ordinal, Effect: extra})
		}
	}
	return out, nil
}
