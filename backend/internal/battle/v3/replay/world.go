package replay

import (
	"fmt"
	"regexp"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/world"
)

var battleIDPattern = regexp.MustCompile("^[a-z][a-z0-9._-]{0,61}$")
var digestPattern = regexp.MustCompile("^[0-9a-f]{64}$")

func validSnapshot(s CatalogSnapshot) bool {
	for _, digest := range []string{s.RosterSHA256, s.ShoalSHA256, s.Wave2SHA256, s.EffectsSHA256, s.ScheduleSHA256} {
		if !digestPattern.MatchString(digest) {
			return false
		}
	}
	return s.AdapterVersion == world.AdapterVersion && s.WorldVersion == world.WorldVersion && s.ScheduleVersion != ""
}

func position(p world.Position) Position { return Position{X: p.X, Y: p.Y} }
func initial(f world.FighterView) InitialFighter {
	a := f.Actor
	return InitialFighter{FighterID: a.ID, HeroID: a.HeroID, School: a.School, Role: f.Role, SignatureID: f.SignatureID, SecondaryID: f.SecondaryID,
		Side: []string{"attacker", "defender"}[a.Slot.Side], Slot: a.Slot.Number, HP: a.HP, MaxHP: a.MaxHP, Energy: a.Energy, MaxEnergy: 100,
		Attack: a.Attack, Defense: a.Defense, Resistance: a.Resistance, IntervalTicks: f.IntervalTicks, RangeBands: f.RangeBands, Position: position(f.Position)}
}
func projectAction(a world.ActionEvent) (Event, error) {
	if a.Kind == world.Move {
		return Event{Kind: "move", Data: Move{ActorID: a.ActorID, From: position(a.From), To: position(a.To)}}, nil
	}
	var transition string
	switch a.Kind {
	case world.Cast:
		transition = "declared"
	case world.Release:
		transition = "released"
	case world.Cancel:
		transition = "cancelled"
	default:
		return Event{}, fmt.Errorf("unknown world action")
	}
	c := Cast{ActorID: a.ActorID, SkillID: a.SkillID, Ordinal: a.Ordinal, CastID: CastID(a.ActorID, a.SkillID, a.Ordinal), Targets: append([]string{}, a.Targets...),
		LostTargets: append([]string{}, a.LostTargets...), Transition: transition, Reason: a.Reason, WindupTicks: a.Windup, RecoveryTicks: a.Recovery, ReleaseTick: a.ReleaseTick}
	if a.Root != nil {
		c.RootID = RootID(*a.Root)
	}
	return Event{Kind: "cast", Data: c}, nil
}

// Build consumes only a completed authoritative world result. The seed,
// private loadouts and actual simulation state never enter the response.
func Build(battleID string, snapshot CatalogSnapshot, w world.Result) (Result, error) {
	if !battleIDPattern.MatchString(battleID) || !validSnapshot(snapshot) || len(w.Initial) != 10 || len(w.Final) != 10 || w.EndTick > damage.MaxTick || len(w.Ticks) != int(w.EndTick)+1 || !w.Ticks[len(w.Ticks)-1].Effects.Terminal {
		return Result{}, fmt.Errorf("invalid complete v3 replay")
	}
	r := Result{ContractVersion: Version, RulesVersion: RulesVersion, CatalogVersion: CatalogVersion, EffectsVersion: EffectsVersion,
		BattleID: battleID, SnapshotID: "s-" + battleID, CatalogSnapshot: snapshot, TickMS: world.TickMS, EndTick: w.EndTick, Outcome: w.Outcome, Reason: w.Reason}
	for _, f := range w.Initial {
		r.InitialFighters = append(r.InitialFighters, initial(f))
	}
	s := NewStream()
	for _, t := range w.Ticks {
		if t.Tick != t.Effects.Tick {
			return Result{}, fmt.Errorf("mismatched world/effect clock")
		}
		var actions, cancellations []Event
		for _, a := range t.Actions {
			e, err := projectAction(a)
			if err != nil {
				return Result{}, err
			}
			// KO and terminal cancellations of outstanding casts follow
			// net HP. Ordinary release misses belong to pre-impact actions.
			if a.Kind == world.Cancel && (a.Reason == "source-ko" || a.Reason == "battle-end" || a.Reason == "time-limit") {
				cancellations = append(cancellations, e)
			} else {
				actions = append(actions, e)
			}
		}
		if !s.Append(t.Effects, actions, cancellations) {
			return Result{}, fmt.Errorf("replay clock or budget exceeded")
		}
	}
	r.Events = s.Events()
	return r, nil
}
